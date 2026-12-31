// Package api exposes the Tandemesh control-plane HTTP API.
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"sync"
	"sync/atomic"

	"github.com/go-chi/chi/v5"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/agent"
	"github.com/OpenSlash/tandemesh/internal/brand"
	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/credentials"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/githubapp"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/scheduler"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/internal/tailnet"
	"github.com/OpenSlash/tandemesh/internal/tenancy"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// Version is the build version reported by /api/v1/version. Release builds
// set it with -ldflags "-X github.com/OpenSlash/tandemesh/internal/api.Version=<version>";
// new machines download the agentd of this version.
var Version = "0.1.0-dev"

// Server wires configuration, storage and scheduling into an HTTP handler.
type Server struct {
	// root is the router Router built; MCP tools call through it.
	root http.Handler
	// groupMu serializes group run steps: the loop and handlers both advance them.
	groupMu sync.Mutex
	// guestMu keeps a guest's runs within their limits.
	guestMu sync.Mutex
	// guestStarts are the guests' conversations whose agent is starting;
	// guestMu guards it.
	guestStarts map[string]bool
	// flowDrafts holds each group's latest flow draft by group id. A draft
	// is only a proposal, so losing it on restart costs a redraft.
	flowDrafts   sync.Map
	cfg          config.Config
	store        *store.Store
	sched        *scheduler.Scheduler
	hub          *hub.Hub
	live         *liveHub
	terms        *terminalHub
	jobWake      jobWake
	changes      changeRequests
	previews     *previewHub
	integrations *integration.Registry
	vault        *credentials.Vault
	listeners    listenerStates
	githubApp    *githubapp.Client
	tenancy      tenancy.Resolver
	log          *slog.Logger
	tailnet      atomic.Pointer[tailnet.Node]
	debounceState
	reminderState
	metricsMu   sync.Mutex
	httpCounts  map[string]int
	importSlots chan struct{}
	// syncNow wakes the sync loop before its next tick for the connections
	// in syncWanted; syncedAt holds when each connection was last polled.
	syncNow chan struct{}
	// housekeepNow starts the housekeeping before its next hour.
	housekeepNow chan struct{}
	syncWanted   sync.Map
	syncedAt     sync.Map
	importConnMu sync.Mutex
	importConns  map[string]chan struct{}
}

// ConfigureGitHubApp enables GitHub App installation authentication.
func (s *Server) ConfigureGitHubApp(app *githubapp.Client) { s.githubApp = app }

// New creates the API server.
func New(cfg config.Config, st *store.Store, sch *scheduler.Scheduler, h *hub.Hub, reg *integration.Registry, vault *credentials.Vault, log *slog.Logger) *Server {
	slots := min(max(cfg.ImportConcurrency, 1), 8)
	var resolver tenancy.Resolver = tenancy.Local{Store: st, User: cfg.User}
	server := &Server{cfg: cfg, tenancy: resolver, store: st, sched: sch, hub: h, integrations: reg, vault: vault, log: log, live: newLiveHub(), terms: newTerminalHub(), previews: newPreviewHub(), debounceState: debounceState{at: map[string]time.Time{}}, reminderState: reminderState{reminded: map[string]time.Time{}}, importSlots: make(chan struct{}, slots), syncNow: make(chan struct{}, 1), housekeepNow: make(chan struct{}, 1), importConns: map[string]chan struct{}{}}
	go server.reapLiveHosts()
	return server
}

func (s *Server) reapLiveHosts() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		for _, conversationID := range s.live.reap(20 * time.Second) {
			if err := s.store.SetConversationStatusByHost(context.Background(), conversationID, "disconnected"); err != nil {
				s.log.Warn("mark live conversation disconnected", "error", err)
			}
		}
		s.endGuestChats(time.Now())
		s.previews.closeIdle(time.Now())
	}
}

// Router builds the HTTP routes.
func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(s.refusePreviewPages)
	r.Use(s.guestGate)
	r.Use(s.machineAuth)
	r.Use(s.assistantTokenAuth)
	r.Use(s.publicAuth)
	r.Use(s.localTokenAuth)
	r.Use(s.identify)
	r.Use(s.enforceViewer)
	r.Use(s.accessLog)
	r.Use(s.auditRequests)

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Get("/metrics", s.metrics)
	r.Post("/auth/logout", s.authLogout)
	r.Get("/auth/me", s.authMe)
	r.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		if err := s.store.DB().PingContext(r.Context()); err != nil {
			writeErr(w, http.StatusServiceUnavailable, "E_DB", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})
	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"name":    brand.Name,
			"version": Version,
			"docs":    "/api/v1/runs",
		})
	})

	r.Get("/api/v1/capabilities", s.capabilities)
	r.Route("/api/v1", func(r chi.Router) {
		r.Post("/mcp", s.serveMCP)
		r.Get("/mcp", s.serveMCP)
		r.Post("/mcp/docs", s.serveDocsMCP)
		r.Get("/mcp/docs", s.serveDocsMCP)
		r.Post("/mcp/run", s.serveRunMCP)
		r.Get("/mcp/run", s.serveRunMCP)
		r.Get("/fs/dirs", s.listDirectories)
		r.Get("/fs/files", s.listFiles)
		r.Get("/acp/registry", s.acpRegistry)
		r.Get("/acp/icons/{id}", s.acpIcon)
		r.Get("/version", func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusOK, map[string]string{"version": Version})
		})
		r.Get("/live/hosts", s.listLiveHosts)
		r.Delete("/live/hosts/{id}", s.stopLiveHost)
		r.Get("/live/hosts/{id}/ws", s.attachLiveHost)
		r.Get("/agentd/live/tunnel", s.liveTunnel)
		r.Post("/mobile/pairings", s.createMobilePairing)
		r.Get("/mobile/pairings/{id}", s.getMobilePairing)
		r.Post("/mobile/pairings/exchange", s.exchangeMobilePairing)
		r.Get("/mobile/devices", s.listMobileDevices)
		r.Get("/tailscale", s.getTailscale)
		r.Post("/tailscale/logout", s.logoutTailscale)
		r.Delete("/mobile/devices/{id}", s.revokeMobileDevice)
		r.Get("/providers", s.listProviders)
		r.Post("/providers/{id}/probe", s.probeProvider)
		r.Get("/context/search", s.contextSearch)
		r.Get("/context/fetch", s.contextFetch)
		r.Post("/context/write", s.contextWrite)
		r.Get("/credentials", s.listCredentials)
		r.Put("/credentials", s.putCredential)
		r.Delete("/credentials/{provider}/{subject}", s.deleteCredential)

		r.Get("/runs", s.listRuns)
		r.Post("/runs", s.createRun)
		r.Get("/runs/{id}", s.getRun)
		r.Post("/runs/{id}/cancel", s.cancelRun)
		r.Post("/runs/{id}/retry", s.retryRun)
		r.Post("/runs/{id}/messages", s.messageRun)
		r.Post("/runs/{id}/outcome", s.reportRunOutcome)

		r.Get("/tasks", s.listTasks)
		r.Get("/tasks/sources", s.listTaskSources)
		r.Post("/tasks", s.createLocalTask)
		r.Get("/tasks/{id}", s.getTask)
		r.Delete("/tasks/{id}", s.deleteLocalTask)
		r.Patch("/tasks/{id}", s.patchTask)
		r.Post("/tasks/{id}/assignee", s.assignTaskMember)
		r.Patch("/tasks/{id}/member-assignee", s.assignLocalMember)
		r.Patch("/tasks/{id}/fields", s.updateTaskFields)
		r.Get("/tasks/{id}/field-options", s.taskFieldOptions)
		r.Get("/tasks/{id}/field-metadata", s.taskFieldMetadata)
		r.Post("/tasks/inbox", s.batchTaskInbox)
		r.Get("/tasks/inbox/counts", s.taskInboxCounts)
		r.Patch("/tasks/{id}/inbox", s.setTaskInbox)
		r.Post("/tasks/{id}/read", s.markTaskRead)
		r.Get("/tasks/{id}/activity", s.taskActivity)
		r.Get("/tasks/{id}/notes", s.listTaskNotes)
		r.Post("/tasks/{id}/notes", s.addTaskNote)
		r.Get("/tasks/{id}/comments", s.listTaskComments)
		r.Get("/tasks/{id}/comment-deliveries", s.listCommentDeliveries)
		r.Get("/tasks/{id}/platform-comments", s.listPlatformComments)
		r.Post("/tasks/{id}/platform-comments", s.addPlatformComment)
		r.Get("/tasks/{id}/comment-threads", s.listCommentThreads)
		r.Patch("/tasks/{id}/comment-threads/{threadId}", s.resolveCommentThread)
		r.Get("/tasks/{id}/pull-requests", s.listTaskPullRequests)
		r.Post("/tasks/{id}/pull-requests/sync", s.syncTaskPullRequests)
		r.Get("/tasks/{id}/merge", s.getMergeStatus)
		r.Post("/tasks/{id}/merge", s.mergePullRequest)
		r.Post("/tasks/{id}/merge/ready", s.markPullRequestReady)
		r.Post("/tasks/{id}/merge/check", s.checkPullRequest)
		r.Post("/tasks/{id}/pull-requests/{pr}/comments", s.addPullRequestComment)
		r.Get("/tasks/{id}/attachments", s.listTaskAttachments)
		r.Get("/tasks/{id}/attachments/{attachmentId}/content", s.downloadTaskAttachment)
		r.Get("/tasks/{id}/commits", s.listTaskCommits)
		r.Post("/tasks/{id}/commits/sync", s.syncTaskCommits)
		r.Delete("/pull-requests/{id}", s.deleteTaskPullRequest)
		r.Get("/audit-logs", s.listAuditLogs)
		r.Get("/attention", s.listAttention)
		r.Get("/notifications", s.listNotifications)
		r.Post("/notifications/{id}/read", s.markNotificationRead)
		r.Post("/notifications/read-all", s.markAllNotificationsRead)
		r.Post("/tasks/{id}/comments", s.addTaskComment)
		r.Post("/tasks/{id}/runs", s.startTaskRun)
		r.Post("/tasks/{id}/summon", s.summonAgent)
		r.Post("/tasks/{id}/team", s.startTaskTeam)
		r.Post("/work/sync", s.syncWork)
		r.Post("/work/import", s.importWork)
		r.Post("/workspaces/{workspace}/imports/jira", s.createJiraImport)
		r.Get("/workspaces/{workspace}/imports", s.listImports)
		r.Get("/imports/runtime", s.importRuntime)
		r.Post("/imports/{id}/resume", s.resumeImport)
		r.Post("/imports/{id}/cancel", s.cancelImport)
		r.Post("/imports/{id}/rollback", s.rollbackImport)

		r.Get("/workspaces", s.listWorkspaces)
		r.Post("/workspaces", s.createWorkspace)
		r.Patch("/workspaces/{id}", s.updateWorkspace)
		r.Delete("/workspaces/{id}", s.deleteWorkspace)
		r.Post("/workspaces/{id}/disable", s.disableWorkspace)
		r.Post("/workspaces/{id}/enable", s.enableWorkspace)
		r.Get("/workspaces/{id}/contents", s.workspaceContents)
		r.Get("/workspaces/{id}/guests", s.listGuests)
		r.Post("/workspaces/{id}/guests", s.inviteGuest)
		r.Delete("/workspaces/{id}/guests/{guest}", s.revokeGuest)
		r.Get("/workspaces/{id}/views", s.listSavedViews)
		r.Post("/workspaces/{id}/views", s.createSavedView)
		r.Delete("/workspaces/{id}/views/{view}", s.deleteSavedView)
		r.Patch("/workspaces/{id}/views/{view}", s.renameSavedView)
		r.Get("/workspaces/{id}/iterations", s.listIterations)
		r.Post("/workspaces/{id}/iterations", s.createIteration)
		r.Patch("/iterations/{id}", s.patchIteration)
		r.Get("/iterations/{id}/burndown", s.iterationBurndown)
		r.Delete("/iterations/{id}", s.deleteIteration)
		r.Patch("/tasks/{id}/assignee", s.setTaskAssignee)
		r.Get("/assignment-rules", s.listAssignmentRules)
		r.Post("/assignment-rules", s.createAssignmentRule)
		r.Put("/assignment-rules/{id}", s.updateAssignmentRule)
		r.Delete("/assignment-rules/{id}", s.deleteAssignmentRule)
		r.Patch("/tasks/{id}/iteration", s.setTaskIteration)
		r.Patch("/tasks/{id}/parent", s.setTaskParent)
		r.Get("/tasks/{id}/children", s.listTaskChildren)
		r.Get("/tasks/{id}/dependencies", s.listTaskDependencies)
		r.Post("/tasks/{id}/dependencies", s.addTaskDependency)
		r.Delete("/tasks/{id}/dependencies/{dep}", s.removeTaskDependency)
		r.Get("/tasks/{id}/dispatches", s.listTaskDispatches)
		r.Post("/tasks/{id}/dispatches", s.createTaskDispatch)
		r.Get("/dispatches/{id}", s.getDispatch)
		r.Post("/dispatches/{id}/start", s.startDispatch)
		r.Post("/dispatches/{id}/complete", s.completeDispatch)
		r.Get("/tasks/{id}/gates", s.listGates)
		r.Post("/tasks/{id}/gates", s.createGate)
		r.Post("/gates/{id}/resolve", s.resolveGate)
		r.Get("/tasks/{id}/messages", s.listTaskMessages)
		r.Post("/tasks/{id}/messages", s.sendTaskMessage)
		r.Post("/tasks/{id}/messages/check", s.checkTaskMessage)
		r.Post("/messages/{id}/ack", s.ackTaskMessage)
		r.Get("/tasks/{id}/annotations", s.listAnnotations)
		r.Post("/tasks/{id}/annotations", s.createAnnotation)
		r.Post("/tasks/{id}/annotations/send", s.sendAnnotations)
		r.Post("/annotations/{id}/resolve", s.resolveAnnotation)
		r.Get("/repositories", s.listRepositories)
		r.Get("/worktrees", s.listWorktrees)
		r.Get("/worktrees/{id}", s.getWorktree)
		r.Post("/worktrees/{id}/cleanup", s.cleanupWorktree)
		r.Get("/worktrees/retention", s.worktreeRetention)
		r.Post("/worktrees/retention/apply", s.applyWorktreeRetention)
		r.Get("/agentd/worktree-cleanups", s.agentdWorktreeCleanups)
		r.Post("/agentd/worktree-cleanups/{id}", s.agentdWorktreeCleanupResult)
		r.Post("/worktrees/{id}/checkpoint", s.setWorktreeCheckpoint)
		r.Post("/worktrees/{id}/archive", s.archiveWorktree)
		r.Get("/runs/{id}/worktree", s.getRunWorktree)
		r.Post("/runs/{id}/worktree/checkpoint", s.checkpointRunWorktree)
		r.Get("/session-history", s.listSessionHistory)
		r.Post("/session-history/resume", s.resumeSessionHistory)
		r.Post("/session-history/scan", s.scanSessionHistory)
		r.Get("/agentd/history-scans/{machineId}", s.agentdHistoryScans)
		r.Post("/agentd/history-scans/{machineId}/{id}", s.agentdHistoryScanResult)
		r.Get("/sessions", s.listSessions)
		r.Post("/sessions", s.createSession)
		r.Get("/sessions/{id}", s.getSession)
		r.Patch("/sessions/{id}", s.updateSession)
		r.Post("/sessions/{id}/archive", s.archiveSession)
		r.Post("/sessions/{id}/share", s.createSessionShare)
		r.Delete("/sessions/{id}/share/{token}", s.revokeSessionShare)
		r.Get("/shared/sessions/{token}", s.getSharedSession)
		r.Post("/sessions/{id}/close", s.closeSession)
		r.Post("/sessions/{id}/stop", s.stopSession)
		r.Get("/sessions/{id}/runs", s.listSessionRuns)
		r.Post("/sessions/{id}/runs", s.createSessionRun)
		r.Post("/sessions/{id}/regenerate", s.regenerateSession)
		r.Post("/sessions/{id}/handoff", s.handOffSession)
		r.Get("/sessions/{id}/messages", s.sessionMessages)
		r.Patch("/sessions/{id}/messages/{messageId}", s.editSessionMessage)
		r.Get("/sessions/{id}/events", s.streamSessionEvents)
		r.Get("/sessions/{id}/diff", s.sessionDiff)
		r.Get("/sessions/{id}/comments", s.listSessionComments)
		r.Post("/sessions/{id}/comments", s.createSessionComment)
		r.Post("/sessions/{id}/comments/send", s.sendSessionComments)
		r.Get("/sessions/{id}/questions", s.listSessionQuestions)
		r.Post("/session-comments/{id}/resolve", s.resolveSessionComment)
		r.Patch("/session-comments/{id}", s.updateSessionComment)
		r.Delete("/session-comments/{id}", s.deleteSessionComment)
		r.Post("/questions/{id}/answer", s.answerAgentQuestion)
		r.Get("/sessions/{id}/worktree", s.getSessionWorktree)
		r.Post("/sessions/{id}/worktree/archive", s.archiveSessionWorktree)
		r.Post("/sessions/{id}/worktree/cleanup", s.cleanupSessionWorktree)
		r.Get("/sessions/{id}/git", s.getSessionGit)
		r.Post("/sessions/{id}/git/ship", s.shipSession)
		r.Post("/sessions/{id}/git/pr", s.createSessionPR)
		r.Get("/sessions/{id}/git/pr", s.getSessionPRStatus)
		r.Post("/sessions/{id}/git/pr/refresh", s.refreshSessionPR)
		r.Get("/sessions/{id}/git/jobs/{jobId}", s.getSessionGitJob)
		r.Get("/agentd/git-jobs", s.agentdGitJobs)
		r.Post("/agentd/git-jobs/{id}", s.agentdGitJobResult)
		r.Get("/terminal-sessions", s.listTerminalSessions)
		r.Post("/terminal-sessions", s.createTerminalSession)
		r.Get("/terminal-sessions/{id}/changes", s.terminalChanges)
		r.Get("/terminal-sessions/{id}/ports", s.listPorts("terminal"))
		r.Post("/terminal-sessions/{id}/previews", s.openPreview("terminal"))
		r.Get("/conversations/{id}/ports", s.listPorts("conversation"))
		r.Post("/conversations/{id}/previews", s.openPreview("conversation"))
		r.Get("/sessions/{id}/ports", s.listPorts("session"))
		r.Post("/sessions/{id}/previews", s.openPreview("session"))
		r.Delete("/previews/{id}", s.closePreview)
		r.Get("/agentd/previews/{id}/ws", s.agentdPreviewSocket)
		r.Get("/terminal-sessions/{id}/files", s.terminalFiles)
		r.Get("/terminal-sessions/{id}/files/content", s.terminalFile)
		r.Get("/terminal-sessions/{id}", s.getTerminalSession)
		r.Patch("/terminal-sessions/{id}", s.renameTerminalSession)
		r.Post("/terminal-sessions/{id}/input", s.terminalInput)
		r.Get("/terminal-sessions/{id}/output", s.terminalOutput)
		r.Post("/terminal-sessions/{id}/close", s.closeTerminalSession)
		r.Post("/terminal-sessions/{id}/reopen", s.reopenTerminal)
		r.Post("/terminal-sessions/{id}/resize", s.resizeTerminal)
		r.Get("/terminal-sessions/{id}/ws", s.viewTerminal)
		r.Post("/terminal-sessions/{id}/status/seen", s.seenTerminalStatus)
		r.Get("/agentd/terminals", s.agentdTerminals)
		r.Get("/agentd/terminals/{id}/input", s.agentdTerminalInput)
		r.Post("/agentd/terminals/{id}/output", s.agentdTerminalOutput)
		r.Post("/agentd/terminals/{id}/state", s.agentdTerminalState)
		r.Post("/agentd/terminals/{id}/status", s.agentdTerminalStatus)
		r.Post("/agentd/terminals/{id}/cli", s.agentdTerminalCLI)
		r.Get("/agentd/terminals/{id}/ws", s.agentdTerminalSocket)
		r.Get("/groups", s.listGroups)
		r.Post("/groups", s.createGroup)
		r.Get("/groups/{id}", s.getGroup)
		r.Patch("/groups/{id}", s.updateGroup)
		r.Delete("/groups/{id}", s.deleteGroup)
		r.Post("/groups/{id}/members", s.addGroupMember)
		r.Post("/groups/{id}/chat", s.openGroupChat)
		r.Delete("/groups/{id}/members/{agentId}", s.removeGroupMember)
		r.Get("/groups/{id}/memories", s.listGroupMemories)
		r.Post("/groups/{id}/memories", s.addGroupMemory)
		r.Delete("/groups/{id}/memories/{memoryId}", s.deleteGroupMemory)
		r.Get("/groups/{id}/flow", s.getGroupFlow)
		r.Put("/groups/{id}/own-flow", s.putGroupOwnFlow)
		r.Put("/groups/{id}/flow", s.putGroupFlow)
		r.Delete("/groups/{id}/flow", s.deleteGroupFlow)
		r.Post("/groups/{id}/flow/draft", s.draftGroupFlow)
		r.Get("/groups/{id}/flow/draft", s.getGroupFlowDraft)
		r.Get("/tasks/{id}/group-runs", s.listTaskGroupRuns)
		r.Post("/tasks/{id}/group-runs", s.createGroupRun)
		r.Post("/group-runs/{id}/cancel", s.cancelGroupRun)
		r.Post("/group-runs/{id}/discuss", s.discussGroupPlan)
		r.Get("/me", s.me)
		r.Get("/search", s.search)
		r.Get("/runs/{id}/events", s.streamEvents)
		r.Get("/runs/{id}/transcript", s.runTranscript)
		r.Get("/runs/{id}/timeline", s.runTimeline)
		r.Get("/runs/{id}/diff", s.runDiff)

		r.Get("/machines", s.listMachines)
		r.Get("/machines/{id}", s.getMachine)
		r.Delete("/machines/{id}", s.deleteMachine)
		r.Get("/runtimes", s.listRuntimes)
		r.Get("/system/info", s.systemInfo)
		r.Get("/system/storage", s.getStorage)
		r.Put("/system/storage", s.putStorage)
		r.Post("/system/storage/compact", s.compactStorage)
		r.Post("/machines/join-token", s.createMachineJoinToken)
		r.Post("/migration/export", s.exportMigration)
		r.Post("/migration/import", s.importMigration)
		r.Post("/machines/register", s.registerMachine)
		r.Post("/integrations/connect", s.connectProvider)
		r.Get("/integrations/github/oauth/status", s.githubOAuthStatus)
		r.Get("/integrations/github/oauth/start", s.githubOAuthStart)
		r.Get("/integrations/github/oauth/callback", s.githubOAuthCallback)
		r.Get("/integrations/github/app/status", s.githubAppStatus)
		r.Get("/integrations/github/app/start", s.githubAppStart)
		r.Get("/integrations/github/app/callback", s.githubAppCallback)
		r.Get("/integrations/github/app/manifest", s.githubAppManifest)
		r.Get("/integrations/github/app/manifest/callback", s.githubAppManifestCallback)
		r.Get("/integrations/github/app/manifest/form", s.githubAppManifestForm)
		r.Get("/integrations/flow", s.oauthFlow)
		r.Delete("/integrations/github/app", s.deleteGitHubApp)
		r.Get("/integrations/oauth/status", s.oauthStatus)
		r.Get("/integrations/{provider}/oauth/config", s.getOAuthApp)
		r.Put("/integrations/{provider}/oauth/config", s.putOAuthApp)
		r.Delete("/integrations/{provider}/oauth/config", s.deleteOAuthApp)
		r.Get("/integrations/{provider}/oauth/start", s.oauthStart)
		r.Get("/integrations/{provider}/oauth/callback", s.oauthCallback)
		r.Post("/integrations/{provider}/catalog", s.integrationCatalog)
		r.Get("/connections", s.listConnections)
		r.Post("/connections/{id}/reconnect", s.reconnectConnection)
		r.Get("/connections/{id}/states", s.connectionStates)
		r.Get("/connections/{id}/users", s.connectionUsers)
		r.Get("/connections/{id}/sync-status", s.connectionSyncStatus)
		r.Get("/connections/{id}/webhook", s.connectionWebhookURL)
		r.Get("/workspaces/{workspace}/identities", s.listExternalIdentities)
		r.Get("/workspaces/{workspace}/member-identities", s.listMemberIdentities)
		r.Post("/workspaces/{workspace}/member-identities", s.createMemberIdentity)
		r.Delete("/member-identities/{id}", s.deleteMemberIdentity)
		r.Post("/workspaces/{workspace}/identities", s.createExternalIdentity)
		r.Patch("/identities/{id}", s.patchExternalIdentity)
		r.Delete("/identities/{id}", s.deleteExternalIdentity)
		r.Get("/connections/{id}/accounts", s.listConnectionAccounts)
		r.Post("/connections/{id}/accounts", s.createConnectionAccount)
		r.Patch("/accounts/{id}", s.patchConnectionAccount)
		r.Delete("/accounts/{id}", s.deleteConnectionAccount)
		r.Get("/connections/{id}/bindings", s.listConnectionBindings)
		r.Post("/connections/{id}/bindings", s.createConnectionBinding)
		r.Post("/connections/{id}/register-webhook", s.registerConnectionWebhook)
		r.Post("/connections/{id}/bindings/{bindingId}/register-webhook", s.registerBindingWebhook)
		r.Get("/webhook-deliveries/{automation}", s.listWebhookDeliveries)
		r.Post("/webhook-deliveries/{id}/replay", s.replayWebhookDelivery)
		r.Patch("/connections/{id}", s.patchConnection)
		r.Delete("/connections/{id}", s.deleteConnectionByID)
		r.Post("/connections/{id}/merge/{source}", s.mergeConnection)
		r.Patch("/bindings/{id}", s.patchBinding)
		r.Get("/bindings/{id}/states", s.bindingStates)
		r.Delete("/bindings/{id}", s.deleteBinding)
		r.Delete("/integrations/{provider}", s.deleteConnection)
		r.Post("/machines/{id}/takeover", s.takeoverMachine)
		r.Post("/machines/{id}/status", s.setMachineStatus)
		r.Post("/machines/{id}/heartbeat", s.heartbeat)
		r.Post("/machines/{id}/runtime-checks", s.requestRuntimeCheck)
		r.Post("/machines/{id}/acp-installs", s.requestACPInstall)
		r.Delete("/machines/{id}/acp-installs", s.requestACPUninstall)
		r.Post("/machines/{id}/agentd-upgrades", s.requestAgentdUpgrade)
		r.Get("/machine-jobs/{id}", s.getMachineJob)
		r.Get("/agentd/machine-jobs/{machineId}", s.agentdMachineJobs)
		r.Post("/agentd/machine-jobs/{machineId}/{id}", s.agentdMachineJobResult)

		r.Get("/assistant", s.getAssistant)
		r.Put("/assistant", s.putAssistant)
		r.Get("/agents", s.listAgents)
		r.Post("/agents", s.createAgent)
		r.Get("/agents/{id}", s.getAgent)
		r.Get("/agents/{id}/conversations", s.listAgentConversations)
		r.Post("/agents/{id}/conversations", s.createAgentConversation)
		r.Get("/conversations", s.listConversations)
		r.Post("/conversations", s.createConversation)
		r.Post("/conversations/worktree", s.createWorktreeConversation)
		r.Get("/conversations/{id}/changes", s.conversationChanges)
		r.Get("/conversations/{id}/files", s.conversationFiles)
		r.Get("/conversations/{id}/files/content", s.conversationFile)
		r.Get("/conversations/{id}", s.getConversation)
		r.Patch("/conversations/{id}", s.renameConversation)
		r.Get("/conversations/{id}/transcript", s.conversationTranscript)
		r.Get("/conversations/{id}/runtime", s.conversationRuntime)
		r.Post("/conversations/{id}/native-takeover", s.nativeTakeover)
		r.Get("/runtime/processes", s.listNativeProcesses)
		r.Post("/conversations/{id}/resume", s.resumeConversation)
		r.Post("/conversations/{id}/disconnect", s.disconnectConversation)
		r.Delete("/conversations/{id}", s.closeConversation)
		r.Get("/agents/{id}/env", s.getAgentEnv)
		r.Put("/agents/{id}/env", s.putAgentEnv)
		r.Put("/agents/{id}", s.updateAgent)
		r.Delete("/agents/{id}", s.deleteAgent)

		r.Get("/skills", s.listSkills)
		r.Post("/skills", s.createSkill)
		r.Post("/skills/install", s.installSkill)
		r.Get("/skills/export", s.exportSkills)
		r.Get("/skills/market", s.listSkillMarket)
		r.Post("/skills/sources", s.addSkillSource)
		r.Delete("/skills/sources", s.removeSkillSource)
		r.Post("/skills/market/{id}/install", s.installSkillMarket)
		r.Get("/skills/{id}", s.getSkill)
		r.Put("/skills/{id}", s.updateSkill)
		r.Delete("/skills/{id}", s.deleteSkill)
		r.Get("/skills/{id}/files", s.skillFiles)
		r.Get("/skills/{id}/raw", s.rawSkill)
		r.Post("/skills/{id}/enabled", s.setSkillEnabled)

		r.Get("/approvals", s.listApprovals)
		r.Post("/approvals", s.createApproval)
		r.Get("/approvals/{id}", s.getApproval)
		r.Get("/approvals/{id}/decide", s.approvalCallback)
		r.Post("/approvals/{id}/decision", s.decideApproval)

		r.Get("/automations", s.listUnifiedAutomations)
		r.Post("/automations", s.createAutomation)
		r.Get("/automations/{id}", s.getAutomation)
		r.Put("/automations/{id}", s.updateAutomation)
		r.Delete("/automations/{id}", s.deleteAutomation)
		r.Post("/automations/{id}/run", s.runAutomation)

		r.Get("/usage", s.usageSummary)

		r.Get("/agentd/lease", s.lease)
		r.Post("/agentd/runs/{id}/renew", s.renewLease)
		r.Post("/agentd/runs/{id}/start", s.startRun)
		r.Post("/agentd/runs/{id}/events", s.appendRunEvent)
		r.Post("/agentd/runs/{id}/questions", s.createAgentdQuestion)
		r.Get("/agentd/questions/{id}", s.getAgentdQuestion)
		r.Post("/agentd/runs/{id}/finish", s.finishRun)
		r.Post("/agentd/runs/{id}/interrupt", s.interruptRun)
		r.Get("/agentd/runs/{id}/status", s.agentdRunStatus)
		r.Post("/agentd/runs/{id}/usage", s.runUsage)
		r.Get("/agentd/runs/{id}/skills/{skillId}", s.agentdRunSkill)
	})

	r.Get("/oauth/result", s.oauthResult)
	r.Post("/webhooks/slack/events", s.slackEvents)
	r.Post("/webhooks/github/app", s.githubAppWebhook)
	r.Post("/webhooks/{provider}/{automation}", s.webhook)
	r.Get("/ws", s.websocket)
	s.root = r
	return r
}

func (s *Server) accessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		if requestID := middleware.GetReqID(r.Context()); requestID != "" {
			w.Header().Set("X-Request-Id", requestID)
		}
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		key := r.Method + ":" + strconv.Itoa(ww.Status())
		s.metricsMu.Lock()
		if s.httpCounts == nil {
			s.httpCounts = map[string]int{}
		}
		s.httpCounts[key]++
		s.metricsMu.Unlock()
		s.log.Info("http", "method", r.Method, "path", r.URL.Path, "status", ww.Status(), "ms", time.Since(start).Milliseconds(), "requestId", middleware.GetReqID(r.Context()))
	})
}

// ---- runs ----

func (s *Server) listRuns(w http.ResponseWriter, r *http.Request) {
	workspaceID := r.URL.Query().Get("workspace")
	if workspaceID == "" {
		workspaceID = "ws_default"
	}
	scope, ok := s.scopeOf(w, r, workspaceID)
	if !ok {
		return
	}
	runs, next, err := s.store.PageRuns(r.Context(), store.RunFilter{Workspaces: scope, Status: r.URL.Query().Get("status"), Attention: r.URL.Query().Get("attention") == "1",
		ExcludeRole: strings.TrimSpace(r.URL.Query().Get("excludeRole"))}, pageOf(r))
	if err != nil {
		writeListErr(w, err)
		return
	}
	writePage(w, "items", runs, next)
}

type createRunRequest struct {
	Work        domain.WorkRef `json:"work"`
	WorkspaceID string         `json:"workspaceId"`
	AgentID     string         `json:"agentId"`
	Repo        string         `json:"repo"`
	Base        string         `json:"base"`
	Branch      string         `json:"branch"`
	Prompt      string         `json:"prompt"`
	Priority    int            `json:"priority"`
}

func (s *Server) createRun(w http.ResponseWriter, r *http.Request) {
	var req createRunRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if req.Work.Provider == "" || req.Work.ID == "" {
		writeErr(w, http.StatusBadRequest, "E_WORK", "work.provider and work.id are required")
		return
	}
	if req.AgentID == "" {
		req.AgentID = "claude"
	}
	if req.WorkspaceID == "" {
		req.WorkspaceID = "ws_default"
	}
	if !s.requireWorkspace(w, r, req.WorkspaceID) {
		return
	}
	if req.Base == "" {
		req.Base = "main"
	}
	id := "run_" + ulid.Make().String()
	if req.Branch == "" {
		req.Branch = brand.BranchPrefix() + id[len(id)-8:]
	}
	title := req.Work.URL
	if title == "" {
		title = strings.TrimSpace(strings.SplitN(req.Prompt, "\n", 2)[0])
	}
	if title == "" {
		title = req.Work.Provider + " " + req.Work.ID
	}
	run := &domain.Run{
		ID:          id,
		WorkspaceID: req.WorkspaceID,
		Work:        req.Work,
		Snapshot:    domain.Snapshot{Title: title, Body: req.Prompt},
		AgentID:     req.AgentID,
		Status:      domain.RunQueued,
		Priority:    req.Priority,
		Repo:        req.Repo,
		Base:        req.Base,
		Branch:      req.Branch,
		Prompt:      req.Prompt,
		CreatedAt:   time.Now().UTC(),
	}
	if task, err := s.store.EnsureTaskIn(r.Context(), run.WorkspaceID, run.Work, run.Snapshot); err == nil && task != nil {
		run.TaskID = task.ID
	}
	run.CreatedBy = s.actingUser(r)
	if err := s.store.CreateRun(r.Context(), run); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if run.TaskID != "" {
		_ = s.store.SetTaskStatus(r.Context(), run.TaskID, domain.TaskInProgress)
	}
	_, _ = s.store.AppendEvent(r.Context(), run.ID, domain.EventRunCreated, map[string]any{
		"provider": run.Work.Provider,
		"url":      run.Work.URL,
		"agent":    run.AgentID,
	})
	s.log.Info("run created", "run", run.ID)
	writeJSON(w, http.StatusCreated, run)
}

func (s *Server) getRun(w http.ResponseWriter, r *http.Request) {
	run, err := s.store.GetRun(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if run == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "run not found")
		return
	}
	s.nameGuests(r.Context(), run)
	if run.Status == domain.RunQueued {
		run.WaitingFor = s.waitingFor(r.Context(), run)
	}
	writeJSON(w, http.StatusOK, run)
}

func (s *Server) cancelRun(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	run, err := s.store.GetRun(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if run == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "run not found")
		return
	}
	ok, err := s.cancelRunNow(r.Context(), id, "api")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if !ok {
		writeErr(w, http.StatusConflict, "E_STATE", "run is not cancellable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "cancelled"})
}

// cancelRunNow cancels a run and tells its machine to stop it. It reports
// false when the run had already ended.
func (s *Server) cancelRunNow(ctx context.Context, id, by string) (bool, error) {
	run, err := s.store.GetRun(ctx, id)
	if err != nil || run == nil {
		return false, err
	}
	ok, err := s.store.CancelRun(ctx, id)
	if err != nil || !ok {
		return false, err
	}
	if run.MachineID != "" {
		s.hub.Send(run.MachineID, hub.Message{Type: "run.cancel", RunID: id, Fence: run.Fence})
	}
	_, _ = s.store.AppendEvent(ctx, id, "run.cancelled", map[string]any{"by": by})
	s.dropRunMessages(ctx, id)
	return true, nil
}

func (s *Server) streamEvents(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	run, err := s.store.GetRun(r.Context(), id)
	if err != nil || run == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "run not found")
		return
	}
	if !s.requireWorkspace(w, r, run.WorkspaceID) {
		return
	}
	after, _ := strconv.Atoi(r.URL.Query().Get("after"))
	// A reconnecting client resumes from the last frame it received.
	if last, err := strconv.Atoi(r.Header.Get("Last-Event-ID")); err == nil {
		after = last
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "E_STREAM", "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	// Send the headers now so a client sees the stream open before the
	// first event, which may be minutes away.
	flusher.Flush()

	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.NewTimer(10 * time.Minute)
	defer deadline.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-deadline.C:
			fmt.Fprint(w, "event: timeout\ndata: {}\n\n")
			flusher.Flush()
			return
		case <-ticker.C:
			events, err := s.store.ListEvents(r.Context(), id, after)
			if err != nil {
				return
			}
			for _, ev := range events {
				raw, _ := json.Marshal(ev)
				fmt.Fprintf(w, "id: %d\ndata: %s\n\n", ev.Seq, raw)
				after = ev.Seq
			}
			if len(events) > 0 {
				flusher.Flush()
				continue
			}
			// Re-read the status: the run may have finished since the
			// stream opened, and the client is waiting for "end".
			if cur, err := s.store.GetRun(r.Context(), id); err == nil && cur != nil {
				run = cur
			}
			if run.Status.Terminal() {
				fmt.Fprint(w, "event: end\ndata: {}\n\n")
				flusher.Flush()
				return
			}
		}
	}
}

func (s *Server) listRuntimes(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"items": agent.RuntimeCatalog})
}

// ---- machines ----

func (s *Server) listMachines(w http.ResponseWriter, r *http.Request) {
	machines, err := s.store.ListMachines(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if machines == nil {
		machines = []*domain.Machine{}
	}
	for _, machine := range machines {
		describeDirect(machine)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": machines})
}

func (s *Server) getMachine(w http.ResponseWriter, r *http.Request) {
	machine, err := s.store.GetMachine(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if machine == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "machine not found")
		return
	}
	describeDirect(machine)
	writeJSON(w, http.StatusOK, machine)
}

type registerMachineRequest struct {
	Token    string            `json:"token"`
	Name     string            `json:"name"`
	Labels   []string          `json:"labels"`
	Agents   []string          `json:"agents"`
	Runtimes map[string]string `json:"runtimes"`
	// RuntimeDetails is sent by hosts that report per-backend status.
	RuntimeDetails []domain.RuntimeStatus `json:"runtimeDetails,omitempty"`
	Concurrency    int                    `json:"concurrency"`
	Version        string                 `json:"version"`
	Metrics        *domain.MachineMetrics `json:"metrics,omitempty"`
	// TerminalHost: agentd keeps shells in a host that outlives it, and
	// KeptTerminals are the ones still running there.
	TerminalHost  bool     `json:"terminalHost,omitempty"`
	KeptTerminals []string `json:"keptTerminals,omitempty"`
}

func (s *Server) setMachineStatus(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Status string `json:"status"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	switch req.Status {
	case "online", "offline", "draining":
	default:
		writeErr(w, http.StatusBadRequest, "E_STATUS", "status must be online, offline or draining")
		return
	}
	if err := s.store.SetMachineStatus(r.Context(), chi.URLParam(r, "id"), req.Status); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": req.Status})
}
func (s *Server) takeoverMachine(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TargetID string `json:"targetId"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	source := chi.URLParam(r, "id")
	if req.TargetID == "" || req.TargetID == source {
		writeErr(w, http.StatusBadRequest, "E_TARGET", "targetId must be another machine")
		return
	}
	machines, err := s.store.ListMachines(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	var target *domain.Machine
	for _, m := range machines {
		if m.ID == req.TargetID {
			target = m
			break
		}
	}
	if target == nil {
		writeErr(w, http.StatusBadRequest, "E_TARGET", "target machine not found")
		return
	}
	if target.Status != "online" || time.Since(target.LastSeen) > 45*time.Second {
		writeErr(w, http.StatusBadRequest, "E_TARGET_OFFLINE", "target machine must be online")
		return
	}

	agents, err := s.store.ListAgents(r.Context(), "")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	for _, agent := range agents {
		if agent.MachineID != source {
			continue
		}
		if !machineAcceptsBackend(target, agent.Backend) {
			writeErr(w, http.StatusBadRequest, "E_RUNTIME", "target machine does not support backend "+agent.Backend)
			return
		}
	}
	agentCount, runCount, err := s.store.TakeoverMachine(r.Context(), source, req.TargetID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"agents": agentCount, "runs": runCount})
}

func machineAcceptsBackend(m *domain.Machine, backend string) bool {
	if backend == "" {
		return true
	}
	if len(m.Runtimes) == 0 && len(m.Agents) == 0 {
		return true
	}
	if _, ok := m.Runtimes[backend]; ok {
		return true
	}
	for _, agent := range m.Agents {
		if agent == backend {
			return true
		}
	}
	return false
}

// registeredMachine is the registration response; the token is shown once.
type registeredMachine struct {
	*domain.Machine
	MachineToken string `json:"machineToken"`
}

func (s *Server) registerMachine(w http.ResponseWriter, r *http.Request) {
	var req registerMachineRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	// A machine that registered before comes back with its machine token,
	// so restarts need no new join token and keep the machine's identity.
	knownID, known := "", false
	if strings.HasPrefix(req.Token, "mtk_") {
		knownID, known = s.machineForToken(r.Context(), req.Token)
	}
	if !known && !s.authorizeMachineToken(r.Context(), req.Token) {
		writeErr(w, http.StatusUnauthorized, "E_JOIN_TOKEN", "invalid join token")
		return
	}
	if req.Name == "" {
		req.Name = "machine"
	}
	if req.Concurrency <= 0 {
		req.Concurrency = 2
	}
	machineID := "mch_" + ulid.Make().String()
	if known {
		machineID = knownID
	} else if name, existingID, err := s.claimMachineName(r.Context(), req.Name); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	} else {
		req.Name = name
		if existingID != "" {
			machineID = existingID
		}
	}
	m := &domain.Machine{
		ID:             machineID,
		Name:           req.Name,
		Labels:         req.Labels,
		Agents:         req.Agents,
		Runtimes:       req.Runtimes,
		RuntimeDetails: req.RuntimeDetails,
		Concurrency:    req.Concurrency,
		Status:         "online",
		Version:        req.Version,
		LastSeen:       time.Now().UTC(),
		Metrics:        req.Metrics,
	}
	if err := s.store.UpsertMachine(r.Context(), m); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	// Registration means agentd (re)started; runs it held before are orphans.
	s.reconcileMachine(r.Context(), m.ID)
	var keep []string
	if req.TerminalHost {
		keep = req.KeptTerminals
	}
	gone, err := s.store.ExitMachineTerminals(r.Context(), m.ID, keep)
	if err != nil {
		s.log.Warn("exit stale terminals", "machine", m.ID, "err", err)
	}
	if len(gone) > 0 {
		s.log.Info("exited stale terminals", "machine", m.ID, "terminals", len(gone))
		for _, id := range gone {
			s.programEnded(r.Context(), id)
			s.terminalChanged(r.Context(), id)
		}
	}
	// The machine keeps its token: a new one it failed to save would lock it out.
	token := req.Token
	if !known {
		var err error
		if token, err = s.issueMachineToken(r.Context(), m.ID); err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
	}
	s.log.Info("machine registered", "machine", m.ID, "name", m.Name, "returning", known)
	writeJSON(w, http.StatusCreated, registeredMachine{Machine: m, MachineToken: token})
}

// claimMachineName picks the name a machine without a machine token joins
// under. An offline machine of that name is taken over, since that is a
// reinstall that lost its token. An online one is another agentd — the
// desktop's and a standalone one on the same host share the hostname — so the
// newcomer gets the next free name instead of silently merging into it.
func (s *Server) claimMachineName(ctx context.Context, name string) (string, string, error) {
	for n := 1; ; n++ {
		candidate := name
		if n > 1 {
			candidate = fmt.Sprintf("%s-%d", name, n)
		}
		existing, err := s.store.GetMachineByName(ctx, candidate)
		if err != nil {
			return "", "", fmt.Errorf("look up machine %q: %w", candidate, err)
		}
		if existing == nil {
			return candidate, "", nil
		}
		if existing.Status != "online" {
			return candidate, existing.ID, nil
		}
	}
}

func (s *Server) heartbeat(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Runtimes       map[string]string      `json:"runtimes"`
		RuntimeDetails []domain.RuntimeStatus `json:"runtimeDetails"`
		Agents         []string               `json:"agents"`
		Metrics        *domain.MachineMetrics `json:"metrics,omitempty"`
	}
	// A heartbeat with an unreadable body still proves the host is alive.
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.RuntimeDetails != nil {
		if err := s.store.Heartbeat(r.Context(), chi.URLParam(r, "id")); err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
		if err := s.store.SetMachineRuntimes(r.Context(), chi.URLParam(r, "id"), req.Runtimes, req.RuntimeDetails, req.Agents); err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
	} else if len(req.Runtimes) > 0 {
		if err := s.store.Heartbeat(r.Context(), chi.URLParam(r, "id"), req.Runtimes); err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
	} else if err := s.store.Heartbeat(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if err := s.store.SetMachineMetrics(r.Context(), chi.URLParam(r, "id"), req.Metrics); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// ---- agent daemon ----

func (s *Server) lease(w http.ResponseWriter, r *http.Request) {
	machineID := r.URL.Query().Get("machineId")
	if machineID == "" {
		writeErr(w, http.StatusBadRequest, "E_MACHINE", "machineId is required")
		return
	}
	wait := 25 * time.Second
	if v := r.URL.Query().Get("wait"); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 && d <= 30*time.Second {
			wait = d
		}
	}
	deadline := time.Now().Add(wait)
	for {
		run, err := s.store.NextLease(r.Context(), machineID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
		if run != nil {
			if agent, err := s.store.GetAgent(r.Context(), run.AgentID); err == nil && agent != nil {
				run.Backend = agent.Backend
			}
			resume := scheduler.ResumeOf(r.Context(), s.store, run, machineID)
			run.Resume, run.ResumeWorktree = resume.Resume, resume.Worktree
			if run.SessionID == "" {
				run.SessionID = resume.SessionID
			} else {
				if sess, err := s.store.GetAgentSession(r.Context(), run.SessionID); err == nil && sess != nil {
					run.SessionRecordID = run.SessionID
					run.SessionID = sess.BackendSessionID
					if sess.WorktreeID != "" {
						if wt, err := s.store.GetWorktree(r.Context(), sess.WorktreeID); err == nil && wt != nil {
							run.WorktreePath = wt.Path
						}
					}
				}
			}
			if path, branch := scheduler.GroupWorktree(r.Context(), s.store, run, machineID); path != "" {
				run.WorktreePath, run.Branch = path, branch
			}
			s.resolveRunWorkdir(r.Context(), run)
			run.Prompt = scheduler.PromptForRun(r.Context(), s.store, run)
			if s.vault != nil {
				if cred, ok, err := s.vault.Get(r.Context(), "agent-env", run.AgentID); err == nil && ok && cred.AccessToken != "" {
					_ = json.Unmarshal([]byte(cred.AccessToken), &run.AgentEnv)
				}
			}
			// The agent's approval policy, skills and MCP servers go with the
			// run, as they do over the WebSocket transport.
			tools := scheduler.ToolsForRun(r.Context(), s.store, run, s.AssistantAuth(), time.Now())
			isolation, err := scheduler.IsolationFor(r.Context(), s.store, run)
			if err != nil {
				// Leased but not started: the lease runs out and it is tried again.
				writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
				return
			}
			if isolation != nil && isolation.Guest {
				run.AgentEnv = nil // the owner's, and an agent can print it
			}
			if isolation != nil {
				// Isolation may have been turned on after the run was given to
				// this machine. One too old to know it would run without walls.
				backend := run.Backend
				if backend == "" {
					backend = run.AgentID
				}
				m, err := s.store.GetMachine(r.Context(), machineID)
				if err != nil || m == nil || scheduler.WhyNotIsolated(m, backend, isolation.Guest) != "" {
					writeErr(w, http.StatusConflict, "E_ISOLATION", "this machine cannot isolate the run")
					return
				}
			}
			run.Model = tools.Model
			writeJSON(w, http.StatusOK, leasedRun{Run: run, AskTools: tools.AskTools, SkillDocs: tools.SkillDocs, MCPServers: tools.MCPServers, Isolation: isolation})
			return
		}
		if time.Now().After(deadline) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func (s *Server) renewLease(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MachineID string `json:"machineId"`
		Fence     int64  `json:"fence"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	ok, err := s.store.RenewLease(r.Context(), chi.URLParam(r, "id"), req.MachineID, req.Fence, time.Now().Add(s.cfg.LeaseTTL))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if !ok {
		writeErr(w, http.StatusConflict, "E_LEASE", "lease not held")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) startRun(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	ok, err := s.store.UpdateStatus(r.Context(), id, domain.RunLeased, domain.RunRunning, "", "")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if !ok {
		writeErr(w, http.StatusConflict, "E_STATE", "run is not leased")
		return
	}
	_, _ = s.store.AppendEvent(r.Context(), id, domain.EventRunStarted, map[string]any{})
	s.runStarted(r.Context(), id)
	writeJSON(w, http.StatusOK, map[string]string{"status": "running"})
}

type eventRequest struct {
	Type    string         `json:"type"`
	Payload map[string]any `json:"payload"`
	Fence   int64          `json:"fence"`
}

func (s *Server) appendRunEvent(w http.ResponseWriter, r *http.Request) {
	var req eventRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if req.Type == "" {
		writeErr(w, http.StatusBadRequest, "E_EVENT", "type is required")
		return
	}
	id := chi.URLParam(r, "id")
	if req.Fence > 0 {
		ok, err := s.store.CheckFence(r.Context(), id, req.Fence)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
		if !ok {
			writeErr(w, http.StatusConflict, "E_FENCE", "stale fence")
			return
		}
	}
	if req.Type == "workspace.ready" {
		path, _ := req.Payload["path"].(string)
		branch, _ := req.Payload["branch"].(string)
		if err := s.store.MarkWorktreeReady(r.Context(), id, path, branch); err != nil {
			s.log.Warn("record worktree", "run", id, "err", err)
		}
	}
	ev, err := s.store.AppendEvent(r.Context(), id, req.Type, req.Payload)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	s.recordSessionEvent(r.Context(), id, &ev)
	s.recordRunMessage(r.Context(), id, ev.Type, ev.Payload)
	s.recordAgentQuestion(r.Context(), id, &ev)
	writeJSON(w, http.StatusCreated, ev)
}

type finishRequest struct {
	Status  string `json:"status"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Fence   int64  `json:"fence"`
}

func (s *Server) runUsage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		InputTokens      int     `json:"inputTokens"`
		OutputTokens     int     `json:"outputTokens"`
		CacheReadTokens  int     `json:"cacheReadTokens"`
		CacheWriteTokens int     `json:"cacheWriteTokens"`
		CostUSD          float64 `json:"costUsd"`
		Estimated        bool    `json:"estimated"`
		Model            string  `json:"model"`
		Fence            int64   `json:"fence"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if err := s.store.SetRunUsage(r.Context(), chi.URLParam(r, "id"), req.InputTokens, req.OutputTokens, req.CacheReadTokens, req.CacheWriteTokens, req.CostUSD, req.Estimated, req.Model); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) agentdRunStatus(w http.ResponseWriter, r *http.Request) {
	run, err := s.store.GetRun(r.Context(), chi.URLParam(r, "id"))
	if err != nil || run == nil {
		writeErr(w, http.StatusNotFound, "E_RUN", "run not found")
		return
	}
	messages, err := s.pendingRunMessages(r.Context(), run.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": run.ID, "status": run.Status, "messages": messages})
}
func (s *Server) finishRun(w http.ResponseWriter, r *http.Request) {
	var req finishRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	status := domain.RunStatus(req.Status)
	if status != domain.RunSucceeded && status != domain.RunFailed {
		writeErr(w, http.StatusBadRequest, "E_STATUS", "status must be succeeded or failed")
		return
	}
	id := chi.URLParam(r, "id")
	if req.Fence > 0 {
		ok, err := s.store.CheckFence(r.Context(), id, req.Fence)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
		if !ok {
			writeErr(w, http.StatusConflict, "E_FENCE", "stale fence")
			return
		}
	}
	if status == domain.RunFailed && s.retryLater(r.Context(), id, req.Code) {
		writeJSON(w, http.StatusOK, map[string]string{"status": string(domain.RunQueued)})
		return
	}
	ok, err := s.store.UpdateStatus(r.Context(), id, domain.RunRunning, status, req.Code, req.Message)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if !ok {
		writeErr(w, http.StatusConflict, "E_STATE", "run is not running")
		return
	}
	_, _ = s.store.AppendEvent(r.Context(), id, domain.EventRunFinished, map[string]any{
		"status": string(status),
		"code":   req.Code,
	})
	if status == domain.RunFailed {
		s.recordSessionFailure(r.Context(), id, req.Code, req.Message)
	}
	if run, err := s.store.GetRun(r.Context(), id); err == nil && run != nil {
		s.runFinished(r.Context(), run, status, req.Message)
		s.enqueueWritebacks(r.Context(), run)
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": string(status)})
}

// ---- webhooks ----

// ---- helpers ----

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, errCode, msg string) {
	writeJSON(w, code, map[string]any{
		"error": map[string]string{"code": errCode, "message": msg},
	})
}

// leasedRun is a run as agentd leases it: with what its agent brings.
type leasedRun struct {
	*domain.Run
	AskTools   []string             `json:"askTools"`
	SkillDocs  []scheduler.SkillDoc `json:"skillDocs"`
	MCPServers []agent.MCPServer    `json:"mcpServers"`
	Isolation  *domain.Isolation    `json:"isolation,omitempty"`
}

// AssistantAuth is how runs get their plane tokens; the scheduler's lease
// path uses the same.
func (s *Server) AssistantAuth() scheduler.AssistantAuth {
	return scheduler.AssistantAuth{Key: []byte(s.cfg.SessionKey), User: s.cfg.User, Docs: s.hasDocSources}
}
