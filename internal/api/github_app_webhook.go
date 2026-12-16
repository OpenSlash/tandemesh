package api

import (
	"bytes"
	"context"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/ingress"
)

type appWebhookContextKey struct{}

func appWebhookVerified(ctx context.Context) bool {
	ok, _ := ctx.Value(appWebhookContextKey{}).(bool)
	return ok
}

// githubAppWebhook resolves an app-level GitHub webhook to a repository
// binding, then reuses the automation-scoped webhook pipeline.
func (s *Server) githubAppWebhook(w http.ResponseWriter, r *http.Request) {
	secret := s.cfg.GitHubAppWebhookSecret
	if current := s.githubApp.Current().WebhookSecret; current != "" {
		secret = current
	}
	if secret == "" {
		writeErr(w, http.StatusBadRequest, "E_APP", "GitHub App webhook secret is not configured")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", "body too large")
		return
	}
	if err := ingress.VerifyGitHub(secret, body, r.Header.Get("X-Hub-Signature-256")); err != nil {
		writeErr(w, http.StatusUnauthorized, "E_SIG", "signature verification failed")
		return
	}
	if ad, ok := s.integrations.Get("github"); ok && ad.Webhook != nil {
		if ev, err := ad.Webhook.Parse(body); err == nil {
			if ev.Push != nil {
				deliveryID := s.recordAppDelivery(r.Context(), r.Header.Get("X-GitHub-Delivery"), "push", body)
				linked := 0
				if binding, _ := s.store.FindBinding(r.Context(), "github", ev.Push.Repo); binding != nil {
					linked = s.linkPushEvent(r.Context(), "github", ev.Push, binding)
				}
				_ = s.store.UpdateWebhookDelivery(r.Context(), deliveryID, "accepted", "", "")
				writeJSON(w, http.StatusAccepted, map[string]any{"linked": linked})
				return
			}
			if ev.PullRequest != nil {
				binding, _ := s.store.FindBinding(r.Context(), "github", ev.PullRequest.Repo)
				writeJSON(w, http.StatusAccepted, s.receivePullRequest(r.Context(), "github", r.Header.Get("X-GitHub-Delivery"), "", ev, binding, nil))
				return
			}
			if ev.Kind == "skip" {
				writeJSON(w, http.StatusOK, map[string]string{"skipped": "SKIP_EVENT"})
				return
			}
		}
	}
	payload, err := ingress.ParseGitHub(body)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]string{"skipped": "NON_ISSUE_EVENT"})
		return
	}
	if payload.Repository.FullName == "" {
		writeJSON(w, http.StatusOK, map[string]string{"skipped": "NO_REPOSITORY"})
		return
	}
	binding, err := s.store.FindBinding(r.Context(), "github", payload.Repository.FullName)
	if err != nil || binding == nil {
		writeJSON(w, http.StatusOK, map[string]string{"skipped": "NO_BINDING"})
		return
	}
	conn, err := s.store.GetConnection(r.Context(), binding.ConnectionID)
	if err != nil || conn == nil {
		writeErr(w, http.StatusNotFound, "E_CONNECTION", "connection not found")
		return
	}
	// The App's single endpoint hands the event to the connection's intake,
	// which routes it through bindings.
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("provider", "github")
	rctx.URLParams.Add("automation", conn.ID)
	ctx := context.WithValue(r.Context(), chi.RouteCtxKey, rctx)
	ctx = context.WithValue(ctx, appWebhookContextKey{}, true)
	r = r.WithContext(ctx)
	r.Body = io.NopCloser(bytes.NewReader(body))
	s.webhook(w, r)
}

func (s *Server) recordAppDelivery(ctx context.Context, delivery, kind string, body []byte) string {
	id := "whd_" + ulid.Make().String()
	_ = s.store.CreateWebhookDelivery(ctx, &domain.WebhookDelivery{
		ID: id, Provider: "github", Delivery: delivery, Kind: kind, Body: string(body),
	})
	return id
}
