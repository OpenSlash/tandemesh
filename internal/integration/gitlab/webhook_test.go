package gitlab

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestWebhookIssue(t *testing.T) {
	body := []byte(`{"object_kind":"issue","user":{"name":"Alice"},"project":{"path_with_namespace":"acme/api"},"object_attributes":{"iid":7,"title":"Fix","description":"body","state":"opened","url":"https://gitlab.test/acme/api/-/issues/7","updated_at":"2026-01-01T00:00:00Z","action":"open"},"labels":[{"id":206,"title":"bug","color":"#ffffff"}]}`)
	a := &Adapter{Secret: "s3cret"}
	req, _ := http.NewRequest(http.MethodPost, "/webhook", nil)
	req.Header.Set("X-Gitlab-Token", "s3cret")
	if err := a.Verify(req, body); err != nil {
		t.Fatal(err)
	}
	ev, err := a.Parse(body)
	if err != nil {
		t.Fatal(err)
	}
	work, snap, _, skip, err := a.Normalize(ev)
	if err != nil || skip != "" {
		t.Fatalf("skip = %s, err = %v", skip, err)
	}
	if work.Instance != "acme/api" || work.ID != "7" || snap.Title != "Fix" || !slices.Equal(snap.Labels, []string{"bug"}) {
		t.Fatalf("work = %+v, snap = %+v", work, snap)
	}
}

func TestWebhookNote(t *testing.T) {
	body := []byte(`{"object_kind":"note","user":{"name":"Bob"},"project":{"path_with_namespace":"acme/api"},"object_attributes":{"note":"hi","noteable_type":"Issue","noteable_iid":7,"url":"https://gitlab.test/note/1"},"issue":{"iid":7,"title":"Fix","state":"opened","url":"https://gitlab.test/acme/api/-/issues/7","labels":[{"id":25,"title":"bug"}]}}`)
	ev, err := (&Adapter{}).Parse(body)
	if err != nil || ev.Kind != "comment" || ev.Text != "hi" || !slices.Equal(ev.Labels, []string{"bug"}) {
		t.Fatalf("event = %+v, err = %v", ev, err)
	}
}

func TestRegisterWebhook(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v4/projects/acme/api/hooks" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		var body struct {
			URL   string `json:"url"`
			Token string `json:"token"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.URL != "https://tandemesh.test/hook" || body.Token != "s3cret" {
			t.Errorf("body = %+v", body)
		}
		_, _ = w.Write([]byte(`{"id":42}`))
	}))
	defer srv.Close()
	a := &Adapter{HTTPClient: srv.Client(), BaseURL: srv.URL}
	id, err := a.RegisterWebhook(t.Context(), integration.Credential{AccessToken: "tok"}, "acme/api", "https://tandemesh.test/hook", "s3cret")
	if err != nil || id != "42" {
		t.Fatalf("id = %s, err = %v", id, err)
	}
}

func TestUnregisterWebhook(t *testing.T) {
	deleted := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v4/projects/acme/api/hooks":
			_, _ = w.Write([]byte(`[{"id":42,"url":"https://tandemesh.test/hook"}]`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v4/projects/acme/api/hooks/42":
			deleted = true
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()
	a := &Adapter{HTTPClient: srv.Client(), BaseURL: srv.URL}
	if err := a.UnregisterWebhook(t.Context(), integration.Credential{AccessToken: "tok"}, "acme/api", "https://tandemesh.test/hook"); err != nil {
		t.Fatal(err)
	}
	if !deleted {
		t.Fatal("hook was not deleted")
	}
}

func TestParseMergeRequest(t *testing.T) {
	body := []byte(`{"object_kind":"merge_request","user":{"name":"Alice"},"project":{"path_with_namespace":"acme/api"},"labels":[{"title":"deploy"}],"object_attributes":{"iid":9,"title":"ENG-7 fix","state":"merged","action":"merge","url":"https://gitlab.test/mr/9","source_branch":"ENG-7","target_branch":"main","source_project_id":1,"target_project_id":1,"updated_at":"2026-01-02 03:04:05 UTC","last_commit":{"id":"abc"}}}`)
	ev, err := (&Adapter{}).Parse(body)
	if err != nil || ev.PullRequest == nil || !ev.PullRequest.Changed || ev.PullRequest.Repo != "acme/api" {
		t.Fatalf("event = %+v, err = %v", ev, err)
	}
	pr := ev.PullRequest.PullRequest
	if pr.Status() != "merged" || pr.HeadSHA != "abc" || pr.MergeSHA != "abc" || pr.HeadRepo != "acme/api" || pr.Base != "main" ||
		len(pr.Labels) != 1 || pr.MergedAt.Year() != 2026 || !pr.ClosedAt.Equal(pr.MergedAt) {
		t.Fatalf("merge request = %+v", pr)
	}
}
