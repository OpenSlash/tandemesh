// Package app assembles the control plane from its parts.
//
// It exists so the HTTP binary, tests and a future Wails shell can start the
// same object graph in-process instead of duplicating wiring.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/OpenSlash/tandemesh/internal/api"
	"github.com/OpenSlash/tandemesh/internal/automation"
	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/connections"
	"github.com/OpenSlash/tandemesh/internal/credentials"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/githubapp"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/integration/builtin"
	"github.com/OpenSlash/tandemesh/internal/scheduler"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/internal/tailnet"
	"github.com/OpenSlash/tandemesh/internal/writeback"
	"github.com/OpenSlash/tandemesh/pkg/integration"
	"github.com/OpenSlash/tandemesh/pkg/integration/remote"
)

// App owns the running control plane.
type App struct {
	Store    *store.Store
	Vault    *credentials.Vault
	Registry *integration.Registry
	Hub      *hub.Hub
	Handler  http.Handler

	cancel  context.CancelFunc
	tailnet *tailnet.Node
}

// New builds and starts the control plane.
func New(ctx context.Context, cfg config.Config, log *slog.Logger) (*App, error) {
	if err := cfg.CheckSecrets(); err != nil {
		return nil, err
	}
	profile := strings.ToLower(cfg.Profile)
	if profile == "public" {
		if !strings.EqualFold(cfg.AuthMode, "basic") || cfg.AdminPassword == "" {
			return nil, fmt.Errorf("public profile requires TANDEMESH_AUTH=basic and TANDEMESH_ADMIN_PASSWORD")
		}
		if cfg.PublicURL == "" {
			return nil, fmt.Errorf("public profile requires TANDEMESH_PUBLIC_URL")
		}
		if !strings.HasPrefix(cfg.PublicURL, "https://") && !cfg.AllowInsecure {
			return nil, fmt.Errorf("public profile requires an https TANDEMESH_PUBLIC_URL")
		}
	}
	st, err := store.Open(cfg.DBPath)
	if err != nil {
		return nil, err
	}
	if err := st.Migrate(ctx); err != nil {
		_ = st.Close()
		return nil, err
	}
	if cfg.LocalRebuild {
		if err := st.RebuildLocalOnly(ctx); err != nil {
			return nil, err
		}
	}
	vault, err := credentials.New(st, cfg.MasterKey, log)
	if err != nil {
		_ = st.Close()
		return nil, err
	}
	h := hub.New()
	registry, err := builtin.Registry(builtin.WebhookSecrets{
		GitHub: cfg.GitHubWebhookSecret, GitLab: cfg.GitLabWebhookSecret, Jira: cfg.JiraWebhookSecret,
		Linear: cfg.LinearWebhookSecret, Plane: cfg.PlaneWebhookSecret,
	})
	if err != nil {
		_ = st.Close()
		return nil, err
	}

	runCtx, cancel := context.WithCancel(ctx)
	pluginDir := cfg.PluginDir
	if pluginDir == "" {
		pluginDir = filepath.Join(cfg.DataDir(), "plugins")
	}
	remote.LoadDir(runCtx, pluginDir, registry, log)
	ghapp := githubapp.New(cfg.GitHubAppID, cfg.GitHubAppSlug, cfg.GitHubAppPrivateKey, cfg.GitHubAPIURL)
	ghapp.WebhookSecret = cfg.GitHubAppWebhookSecret
	creds := func(provider, connectionID, accountID string) integration.Credential {
		if provider == "github" && connectionID != "" && ghapp.Enabled() {
			if conn, err := st.GetConnection(context.Background(), connectionID); err == nil && conn != nil && conn.AuthMethod == "github_app" {
				if accounts, err := st.ListConnectionAccounts(context.Background(), connectionID); err == nil {
					for _, account := range accounts {
						if account.IsDefault && account.ExternalID != "" {
							if id, err := strconv.ParseInt(account.ExternalID, 10, 64); err == nil {
								if token, _, err := ghapp.InstallationToken(context.Background(), id); err == nil {
									return integration.Credential{Provider: provider, AccessToken: token}
								}
							}
						}
					}
				}
			}
		}
		subject := connectionID
		if accountID != "" {
			if account, err := st.GetConnectionAccount(context.Background(), accountID); err == nil && account != nil && account.CredentialSubject != "" {
				subject = account.CredentialSubject
			}
		}
		if subject == "" {
			subject = "default"
		}
		if stored, ok, err := vault.Ensure(context.Background(), provider, subject); err == nil && ok && stored.AccessToken != "" {
			return stored
		}
		return integration.Credential{Provider: provider}
	}
	wb := writeback.New(st, registry, creds, log)
	wb.Policy = func(ctx context.Context, w *domain.Writeback) bool {
		return st.WritebackAllowed(ctx, w.Provider, w.ConnectionID, w.Work.Instance)
	}
	go wb.Run(runCtx)
	go connections.New(st, registry, vault, log).Run(runCtx)

	sch := scheduler.New(st, h, cfg.LeaseTTL, cfg.MaxAttempts, log)
	sch.SetLimits(cfg.MaxActivePerWorkspace, cfg.MaxActivePerAgent)
	sch.SetResumeGrace(cfg.ResumeGrace)
	sch.SetAssistantAuth(scheduler.AssistantAuth{Key: []byte(cfg.SessionKey), User: cfg.User})

	server := api.New(cfg, st, sch, h, registry, vault, log)
	sch.SetRequeueHook(server.AnnounceRequeued)
	automations := automation.New(st, log)
	automations.StartGroup = server.StartAutomationGroup
	automations.StartRun = server.StartScheduledAutomation
	go automations.Run(runCtx)
	go sch.Run(runCtx)
	// Refresh uses the same OAuth apps as sign-in, including ones saved in the UI.
	vault.RefreshClient = server.OAuthRefreshClient
	server.ConfigureGitHubApp(ghapp)
	server.LoadGitHubApp(runCtx)
	server.FillAccountServers(runCtx)
	go server.SyncLoop(runCtx)
	go server.PullRequestSyncLoop(runCtx)
	go server.PullRequestEventLoop(runCtx)
	go server.GroupRunLoop(runCtx)
	server.ResumeImports(runCtx)
	go server.RetryDeliveriesLoop(runCtx)
	go server.StartReminders(runCtx)
	go server.StartChatListeners(runCtx)
	handler := server.Router()
	node, err := tailnet.Start(tailnet.Config(cfg.Tailscale), handler, log)
	if err != nil {
		cancel()
		_ = st.Close() // the start error is the one to report
		return nil, fmt.Errorf("start tailscale: %w", err)
	}
	server.SetTailnet(node)
	return &App{Store: st, Vault: vault, Registry: registry, Hub: h, Handler: handler, cancel: cancel, tailnet: node}, nil
}

// Close stops background workers and closes the database.
func (a *App) Close() error {
	if a.cancel != nil {
		a.cancel()
	}
	if err := a.tailnet.Close(); err != nil {
		slog.Default().Warn("close tailscale", "err", err)
	}
	if a.Store != nil {
		return a.Store.Close()
	}
	return nil
}
