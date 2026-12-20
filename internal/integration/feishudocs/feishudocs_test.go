package feishudocs

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestOwnsLink(t *testing.T) {
	a := &Adapter{}
	cred := integration.Credential{BaseURL: "https://docs.acme.internal"}
	for link, want := range map[string]bool{
		"https://acme.feishu.cn/docx/AbC123":         true,
		"https://acme.larksuite.com/wiki/WkN0de":     true,
		"https://acme.larkoffice.com/docs/Old1":      true,
		"https://docs.acme.internal/docx/Priv1":      true,
		"https://acme.feishu.cn/drive/folder/F1":     false,
		"https://feishu.cn.evil.test/docx/AbC123":    false,
		"https://acme.notion.site/Page-0123456789ab": false,
	} {
		if got := a.OwnsLink(cred, link); got != want {
			t.Errorf("OwnsLink(%s) = %v, want %v", link, got, want)
		}
	}
}

// A wiki link is read through its node to the document it holds.
func TestFetchWikiPage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reply := func(data any) { _ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": data}) }
		switch {
		case r.URL.Path == "/open-apis/auth/v3/tenant_access_token/internal":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "tenant_access_token": "t-1"})
		case r.Header.Get("Authorization") != "Bearer t-1":
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 99991663, "msg": "bad token"})
		case r.URL.Path == "/open-apis/wiki/v2/spaces/get_node" && r.URL.Query().Get("token") == "WkN0de":
			reply(map[string]any{"node": map[string]any{"obj_token": "Dx1", "obj_type": "docx", "title": "Wiki title"}})
		case r.URL.Path == "/open-apis/docx/v1/documents/Dx1":
			reply(map[string]any{"document": map[string]any{"title": "Release plan"}})
		case r.URL.Path == "/open-apis/docx/v1/documents/Dx1/raw_content":
			reply(map[string]any{"content": "Ship on Friday."})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 1770032, "msg": "forbidden"})
		}
	}))
	defer srv.Close()
	a := &Adapter{HTTPClient: srv.Client()}
	cred := integration.Credential{BaseURL: srv.URL, AccessToken: "secret", Fields: map[string]string{"appId": "cli_1"}}
	doc, err := a.Fetch(t.Context(), cred, "https://acme.feishu.cn/wiki/WkN0de?from=x")
	if err != nil || doc.Title != "Release plan" || doc.Text != "Ship on Friday." {
		t.Fatalf("doc = %+v, %v", doc, err)
	}
	_, err = a.Fetch(t.Context(), cred, "https://acme.feishu.cn/docx/Other")
	if err == nil || !strings.Contains(err.Error(), "share it with the app") {
		t.Fatalf("a document not shared with the app = %v", err)
	}
}
