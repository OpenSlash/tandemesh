package api

import (
	"io"
	"log/slog"
	"net/http"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/hub"
)

func TestWorkspaceWorkdirUpdate(t *testing.T) {
	ts, _ := newTestServerWithStore(t)
	url := ts.URL + "/api/v1/workspaces/ws_default"

	resp, body := doJSON(t, http.MethodPatch, url, map[string]any{"workdir": "  /Users/me/proj  "})
	if resp.StatusCode != http.StatusOK || body["workdir"] != "/Users/me/proj" || body["name"] != "Default" {
		t.Fatalf("set workdir = %d %v", resp.StatusCode, body)
	}
	resp, body = doJSON(t, http.MethodPatch, url, map[string]any{"workdir": "relative/dir"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("relative workdir = %d %v", resp.StatusCode, body)
	}
	resp, body = doJSON(t, http.MethodPatch, url, map[string]any{"name": "Renamed"})
	if resp.StatusCode != http.StatusOK || body["workdir"] != "/Users/me/proj" {
		t.Fatalf("rename kept workdir = %d %v", resp.StatusCode, body)
	}
	resp, body = doJSON(t, http.MethodPatch, url, map[string]any{"instructions": "  Reply in Chinese.  "})
	if resp.StatusCode != http.StatusOK || body["instructions"] != "Reply in Chinese." || body["workdir"] != "/Users/me/proj" {
		t.Fatalf("set instructions = %d %v", resp.StatusCode, body)
	}
	resp, body = doJSON(t, http.MethodPatch, url, map[string]any{"workdir": ""})
	if resp.StatusCode != http.StatusOK || body["workdir"] != nil {
		t.Fatalf("clear workdir = %d %v", resp.StatusCode, body)
	}
}

func TestLooksAbsolute(t *testing.T) {
	for path, want := range map[string]bool{
		"/srv/app": true, "~/work": true, `C:\work`: true, "D:/work": true, `\\host\share`: true,
		"work": false, "./work": false, "~work": false, "C:": false,
	} {
		if got := looksAbsolute(path); got != want {
			t.Errorf("looksAbsolute(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestResolveRunWorkdir(t *testing.T) {
	_, st := newTestServerWithStore(t)
	srv := New(config.Config{User: "alice"}, st, nil, hub.New(), testRegistry(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if _, err := st.SetWorkspaceWorkdir(t.Context(), "ws_default", "/Users/me/proj"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		run  domain.Run
		want string
	}{
		{"no repo uses workspace dir", domain.Run{WorkspaceID: "ws_default"}, "/Users/me/proj"},
		{"repo wins", domain.Run{WorkspaceID: "ws_default", Repo: "acme/api"}, ""},
		{"session worktree wins", domain.Run{WorkspaceID: "ws_default", WorktreePath: "/wt"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := tc.run
			srv.resolveRunWorkdir(t.Context(), &run)
			if run.Workdir != tc.want {
				t.Fatalf("workdir = %q, want %q", run.Workdir, tc.want)
			}
		})
	}
}
