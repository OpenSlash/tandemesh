// Package feishudocs reads Feishu and Lark documents for agents: new-style
// documents (docx) and wiki pages that hold one, by their links.
package feishudocs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// Adapter implements integration.Docs over the Feishu Open Platform with an
// app's tenant token: it reads what has been shared with the app.
type Adapter struct {
	BaseURL    string
	HTTPClient *http.Client
}

// New builds the Feishu Docs integration.
func New() *integration.Integration {
	a := &Adapter{HTTPClient: &http.Client{Timeout: 20 * time.Second}}
	return &integration.Integration{
		Manifest: integration.Manifest{
			ID:           "feishudocs",
			Name:         "Feishu Docs",
			Kind:         integration.KindDoc,
			Auth:         integration.AuthToken,
			Capabilities: []integration.Capability{integration.CapFetch},
			ConfigFields: []integration.ConfigField{
				{Key: "appId", LabelKey: "providers.appId", HelpKey: "providers.feishuDocsHelp", Type: "text", Required: true, Placeholder: "cli_..."},
				{Key: "token", LabelKey: "providers.appSecret", Type: "password", Required: true, Secret: true},
				{Key: "baseUrl", LabelKey: "providers.baseUrl", Type: "url", Placeholder: "https://open.feishu.cn", Advanced: true},
			}},
		Docs:  a,
		Probe: a,
	}
}

// errNoSearch says why search_docs skips Feishu: its search API answers
// only a signed-in person, not an app.
var errNoSearch = fmt.Errorf("feishu docs: search needs a person's sign-in; read documents by their links: %w", integration.ErrUnsupported)

// Search implements integration.Docs. Feishu searches only for a signed-in
// person, so an app reads documents by link instead.
func (a *Adapter) Search(context.Context, integration.Credential, string, int) ([]integration.DocHit, error) {
	return nil, errNoSearch
}

// Probe implements integration.Probe by getting a tenant token.
func (a *Adapter) Probe(ctx context.Context, cred integration.Credential) error {
	_, err := a.tenantToken(ctx, cred)
	return err
}

// OwnsLink implements integration.DocLinks: documents and wiki pages on
// feishu.cn, larksuite.com and larkoffice.com, or the connection's own host.
func (a *Adapter) OwnsLink(cred integration.Credential, link string) bool {
	u, err := url.Parse(link)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	ours := false
	for _, domain := range []string{"feishu.cn", "larksuite.com", "larkoffice.com"} {
		ours = ours || host == domain || strings.HasSuffix(host, "."+domain)
	}
	if b, err := url.Parse(cred.BaseURL); err == nil && b.Host != "" && !strings.HasPrefix(b.Host, "open.") {
		ours = ours || strings.EqualFold(u.Host, b.Host)
	}
	kind, _ := docRef(u.Path)
	return ours && kind != ""
}

// docRef reads the kind and token of a document link's path:
// /docx/<id>, /wiki/<token> or the older /docs/<token>.
func docRef(path string) (kind, token string) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 2 || parts[1] == "" {
		return "", ""
	}
	switch parts[0] {
	case "docx", "wiki", "docs", "sheets", "base":
		return parts[0], parts[1]
	}
	return "", ""
}

// Fetch implements integration.Docs for a document or wiki link.
func (a *Adapter) Fetch(ctx context.Context, cred integration.Credential, link string) (integration.Document, error) {
	u, err := url.Parse(link)
	if err != nil {
		return integration.Document{}, fmt.Errorf("feishu docs: %w", err)
	}
	kind, token := docRef(u.Path)
	if kind == "" {
		return integration.Document{}, errors.New("feishu docs: not a document link")
	}
	tenant, err := a.tenantToken(ctx, cred)
	if err != nil {
		return integration.Document{}, err
	}
	title := ""
	if kind == "wiki" {
		var node struct {
			Node struct {
				ObjToken string `json:"obj_token"`
				ObjType  string `json:"obj_type"`
				Title    string `json:"title"`
			} `json:"node"`
		}
		if err := a.get(ctx, cred, tenant, "/open-apis/wiki/v2/spaces/get_node?token="+url.QueryEscape(token), &node); err != nil {
			return integration.Document{}, err
		}
		kind, token, title = node.Node.ObjType, node.Node.ObjToken, node.Node.Title
	}
	if kind != "docx" {
		return integration.Document{}, fmt.Errorf("feishu docs: a %s cannot be read as text; only documents (docx) can", kind)
	}
	var meta struct {
		Document struct {
			Title string `json:"title"`
		} `json:"document"`
	}
	if err := a.get(ctx, cred, tenant, "/open-apis/docx/v1/documents/"+url.PathEscape(token), &meta); err != nil {
		return integration.Document{}, err
	}
	var raw struct {
		Content string `json:"content"`
	}
	if err := a.get(ctx, cred, tenant, "/open-apis/docx/v1/documents/"+url.PathEscape(token)+"/raw_content", &raw); err != nil {
		return integration.Document{}, err
	}
	if meta.Document.Title != "" {
		title = meta.Document.Title
	}
	return integration.Document{Title: title, URL: link, Text: raw.Content, UpdatedAt: time.Now().UTC().Format(time.RFC3339)}, nil
}

// get calls one Open Platform endpoint and decodes its data. A refusal says
// what to do: the document must be shared with the app.
func (a *Adapter) get(ctx context.Context, cred integration.Credential, tenant, path string, data any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.base(cred)+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tenant)
	resp, err := a.client().Do(req)
	if err != nil {
		return fmt.Errorf("feishu docs: %w", err)
	}
	defer resp.Body.Close()
	var out struct {
		Code int             `json:"code"`
		Msg  string          `json:"msg"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return fmt.Errorf("feishu docs: status %d: %w", resp.StatusCode, err)
	}
	if out.Code != 0 || resp.StatusCode >= 300 {
		if resp.StatusCode == http.StatusForbidden || out.Code == 1770032 || out.Code == 131006 || out.Code == 99991672 {
			return fmt.Errorf("feishu docs: the app may not read this document (code %d %s); share it with the app or grant docx:document:readonly and wiki:wiki:readonly", out.Code, out.Msg)
		}
		return fmt.Errorf("feishu docs: status %d code %d %s", resp.StatusCode, out.Code, out.Msg)
	}
	if len(out.Data) == 0 {
		return nil
	}
	return json.Unmarshal(out.Data, data)
}

func (a *Adapter) tenantToken(ctx context.Context, cred integration.Credential) (string, error) {
	appID := strings.TrimSpace(cred.Fields["appId"])
	secret := strings.TrimSpace(cred.AccessToken)
	if appID == "" || secret == "" {
		return "", integration.ErrNotConfigured
	}
	body, _ := json.Marshal(map[string]string{"app_id": appID, "app_secret": secret})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.base(cred)+"/open-apis/auth/v3/tenant_access_token/internal", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client().Do(req)
	if err != nil {
		return "", fmt.Errorf("feishu docs: %w", err)
	}
	defer resp.Body.Close()
	var out struct {
		Code              int    `json:"code"`
		Msg               string `json:"msg"`
		TenantAccessToken string `json:"tenant_access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("feishu docs: %w", err)
	}
	if out.Code != 0 || out.TenantAccessToken == "" {
		return "", fmt.Errorf("feishu docs: app sign-in failed: code %d %s", out.Code, out.Msg)
	}
	return out.TenantAccessToken, nil
}

// base is the Open Platform the connection talks to: Feishu's, Lark's
// (open.larksuite.com) or a private deployment's.
func (a *Adapter) base(cred integration.Credential) string {
	for _, b := range []string{cred.BaseURL, a.BaseURL} {
		if b = strings.TrimRight(strings.TrimSpace(b), "/"); b != "" {
			return b
		}
	}
	return "https://open.feishu.cn"
}

func (a *Adapter) client() *http.Client {
	if a.HTTPClient != nil {
		return a.HTTPClient
	}
	return http.DefaultClient
}
