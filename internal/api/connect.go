package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/tailnet"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

type connectRequest struct {
	Provider          string            `json:"provider"`
	Token             string            `json:"token"`
	BaseURL           string            `json:"baseUrl"`
	Instance          string            `json:"instance"`
	Name              string            `json:"name"`
	WorkspaceID       string            `json:"workspaceId"`
	WebhookSecret     string            `json:"webhookSecret"`
	ReuseConnectionID string            `json:"reuseConnectionId"`
	Fields            map[string]string `json:"fields,omitempty"`
}

// connectProvider validates a credential and stores a global connection. When
// the request names an instance and a workspace, it also binds that instance
// there in the same step. Who works the synced items is set by automations.
func (s *Server) connectProvider(w http.ResponseWriter, r *http.Request) {
	var req connectRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if req.Provider == "" {
		writeErr(w, http.StatusBadRequest, "E_FIELDS", "provider is required")
		return
	}
	ad, ok := s.integrations.Get(req.Provider)
	if !ok {
		writeErr(w, http.StatusBadRequest, "E_PROVIDER", "provider is not registered")
		return
	}
	workspaceID := targetWorkspace(r, req.WorkspaceID)
	fields := connectFields(ad.Manifest, &req)
	instance := fields["instance"]
	if ad.Manifest.Kind == integration.KindChat && instance == "" {
		// A chat connection is named by the channel it posts to.
		instance = fields["channel"]
	}
	bindsTask := ad.Manifest.Kind == integration.KindTask && instance != ""
	if bindsTask {
		if !s.requireWorkspace(w, r, workspaceID) {
			return
		}
	}

	// Reusing a connection only adds a binding: the credential already exists.
	if reuse := strings.TrimSpace(req.ReuseConnectionID); reuse != "" && fields["token"] == "" {
		source, err := s.store.GetConnection(r.Context(), reuse)
		if err != nil || source == nil || source.Provider != req.Provider {
			writeErr(w, http.StatusBadRequest, "E_REUSE", "source connection is not available")
			return
		}
		if instance == "" {
			writeErr(w, http.StatusBadRequest, "E_FIELDS", "instance is required")
			return
		}
		if s.rejectBoundElsewhere(w, r, req.Provider, instance, workspaceID) {
			return
		}
		bindings, _ := s.store.ListBindings(r.Context(), workspaceID, source.ID)
		for _, item := range bindings {
			if item.ExternalID == instance {
				writeErr(w, http.StatusConflict, "E_EXISTS", "binding already exists")
				return
			}
		}
		binding := s.newBinding(source, workspaceID, instance, req.Name, "read_write")
		if err := s.store.UpsertBinding(r.Context(), binding); err != nil {
			writeBindingUpsertError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"provider": req.Provider, "connection": source, "binding": binding, "probe": "ok"})
		return
	}

	for _, field := range ad.Manifest.ConfigFields {
		// Connecting only checks credentials; the resource is bound now or
		// later. A site address (Jira's instance) is part of the credentials.
		if field.Key == "instance" && field.Type != "url" {
			continue
		}
		if field.Required && fields[field.Key] == "" {
			writeErr(w, http.StatusBadRequest, "E_FIELDS", "missing required field: "+field.Key)
			return
		}
	}
	token := fields["token"]
	if token == "" && ad.Manifest.Auth != integration.AuthNone {
		writeErr(w, http.StatusBadRequest, "E_FIELDS", "token is required")
		return
	}
	baseURL := fields["baseUrl"]
	if ad.Manifest.InstanceBaseURL && baseURL == "" {
		baseURL = instance
	}
	cred := integration.Credential{
		Provider: req.Provider, AccessToken: token, BaseURL: baseURL,
		Account: fields["email"], Fields: fields,
	}
	existing, _ := s.store.ListConnections(r.Context(), req.Provider)
	for _, item := range existing {
		if item.Instance == instance && strings.TrimRight(item.BaseURL, "/") == strings.TrimRight(baseURL, "/") {
			writeErr(w, http.StatusConflict, "E_EXISTS", "connection already exists")
			return
		}
	}
	if ad.Probe != nil {
		if err := ad.Probe.Probe(r.Context(), cred); err != nil {
			writeErr(w, http.StatusBadGateway, "E_PROBE", err.Error())
			return
		}
	}
	if bindsTask && s.rejectBoundElsewhere(w, r, req.Provider, instance, workspaceID) {
		return
	}
	if ad.Manifest.Kind == integration.KindTask {
		s.rememberMyAccount(r.Context(), ad, workspaceID, s.actingUser(r), cred)
	}
	name := req.Name
	if name == "" {
		name = req.Provider + " connection"
	}
	direction := fields["syncDirection"]
	if direction != "read" {
		direction = "read_write"
	}
	conn := &domain.Connection{
		ID:       "conn_" + ulid.Make().String(),
		Provider: req.Provider, Name: name, Status: domain.ConnectionConnected,
		AuthMethod: string(ad.Manifest.Auth), SyncDirection: direction, Instance: instance, BaseURL: baseURL,
		AccountLogin: fields["email"], ExecutionMode: "cloud", Enabled: true,
	}
	cred.Subject = conn.ID
	if s.vault != nil {
		if err := s.vault.Put(r.Context(), cred); err != nil {
			writeErr(w, http.StatusInternalServerError, "E_VAULT", err.Error())
			return
		}
		if secret := fields["webhookSecret"]; secret != "" {
			if err := s.vault.Put(r.Context(), integration.Credential{
				Provider: req.Provider, Subject: "webhook:" + conn.ID, AccessToken: secret,
			}); err != nil {
				writeErr(w, http.StatusInternalServerError, "E_VAULT", err.Error())
				return
			}
		}
		if ad.Manifest.Kind == integration.KindChat {
			defaultCred := cred
			defaultCred.Subject = "default"
			if err := s.vault.Put(r.Context(), defaultCred); err != nil {
				writeErr(w, http.StatusInternalServerError, "E_VAULT", err.Error())
				return
			}
		}
	}
	if err := s.store.UpsertConnection(r.Context(), conn); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	account := &domain.ConnectionAccount{
		ID:           "acct_" + ulid.Make().String(),
		ConnectionID: conn.ID, Provider: req.Provider, Kind: accountKind(ad.Manifest.Auth),
		Login: fields["email"], Email: fields["email"], ExternalID: instance,
		CredentialSubject: conn.ID, IsDefault: true,
	}
	if account.Login == "" {
		account.Login = instance
	}
	if err := s.store.UpsertConnectionAccount(r.Context(), account); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	response := map[string]any{"provider": req.Provider, "connection": conn, "probe": "ok"}
	if bindsTask {
		binding := s.newBinding(conn, workspaceID, instance, req.Name, direction)
		binding.AccountID = account.ID
		if err := s.store.UpsertBinding(r.Context(), binding); err != nil {
			writeBindingUpsertError(w, err)
			return
		}
		response["binding"] = binding
		if ad.Registrar != nil {
			if id, err := s.registerConnWebhook(r.Context(), ad, conn, cred, instance, s.registrationHookURL(conn, instance), fields["webhookSecret"]); err != nil {
				s.log.Warn("auto-register webhook", "provider", req.Provider, "err", err)
			} else {
				response["webhookId"] = id
			}
		}
	}
	writeJSON(w, http.StatusCreated, response)
}

// newBinding builds a binding of instance in workspaceID through conn.
func (s *Server) newBinding(conn *domain.Connection, workspaceID, instance, name, direction string) *domain.ResourceBinding {
	return &domain.ResourceBinding{
		ID: "bind_" + ulid.Make().String(), WorkspaceID: workspaceID,
		ConnectionID: conn.ID, Provider: conn.Provider, ExternalID: instance,
		Name: bindingDisplayName(name, instance), Kind: s.bindingKind(conn.Provider),
		Direction: normalizeBindingDirection(direction), Enabled: true,
	}
}

// connectFields maps both legacy top-level fields and manifest-driven fields
// into one normalized map.
func bindingDisplayName(name, instance string) string {
	if value := strings.TrimSpace(name); value != "" {
		return value
	}
	return instance
}

func connectFields(manifest integration.Manifest, req *connectRequest) map[string]string {
	fields := map[string]string{}
	for key, value := range req.Fields {
		fields[key] = strings.TrimSpace(value)
	}
	legacy := map[string]string{
		"token": req.Token, "instance": req.Instance, "baseUrl": req.BaseURL,
		"webhookSecret": req.WebhookSecret,
	}
	for key, value := range legacy {
		if fields[key] == "" {
			fields[key] = strings.TrimSpace(value)
		}
	}
	for _, field := range manifest.ConfigFields {
		if field.Key == "token" && fields[field.Key] == "" {
			fields[field.Key] = strings.TrimSpace(req.Token)
		}
	}
	if fields["channel"] != "" {
		fields["channel"] = channelID(fields["channel"])
	}
	return fields
}

// channelID accepts a channel's ID or a link to it, as Slack's "Copy link"
// gives (https://acme.slack.com/archives/C0123ABCD).
func channelID(value string) string {
	value = strings.TrimSpace(value)
	if i := strings.Index(value, "/archives/"); i >= 0 {
		value = value[i+len("/archives/"):]
		if j := strings.IndexAny(value, "/?#"); j >= 0 {
			value = value[:j]
		}
	}
	return value
}

type reconnectRequest struct {
	Token   string `json:"token"`
	BaseURL string `json:"baseUrl"`
}

// reconnectConnection replaces a connection token and revalidates it.
func (s *Server) reconnectConnection(w http.ResponseWriter, r *http.Request) {
	conn, err := s.store.GetConnection(r.Context(), chi.URLParam(r, "id"))
	if err != nil || conn == nil {
		writeErr(w, http.StatusNotFound, "E_CONNECTION", "connection not found")
		return
	}
	var req reconnectRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if req.Token == "" {
		writeErr(w, http.StatusBadRequest, "E_FIELDS", "token is required")
		return
	}
	base := conn.BaseURL
	if req.BaseURL != "" {
		base = strings.TrimSpace(req.BaseURL)
	}
	cred := integration.Credential{Provider: conn.Provider, Subject: conn.ID, AccessToken: req.Token, BaseURL: base}
	if ad, ok := s.integrations.Get(conn.Provider); ok && ad.Probe != nil {
		if err := ad.Probe.Probe(r.Context(), cred); err != nil {
			writeErr(w, http.StatusBadGateway, "E_PROBE", err.Error())
			return
		}
	}
	if s.vault != nil {
		if err := s.vault.Put(r.Context(), cred); err != nil {
			writeErr(w, http.StatusInternalServerError, "E_VAULT", err.Error())
			return
		}
	}
	conn.BaseURL = base
	conn.Status = domain.ConnectionConnected
	if err := s.store.UpsertConnection(r.Context(), conn); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connection": conn})
}

// listConnections returns workspace-scoped provider connections.
func (s *Server) listConnections(w http.ResponseWriter, r *http.Request) {
	// Connections are global; workspace only selects which bindings are
	// reported as this workspace's own.
	workspaceID := targetWorkspace(r, r.URL.Query().Get("workspace"))
	all, err := s.store.ListAllConnections(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	providerFilter := r.URL.Query().Get("provider")
	items := make([]*domain.Connection, 0, len(all))
	for _, c := range all {
		if providerFilter != "" && c.Provider != providerFilter {
			continue
		}
		bindings, _ := s.store.ListConnectionBindings(r.Context(), c.ID)
		for _, b := range bindings {
			if s.allowWorkspace(r.Context(), b.WorkspaceID) {
				c.AllBindings = append(c.AllBindings, b)
				if b.WorkspaceID == workspaceID {
					c.Bindings = append(c.Bindings, b)
				}
			}
		}
		s.backfillBindingNames(r.Context(), c, c.AllBindings)
		c.Listener = s.listeners.get(c.ID)
		items = append(items, c)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// deleteConnectionByID removes one connection with its credential, bindings
// and the automations made for them.
func (s *Server) deleteConnectionByID(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	conn, err := s.store.GetConnection(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if conn == nil {
		writeErr(w, http.StatusNotFound, "E_CONNECTION", "connection not found")
		return
	}
	bindings, _ := s.store.ListConnectionBindings(r.Context(), conn.ID)
	if ad, ok := s.integrations.Get(conn.Provider); ok {
		if unreg, ok := integration.As[integration.WebhookUnregistrar](ad.Work); ok {
			cred := s.providerCredential(r.Context(), conn.Provider, conn.ID)
			scopes := []string{conn.Instance}
			for _, b := range bindings {
				scopes = append(scopes, b.ExternalID)
			}
			for _, scope := range scopes {
				if scope == "" {
					continue
				}
				if err := unreg.UnregisterWebhook(r.Context(), cred, scope, s.registrationHookURL(conn, scope)); err != nil {
					s.log.Warn("unregister webhook", "connection", conn.ID, "scope", scope, "err", err)
				}
				// Hooks registered before per-hook URLs still use the base URL.
				if legacy := s.connectionHookURL(conn); legacy != s.registrationHookURL(conn, scope) {
					if err := unreg.UnregisterWebhook(r.Context(), cred, scope, legacy); err != nil {
						s.log.Warn("unregister legacy webhook", "connection", conn.ID, "scope", scope, "err", err)
					}
				}
				if s.vault != nil {
					_, _ = s.vault.Delete(r.Context(), conn.Provider, "webhook:"+conn.ID+":"+scope)
				}
			}
		}
	}
	if s.vault != nil {
		_, _ = s.vault.Delete(r.Context(), conn.Provider, conn.ID)
		_, _ = s.vault.Delete(r.Context(), conn.Provider, "webhook:"+conn.ID)
		_, _ = s.vault.Delete(r.Context(), conn.Provider, "webhook-hooks:"+conn.ID)
	}
	// The store removes bindings and automations with the connection; the
	// tasks synced through those bindings go too.
	if _, err := s.store.DeleteConnection(r.Context(), conn.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	for _, b := range bindings {
		s.pruneUnboundScope(r.Context(), b.WorkspaceID, b.Provider, b.ExternalID)
	}
	w.WriteHeader(http.StatusNoContent)
}

// deleteConnection removes the credential and the matching workspace bindings.
func (s *Server) deleteConnection(w http.ResponseWriter, r *http.Request) {
	provider := chi.URLParam(r, "provider")
	workspaceID := r.URL.Query().Get("workspace")
	if workspaceID == "" {
		workspaceID = "ws_default"
	}
	if !s.requireWorkspace(w, r, workspaceID) {
		return
	}
	if s.vault != nil {
		_, _ = s.vault.Delete(r.Context(), provider, "default")
		_, _ = s.vault.Delete(r.Context(), provider, "webhook")
	}
	automations, err := s.store.ListAutomations(r.Context(), workspaceID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	for _, automation := range automations {
		if automation.Provider == provider {
			_, _ = s.store.DeleteAutomation(r.Context(), automation.ID)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// verifyWebhook returns the hook scope when a platform-generated per-hook
// credential authenticated the delivery, so ingress can enforce that scope.
func (s *Server) verifyWebhook(ctx context.Context, provider, connectionID string, wh integration.Webhook, r *http.Request, body []byte) (string, error) {
	if s.vault != nil {
		type subjectRef struct{ subject, scope string }
		refs := []subjectRef{{subject: "webhook"}}
		if connectionID != "" {
			refs = append([]subjectRef{{subject: "webhook:" + connectionID}}, refs...)
			if hook := r.URL.Query().Get("hook"); hook != "" {
				refs = append([]subjectRef{{subject: "webhook:" + connectionID + ":" + hook, scope: hook}}, refs...)
			}
		}
		for _, ref := range refs {
			cred, ok, err := s.vault.Get(ctx, provider, ref.subject)
			if err != nil {
				return "", errors.New("webhook secret lookup failed")
			}
			if ok && cred.AccessToken != "" {
				if verifier, ok := integration.As[integration.SecretVerifier](wh); ok {
					if err := verifier.VerifyWithSecret(r, body, cred.AccessToken); err != nil {
						return "", err
					}
					return ref.scope, nil
				}
			}
		}
		if connectionID != "" {
			marker, ok, err := s.vault.Get(ctx, provider, "webhook-hooks:"+connectionID)
			if err != nil {
				return "", errors.New("webhook secret lookup failed")
			}
			if ok && marker.AccessToken != "" {
				// Generated per-hook credentials are scoped; only a deliberate
				// connection-wide secret (already tried above) or an adapter
				// environment secret may authenticate an unscoped delivery.
				if holder, ok := integration.As[integration.SecretConfigured](wh); !ok || !holder.HasWebhookSecret() {
					return "", errors.New("webhook hook scope is missing or does not match")
				}
			}
		}
	}
	// Anyone on the internet can reach a delivery through Funnel, so it must
	// be signed.
	if s.cfg.WebhookRequireSecret || tailnet.ViaFunnel(r.Context()) {
		if holder, ok := integration.As[integration.SecretConfigured](wh); !ok || !holder.HasWebhookSecret() {
			return "", errors.New("webhook secret is not configured")
		}
	}
	if err := wh.Verify(r, body); err != nil {
		return "", err
	}
	return "", nil
}

type patchConnectionRequest struct {
	Name     *string `json:"name"`
	BaseURL  *string `json:"baseUrl"`
	Instance *string `json:"instance"`
	Enabled  *bool   `json:"enabled"`
	// Fields updates credential fields the provider marks editable, such as
	// Slack's app-level token; an empty value keeps the stored one.
	Fields map[string]string `json:"fields"`
	// WebhookSecret replaces the secret webhooks are verified with, for a
	// webhook added on the platform by hand; empty keeps the stored one.
	WebhookSecret string `json:"webhookSecret"`
	// Settings sets the connection settings the platform declares; an
	// empty value clears one.
	Settings map[string]string `json:"settings"`
}

// patchConnection updates a connection's own settings. What agents do with
// its events is configured on the automations of each binding.
func (s *Server) patchConnection(w http.ResponseWriter, r *http.Request) {
	conn, err := s.store.GetConnection(r.Context(), chi.URLParam(r, "id"))
	if err != nil || conn == nil {
		writeErr(w, http.StatusNotFound, "E_CONNECTION", "connection not found")
		return
	}
	var req patchConnectionRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if req.Name != nil {
		conn.Name = *req.Name
	}
	if req.BaseURL != nil {
		conn.BaseURL = strings.TrimSpace(*req.BaseURL)
	}
	if req.Instance != nil {
		conn.Instance = strings.TrimSpace(*req.Instance)
		if ad, ok := s.integrations.Get(conn.Provider); ok && ad.Manifest.Kind == integration.KindChat {
			conn.Instance = channelID(conn.Instance)
		}
	}
	if req.Enabled != nil {
		conn.Enabled = *req.Enabled
	}
	if len(req.Fields) > 0 {
		if err := s.patchConnectionFields(r.Context(), conn, req.Fields); err != nil {
			writeErr(w, http.StatusBadRequest, "E_FIELDS", err.Error())
			return
		}
	}
	if len(req.Settings) > 0 {
		if err := s.patchConnectionSettings(conn, req.Settings); err != nil {
			writeErr(w, http.StatusBadRequest, "E_SETTINGS", err.Error())
			return
		}
	}
	if secret := strings.TrimSpace(req.WebhookSecret); secret != "" {
		if s.vault == nil {
			writeErr(w, http.StatusInternalServerError, "E_VAULT", "no credential store")
			return
		}
		if err := s.vault.Put(r.Context(), integration.Credential{
			Provider: conn.Provider, Subject: "webhook:" + conn.ID, AccessToken: secret,
		}); err != nil {
			writeErr(w, http.StatusInternalServerError, "E_VAULT", err.Error())
			return
		}
	}
	if err := s.store.UpsertConnection(r.Context(), conn); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connection": conn})
}

// patchConnectionSettings applies settings the platform declares.
func (s *Server) patchConnectionSettings(conn *domain.Connection, settings map[string]string) error {
	ad, ok := s.integrations.Get(conn.Provider)
	if !ok {
		return fmt.Errorf("provider %s is not installed", conn.Provider)
	}
	declared := map[string]integration.ConfigField{}
	for _, f := range ad.Manifest.Settings {
		declared[f.Key] = f
	}
	next := map[string]string{}
	for k, v := range conn.Settings {
		next[k] = v
	}
	for k, v := range settings {
		field, ok := declared[k]
		if !ok {
			return fmt.Errorf("%s has no setting %q", ad.Manifest.Name, k)
		}
		v = strings.TrimSpace(v)
		switch {
		case v == "":
			delete(next, k)
			continue
		case field.Type == "toggle" && v != "true" && v != "false":
			return fmt.Errorf("%s is true or false", k)
		case field.Type == "url" && !isLink(v):
			return fmt.Errorf("%s is a link", k)
		}
		next[k] = v
	}
	conn.Settings = next
	return nil
}

func (s *Server) patchConnectionFields(ctx context.Context, conn *domain.Connection, fields map[string]string) error {
	ad, ok := s.integrations.Get(conn.Provider)
	if !ok || s.vault == nil {
		return fmt.Errorf("provider %s cannot store fields", conn.Provider)
	}
	declared := map[string]bool{}
	for _, opt := range ad.Manifest.AuthOptions {
		for _, f := range opt.Fields {
			declared[f.Key] = declared[f.Key] || f.Edit
		}
	}
	cred, ok, err := s.vault.Ensure(ctx, conn.Provider, conn.ID)
	if err != nil || !ok {
		return fmt.Errorf("connection has no stored credential")
	}
	def, hasDefault, _ := s.vault.Ensure(ctx, conn.Provider, "default")
	// The default copy is what chat cards are posted with; keep it in step
	// when it is this connection's.
	sameDefault := hasDefault && def.AccessToken == cred.AccessToken
	merged := make(map[string]string, len(cred.Fields)+len(fields))
	for k, v := range cred.Fields {
		merged[k] = v
	}
	for k, v := range fields {
		if !declared[k] {
			return fmt.Errorf("field %q cannot be changed after connecting", k)
		}
		if v = strings.TrimSpace(v); v != "" {
			merged[k] = v
		}
	}
	cred.Fields = merged
	if err := s.vault.Put(ctx, cred); err != nil {
		return err
	}
	if sameDefault {
		cred.Subject = "default"
		return s.vault.Put(ctx, cred)
	}
	return nil
}

// connectionStates lists the states a connection can transition to.
func (s *Server) connectionStates(w http.ResponseWriter, r *http.Request) {
	conn, err := s.store.GetConnection(r.Context(), chi.URLParam(r, "id"))
	if err != nil || conn == nil {
		writeErr(w, http.StatusNotFound, "E_CONNECTION", "connection not found")
		return
	}
	ad, ok := s.integrations.Get(conn.Provider)
	if !ok || ad.States == nil {
		writeErr(w, http.StatusBadRequest, "E_PROVIDER", "provider does not expose states")
		return
	}
	cred := s.providerCredential(r.Context(), conn.Provider, conn.ID)
	states, err := ad.States.ListStates(r.Context(), cred, conn.Instance)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "E_STATES", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": states})
}

func (s *Server) connectionUsers(w http.ResponseWriter, r *http.Request) {
	conn, err := s.store.GetConnection(r.Context(), chi.URLParam(r, "id"))
	if err != nil || conn == nil {
		writeErr(w, http.StatusNotFound, "E_CONNECTION", "connection not found")
		return
	}
	ad, ok := s.integrations.Get(conn.Provider)
	if !ok {
		writeErr(w, http.StatusBadRequest, "E_PROVIDER", "provider not registered")
		return
	}
	searcher, ok := integration.As[integration.UserSearcher](ad.Reader)
	if !ok {
		writeErr(w, http.StatusBadRequest, "E_UNSUPPORTED", "provider does not expose users")
		return
	}
	cred := s.providerCredential(r.Context(), conn.Provider, conn.ID)
	if cred.BaseURL == "" {
		cred.BaseURL = conn.BaseURL
	}
	if cred.BaseURL == "" {
		cred.BaseURL = conn.Instance
	}
	items, err := searcher.SearchUsers(r.Context(), cred, r.URL.Query().Get("q"), 20)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "E_USERS", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
