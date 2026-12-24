package api

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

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

func TestWorkspaceIsolationReachesTheLease(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	url := ts.URL + "/api/v1/workspaces/ws_default"
	set := func(domains ...string) (int, map[string]any) {
		resp, body := doJSON(t, http.MethodPatch, url, map[string]any{"isolation": map[string]any{"enabled": true, "domains": domains}})
		return resp.StatusCode, body
	}
	if resp, body := doJSON(t, http.MethodPatch, url, map[string]any{"isolation": map[string]any{"domains": []string{}}}); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("without enabled = %d %v", resp.StatusCode, body)
	}
	if code, body := set("https://example.com/x"); code != http.StatusBadRequest {
		t.Fatalf("an address for a site = %d %v", code, body)
	}
	code, body := set(" Registry.npmjs.org ", "registry.npmjs.org", "")
	if code != http.StatusOK || fmt.Sprint(body["isolation"]) != "map[domains:[registry.npmjs.org]]" {
		t.Fatalf("turn on = %d %v", code, body)
	}

	ctx := t.Context()
	token := testMachineToken(t, st, "mch_1")
	if err := st.CreateRun(ctx, &domain.Run{ID: "run_1", WorkspaceID: "ws_default", AgentID: "codex"}); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := st.AssignRun(ctx, "run_1", "mch_1", time.Now().Add(time.Minute)); err != nil || !ok {
		t.Fatalf("assign: %v %v", ok, err)
	}
	path := ts.URL + "/api/v1/agentd/lease?machineId=mch_1&wait=1s"
	req, _ := http.NewRequest(http.MethodGet, path, nil)
	req.Header.Set(machineTokenHeader, token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("given to a machine that cannot isolate: %d", resp.StatusCode)
	}
	yes := true
	if err := st.SetMachineRuntimes(ctx, "mch_1", map[string]string{"codex": "1"}, []domain.RuntimeStatus{{ID: "codex", Status: domain.RuntimeReady, CanIsolate: &yes}}, []string{"codex"}); err != nil {
		t.Fatal(err)
	}
	lease := machineDo[struct {
		Isolation *domain.Isolation `json:"isolation"`
	}](t, http.MethodGet, path, token, nil)
	if lease.Isolation == nil || len(lease.Isolation.Domains) != 1 {
		t.Fatalf("lease = %+v", lease.Isolation)
	}

	resp, body = doJSON(t, http.MethodPatch, url, map[string]any{"isolation": map[string]any{"enabled": false}})
	if resp.StatusCode != http.StatusOK || body["isolation"] != nil {
		t.Fatalf("turn off = %d %v", resp.StatusCode, body)
	}
}
