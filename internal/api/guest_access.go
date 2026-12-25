package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/OpenSlash/tandemesh/internal/assistant"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/internal/tailnet"
)

// guestPath is everything a guest can reach. These routes have a router and
// credentials of their own, so a route or a field added for the owner stays
// closed to guests until someone adds it here.
const guestPath = tailnet.GuestPrefix

type guestContextKey struct{}

func guestOf(r *http.Request) *domain.Guest {
	guest, _ := r.Context().Value(guestContextKey{}).(*domain.Guest)
	return guest
}

// guestGate splits guests from everyone else before any other sign-in rule
// runs: the owner's credentials mean nothing on guest routes, and a guest's
// mean nothing anywhere else, even on a plane that asks for no token.
func (s *Server) guestGate(next http.Handler) http.Handler {
	guests := s.accessLog(s.guestRouter())
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, guestPath) {
			guests.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(bearerCredential(r), guestTokenPrefix) {
			writeErr(w, http.StatusForbidden, "E_FORBIDDEN", "not available to guests")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) guestRouter() http.Handler {
	r := chi.NewRouter()
	r.Route(strings.TrimSuffix(guestPath, "/"), func(r chi.Router) {
		r.Post("/invitation", s.previewInvitation)
		r.Post("/join", s.acceptInvitation)
		r.Group(func(r chi.Router) {
			r.Use(s.guestAuth)
			r.Get("/session", s.guestSession)
			r.Get("/tasks", s.guestTasks)
			r.Get("/tasks/{id}", s.guestTask)
			r.Get("/tasks/{id}/comments", s.guestTaskComments)
			r.Get("/runs/{id}/transcript", s.guestRun(s.writeRunTranscript))
			r.Get("/runs/{id}/diff", s.guestRun(s.writeRunDiff))
			r.Group(func(r chi.Router) {
				r.Use(guestCollaborates)
				r.Get("/agents", s.guestAgents)
				r.Post("/tasks/{id}/runs", s.startGuestRun)
				r.Post("/runs/{id}/cancel", s.guestRun(s.cancelGuestRun))
				r.Get("/conversations", s.guestChats)
				r.Post("/conversations", s.openGuestSession)
				r.Post("/tasks/{id}/conversations", s.openGuestChat)
				r.Get("/conversations/{id}", s.guestChat(s.readGuestChat))
				r.Post("/conversations/{id}/messages", s.guestChat(s.sayInGuestChat))
				r.Post("/conversations/{id}/stop", s.guestChat(s.stopGuestChat))
			})
		})
	})
	return r
}

func (s *Server) guestAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := bearerCredential(r)
		if !strings.HasPrefix(token, guestTokenPrefix) {
			writeErr(w, http.StatusUnauthorized, "E_GUEST_TOKEN", "guest credential required")
			return
		}
		guest, err := s.store.GuestByToken(r.Context(), hashCredential(token), time.Now())
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusUnauthorized, "E_GUEST_TOKEN", "this access has ended")
			return
		}
		if err != nil {
			// Not 401: the app takes that as the access having ended.
			s.log.Warn("check guest credential", "error", err)
			writeErr(w, http.StatusServiceUnavailable, "E_UNAVAILABLE", "could not check the credential, try again")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), guestContextKey{}, guest)))
	})
}

// guestSessionView is what a guest is told about their access.
type guestSessionView struct {
	Name          string    `json:"name"`
	Role          string    `json:"role"`
	WorkspaceName string    `json:"workspaceName"`
	ExpiresAt     time.Time `json:"expiresAt"`
}

func (s *Server) guestView(ctx context.Context, guest *domain.Guest) (guestSessionView, error) {
	view := guestSessionView{Name: guest.Name, Role: guest.Role, ExpiresAt: guest.ExpiresAt}
	workspace, err := s.store.GetWorkspace(ctx, guest.WorkspaceID)
	if workspace != nil {
		view.WorkspaceName = workspace.Name
	}
	return view, err
}

type invitationRequest struct {
	Invite     string `json:"invite"`
	DeviceName string `json:"deviceName"`
}

func readInvitation(w http.ResponseWriter, r *http.Request) (invitationRequest, bool) {
	var req invitationRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BAD_REQUEST", "invalid JSON body")
		return req, false
	}
	req.Invite = strings.TrimSpace(req.Invite)
	return req, true
}

func (s *Server) writeInvitationErr(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "E_INVITE_INVALID", "the invitation is used, expired or withdrawn")
		return
	}
	s.log.Warn("read invitation", "error", err)
	writeErr(w, http.StatusInternalServerError, "E_DB", "could not read the invitation")
}

// previewInvitation says what an invitation gives without using it up, so
// the app can ask before joining.
func (s *Server) previewInvitation(w http.ResponseWriter, r *http.Request) {
	req, ok := readInvitation(w, r)
	if !ok {
		return
	}
	guest, err := s.store.OpenInvitation(r.Context(), hashCredential(req.Invite), time.Now())
	if err != nil {
		s.writeInvitationErr(w, err)
		return
	}
	view, err := s.guestView(r.Context(), guest)
	if err != nil {
		s.writeInvitationErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) acceptInvitation(w http.ResponseWriter, r *http.Request) {
	req, ok := readInvitation(w, r)
	if !ok {
		return
	}
	device := []rune(strings.TrimSpace(req.DeviceName))
	if len(device) > 80 {
		device = device[:80]
	}
	secret, err := randomHex(32)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_INTERNAL", "generate credential")
		return
	}
	token := guestTokenPrefix + secret
	guest, err := s.store.AcceptInvitation(r.Context(), hashCredential(req.Invite), hashCredential(token), string(device), time.Now())
	if err != nil {
		s.writeInvitationErr(w, err)
		return
	}
	s.auditGuest(r, guest, "guest:"+guest.ID, "guest.join")
	view, err := s.guestView(r.Context(), guest)
	if err != nil {
		// The invitation is spent, so the credential must still be handed over.
		s.log.Warn("read workspace for guest", "error", err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "session": view})
}

func (s *Server) guestSession(w http.ResponseWriter, r *http.Request) {
	view, err := s.guestView(r.Context(), guestOf(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", "could not read the workspace")
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// guestTaskView and guestRunView list what a guest sees, field by field.
// Machine paths, prompts, environment values and raw errors stay out.
type guestTaskView struct {
	ID             string    `json:"id"`
	Provider       string    `json:"provider"`
	InstanceName   string    `json:"instanceName,omitempty"`
	WorkID         string    `json:"workId"`
	URL            string    `json:"url,omitempty"`
	Title          string    `json:"title"`
	Body           string    `json:"body"`
	Labels         []string  `json:"labels"`
	Author         string    `json:"author,omitempty"`
	Status         string    `json:"status"`
	PlatformState  string    `json:"platformState,omitempty"`
	ExecutionState string    `json:"executionState,omitempty"`
	RunCount       int       `json:"runCount"`
	ActiveRuns     int       `json:"activeRuns"`
	CommentCount   int       `json:"commentCount"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

func guestTaskOf(t *domain.Task) guestTaskView {
	labels := t.Labels
	if labels == nil {
		labels = []string{}
	}
	return guestTaskView{ID: t.ID, Provider: t.Provider, InstanceName: t.InstanceName, WorkID: t.WorkID, URL: t.URL,
		Title: t.Title, Body: t.Body, Labels: labels, Author: t.Author, Status: t.Status, PlatformState: t.PlatformState,
		ExecutionState: t.ExecutionState, RunCount: t.RunCount, ActiveRuns: t.ActiveRuns, CommentCount: t.CommentCount,
		CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt}
}

type guestRunView struct {
	ID           string           `json:"id"`
	AgentName    string           `json:"agentName,omitempty"`
	Status       domain.RunStatus `json:"status"`
	Branch       string           `json:"branch,omitempty"`
	Model        string           `json:"model,omitempty"`
	InputTokens  int              `json:"inputTokens"`
	OutputTokens int              `json:"outputTokens"`
	ErrorCode    string           `json:"errorCode,omitempty"`
	// Mine: this guest started it, and may stop it.
	Mine      bool       `json:"mine"`
	CreatedAt time.Time  `json:"createdAt"`
	StartedAt *time.Time `json:"startedAt,omitempty"`
	EndedAt   *time.Time `json:"endedAt,omitempty"`
}

func (s *Server) guestTasks(w http.ResponseWriter, r *http.Request) {
	page := pageOf(r)
	tasks, next, err := s.store.PageTasks(r.Context(), store.TaskFilter{
		Workspaces: []string{guestOf(r).WorkspaceID}, Status: r.URL.Query().Get("status"), Limit: page.Limit, Cursor: page.Cursor})
	if errors.Is(err, store.ErrBadCursor) {
		writeListErr(w, err)
		return
	}
	if err != nil {
		s.log.Warn("list tasks for guest", "error", err)
		writeErr(w, http.StatusInternalServerError, "E_DB", "could not read the tasks")
		return
	}
	s.enrichTaskInstanceNames(r.Context(), tasks)
	views := make([]guestTaskView, 0, len(tasks))
	for _, task := range tasks {
		views = append(views, guestTaskOf(task))
	}
	writePage(w, "items", views, next)
}

// guestTaskByID loads a task of the guest's workspace. Another workspace's
// task answers like a missing one, so ids cannot be probed.
func (s *Server) guestTaskByID(w http.ResponseWriter, r *http.Request) *domain.Task {
	task, err := s.store.GetTask(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", "could not read the task")
		return nil
	}
	if task == nil || task.WorkspaceID != guestOf(r).WorkspaceID {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "task not found")
		return nil
	}
	return task
}

func (s *Server) guestTask(w http.ResponseWriter, r *http.Request) {
	task := s.guestTaskByID(w, r)
	if task == nil {
		return
	}
	s.enrichTaskInstanceNames(r.Context(), []*domain.Task{task})
	runs, err := s.store.ListRunsByTask(r.Context(), task.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", "could not read the task's runs")
		return
	}
	views := make([]guestRunView, 0, len(runs))
	for _, run := range runs {
		agentName, visible, err := s.guestSeesRun(r.Context(), guestOf(r), run)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", "could not read the task's agents")
			return
		}
		if !visible {
			continue
		}
		views = append(views, guestRunView{ID: run.ID, AgentName: agentName, Status: run.Status, Branch: run.Branch,
			Model: run.Model, InputTokens: run.InputTokens, OutputTokens: run.OutputTokens, ErrorCode: run.ErrorCode,
			Mine:      run.CreatedBy == domain.GuestActor(guestOf(r).ID),
			CreatedAt: run.CreatedAt, StartedAt: run.StartedAt, EndedAt: run.EndedAt})
	}
	writeJSON(w, http.StatusOK, map[string]any{"task": guestTaskOf(task), "runs": views})
}

func (s *Server) guestTaskComments(w http.ResponseWriter, r *http.Request) {
	task := s.guestTaskByID(w, r)
	if task == nil {
		return
	}
	comments, err := s.store.ListTaskComments(r.Context(), task.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", "could not read the comments")
		return
	}
	if comments == nil {
		comments = []*domain.TaskComment{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": comments})
}

// guestSeesRun keeps guests to work on tasks: a run without one is the
// owner's own chat, and the assistant works across the whole plane. It also
// returns the agent's name.
func (s *Server) guestSeesRun(ctx context.Context, guest *domain.Guest, run *domain.Run) (string, bool, error) {
	if run.WorkspaceID != guest.WorkspaceID || run.TaskID == "" {
		return "", false, nil
	}
	if run.AgentID == "" {
		return "", true, nil
	}
	mine := run.CreatedBy == domain.GuestActor(guest.ID)
	agent, err := s.store.GetAgent(ctx, run.AgentID)
	if err != nil {
		return "", false, err
	}
	if agent == nil {
		// The agent was deleted, so nothing says whether it was the assistant;
		// guests never start that one.
		return "", mine, nil
	}
	return agent.Name, agent.Role != assistant.Role, nil
}

func (s *Server) guestRun(write func(http.ResponseWriter, *http.Request, *domain.Run)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		run, err := s.store.GetRun(r.Context(), chi.URLParam(r, "id"))
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", "could not read the run")
			return
		}
		visible := false
		if run != nil {
			if _, visible, err = s.guestSeesRun(r.Context(), guestOf(r), run); err != nil {
				writeErr(w, http.StatusInternalServerError, "E_DB", "could not read the run")
				return
			}
		}
		if !visible {
			writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "run not found")
			return
		}
		write(w, r, run)
	}
}
