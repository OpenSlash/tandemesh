package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/credentials"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/integration/github"
	"github.com/OpenSlash/tandemesh/internal/store"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestVerifyWebhookRequiresSecretWhenConfigured(t *testing.T) {
	body := []byte(`{"zen":"keep it logically awesome"}`)
	plain := integration.NewRegistry()
	if err := plain.Register(github.New("")); err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{WebhookRequireSecret: true}, nil, nil, hub.New(), plain, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ad, _ := plain.Get("github")
	req := httptest.NewRequest(http.MethodPost, "/webhooks/github/bind", nil)
	if _, err := srv.verifyWebhook(t.Context(), "github", "conn", ad.Webhook, req, body); err == nil {
		t.Fatal("unsigned webhook accepted with require-secret on")
	}
	env := integration.NewRegistry()
	if err := env.Register(github.New("env-secret")); err != nil {
		t.Fatal(err)
	}
	srv = New(config.Config{WebhookRequireSecret: true}, nil, nil, hub.New(), env, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ad, _ = env.Get("github")
	req = httptest.NewRequest(http.MethodPost, "/webhooks/github/bind", nil)
	mac := hmac.New(sha256.New, []byte("env-secret"))
	mac.Write(body)
	req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	if _, err := srv.verifyWebhook(t.Context(), "github", "conn", ad.Webhook, req, body); err != nil {
		t.Fatalf("signed webhook with adapter secret rejected: %v", err)
	}
}

func TestVerifyWebhookSelectsPerHookSecret(t *testing.T) {
	body := []byte(`{"zen":"keep it logically awesome"}`)
	st, err := store.Open(filepath.Join(t.TempDir(), "hook-secret.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	vault := testVault(t, st,
		integration.Credential{Provider: "github", Subject: "webhook:conn:acme/api", AccessToken: "hook-secret"},
		integration.Credential{Provider: "github", Subject: "webhook-hooks:conn", AccessToken: "1"},
	)
	reg := integration.NewRegistry()
	if err := reg.Register(github.New("")); err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{WebhookRequireSecret: true}, st, nil, hub.New(), reg, vault, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ad, _ := reg.Get("github")
	req := httptest.NewRequest(http.MethodPost, "/webhooks/github/conn?hook=acme%2Fapi", nil)
	mac := hmac.New(sha256.New, []byte("hook-secret"))
	mac.Write(body)
	req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	if scope, err := srv.verifyWebhook(t.Context(), "github", "conn", ad.Webhook, req, body); err != nil || scope != "acme/api" {
		t.Fatalf("per-hook secret: scope=%q err=%v", scope, err)
	}
	unsigned := httptest.NewRequest(http.MethodPost, "/webhooks/github/conn?hook=acme%2Fapi", nil)
	if _, err := srv.verifyWebhook(t.Context(), "github", "conn", ad.Webhook, unsigned, body); err == nil {
		t.Fatal("unsigned request accepted for a hook with a stored secret")
	}
}

func TestVerifyWebhookPrefersScopedSecret(t *testing.T) {
	body := []byte(`{"zen":"keep it logically awesome"}`)
	st, err := store.Open(filepath.Join(t.TempDir(), "both-secrets.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	vault := testVault(t, st,
		integration.Credential{Provider: "github", Subject: "webhook:conn", AccessToken: "connection-secret"},
		integration.Credential{Provider: "github", Subject: "webhook:conn:acme/api", AccessToken: "hook-secret"},
		integration.Credential{Provider: "github", Subject: "webhook-hooks:conn", AccessToken: "1"},
	)
	reg := integration.NewRegistry()
	if err := reg.Register(github.New("")); err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{WebhookRequireSecret: true}, st, nil, hub.New(), reg, vault, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ad, _ := reg.Get("github")
	signed := func(secret, target string) *http.Request {
		req := httptest.NewRequest(http.MethodPost, target, nil)
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(body)
		req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		return req
	}
	if scope, err := srv.verifyWebhook(t.Context(), "github", "conn", ad.Webhook, signed("hook-secret", "/webhooks/github/conn?hook=acme%2Fapi"), body); err != nil || scope != "acme/api" {
		t.Fatalf("scoped delivery with both secrets: scope=%q err=%v", scope, err)
	}
	if scope, err := srv.verifyWebhook(t.Context(), "github", "conn", ad.Webhook, signed("connection-secret", "/webhooks/github/conn"), body); err != nil || scope != "" {
		t.Fatalf("unscoped delivery: scope=%q err=%v", scope, err)
	}
}

func TestVerifyWebhookRejectsUnreadableSecret(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "bad-secret.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := t.Context()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	other, err := credentials.New(st, "other-master-key", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if err := other.Put(ctx, integration.Credential{Provider: "github", Subject: "webhook:conn_gh", AccessToken: "unreadable"}); err != nil {
		t.Fatal(err)
	}
	reg := integration.NewRegistry()
	if err := reg.Register(github.New("")); err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{}, st, nil, hub.New(), reg, testVault(t, st), slog.New(slog.NewTextHandler(io.Discard, nil)))
	ad, _ := reg.Get("github")
	req := httptest.NewRequest(http.MethodPost, "/webhooks/github/conn_gh", nil)
	if _, err := srv.verifyWebhook(ctx, "github", "conn_gh", ad.Webhook, req, []byte(`{}`)); err == nil {
		t.Fatal("unreadable stored secret fell back to unsigned verification")
	}
}

type generatedSecretRegistrar struct{}

func (generatedSecretRegistrar) RegisterWebhook(context.Context, integration.Credential, string, string, string) (string, error) {
	return "wh_1", nil
}
func (generatedSecretRegistrar) RegisterWebhookWithSecret(context.Context, integration.Credential, string, string, string) (string, string, error) {
	return "wh_1", "plane_wh_generated", nil
}

func TestRegisterWebhookStoresGeneratedSecret(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "secret.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	vault := testVault(t, st)
	srv := New(config.Config{}, st, nil, hub.New(), integration.NewRegistry(), vault, slog.New(slog.NewTextHandler(io.Discard, nil)))
	conn := &domain.Connection{ID: "conn_plane", Provider: "plane"}
	ad := &integration.Integration{Manifest: integration.Manifest{ID: "plane"}, Registrar: generatedSecretRegistrar{}}
	id, err := srv.registerConnWebhook(t.Context(), ad, conn, integration.Credential{Provider: "plane"}, "ws", "https://hook.test", "")
	if err != nil || id != "wh_1" {
		t.Fatalf("register = %q err=%v", id, err)
	}
	if _, ok, _ := vault.Get(t.Context(), "plane", "webhook:conn_plane"); ok {
		t.Fatal("generated secret stored at connection scope")
	}
	marker, ok, err := vault.Get(t.Context(), "plane", "webhook-hooks:conn_plane")
	if err != nil || !ok || marker.AccessToken == "" {
		t.Fatalf("hook marker = %+v ok=%v err=%v", marker, ok, err)
	}
	hook, ok, err := vault.Get(t.Context(), "plane", "webhook:conn_plane:ws")
	if err != nil || !ok || hook.AccessToken != "plane_wh_generated" {
		t.Fatalf("stored hook secret = %+v ok=%v err=%v", hook, ok, err)
	}
}

func TestVerifyWebhookGeneratedHookRequiresScope(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "scoped.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := t.Context()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	vault := testVault(t, st,
		integration.Credential{Provider: "github", Subject: "webhook:conn:acme/api", AccessToken: "hook-secret"},
		integration.Credential{Provider: "github", Subject: "webhook-hooks:conn", AccessToken: "1"},
	)
	reg := integration.NewRegistry()
	if err := reg.Register(github.New("")); err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{}, st, nil, hub.New(), reg, vault, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ad, _ := reg.Get("github")
	req := httptest.NewRequest(http.MethodPost, "/webhooks/github/conn", nil)
	if _, err := srv.verifyWebhook(ctx, "github", "conn", ad.Webhook, req, []byte(`{}`)); err == nil {
		t.Fatal("unscoped delivery accepted while generated hook credentials exist")
	}
}

func TestEventWithinHookScope(t *testing.T) {
	reg := integration.NewRegistry()
	if err := reg.Register(github.New("")); err != nil {
		t.Fatal(err)
	}
	ad, _ := reg.Get("github")
	ev := integration.Event{Push: &integration.PushEvent{Repo: "acme/api"}}
	if !eventWithinHookScope(ad, ev, "acme/api") || eventWithinHookScope(ad, ev, "acme/other") {
		t.Fatal("push scope check failed")
	}
	if eventWithinHookScope(ad, integration.Event{Kind: "opened"}, "acme/api") {
		t.Fatal("empty actionable target accepted")
	}
	if !eventWithinHookScope(ad, integration.Event{Kind: "skip"}, "acme/api") {
		t.Fatal("skipped event rejected")
	}
}
