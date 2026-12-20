package notion

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestMarkdownBlocks(t *testing.T) {
	md := "# Plan\n\nShip **on Friday**, see [spec](https://x.test/s) and `make`.\nSecond line.\n\n- one\n1. first\n- [x] done\n> note\n---\n```go\nfunc main() {}\n```\n#### deep"
	var kinds []string
	blocks := markdownBlocks(md)
	for _, b := range blocks {
		kinds = append(kinds, b["type"].(string))
	}
	if got := strings.Join(kinds, ","); got != "heading_1,paragraph,bulleted_list_item,numbered_list_item,to_do,quote,divider,code,heading_3" {
		t.Fatalf("kinds = %s", got)
	}
	para := blocks[1]["paragraph"].(map[string]any)["rich_text"].([]map[string]any)
	if len(para) != 7 || para[1]["annotations"].(map[string]bool)["bold"] != true ||
		para[3]["text"].(map[string]any)["link"].(map[string]any)["url"] != "https://x.test/s" {
		t.Fatalf("rich text = %v", para)
	}
	if blocks[7]["code"].(map[string]any)["language"] != "go" || blocks[4]["to_do"].(map[string]any)["checked"] != true {
		t.Fatalf("code/to_do = %v %v", blocks[7], blocks[4])
	}
	long := strings.Repeat("字", 4500)
	if n := len(richTextOf(long)); n != 3 {
		t.Fatalf("a long line became %d text objects", n)
	}
}

// A long page is made with its first hundred blocks and the rest appended.
func TestCreateLongPage(t *testing.T) {
	var sizes []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Parent   map[string]string `json:"parent"`
			Children []any             `json:"children"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		sizes = append(sizes, len(body.Children))
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/pages":
			if body.Parent["page_id"] != "0123456789abcdef0123456789abcdef" {
				t.Errorf("parent = %v", body.Parent)
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "newpage", "url": "https://www.notion.so/Plan-newpage"})
		case r.Method == http.MethodPatch && r.URL.Path == "/v1/blocks/newpage/children":
			_, _ = w.Write([]byte(`{}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"code":"object_not_found","message":"Could not find page"}`))
		}
	}))
	defer srv.Close()
	a := &Adapter{HTTPClient: srv.Client()}
	cred := integration.Credential{BaseURL: srv.URL, AccessToken: "k"}
	md := strings.Repeat("- item\n", 150)
	doc, err := a.CreateDoc(t.Context(), cred, integration.DocDraft{Parent: "https://www.notion.so/acme/Home-0123456789abcdef0123456789abcdef", Title: "Plan", Markdown: md})
	if err != nil || doc.URL != "https://www.notion.so/Plan-newpage" || len(sizes) != 2 || sizes[0] != 100 || sizes[1] != 50 {
		t.Fatalf("doc = %+v, %v, batches %v", doc, err, sizes)
	}
	_, err = a.AppendDoc(t.Context(), cred, "https://www.notion.so/acme/Other-fedcba9876543210fedcba9876543210", "more")
	if err == nil || !strings.Contains(err.Error(), "share it with the integration") {
		t.Fatalf("an unshared page = %v", err)
	}
}
