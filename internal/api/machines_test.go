package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/agent"
	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestMachineRuntimes(t *testing.T) {
	ts := newTestServer(t)
	machine := postJSON[domain.Machine](t, ts.URL+"/api/v1/machines/register", map[string]any{
		"token": "", "name": "build-01", "agents": []string{"claude"},
		"runtimes": map[string]string{"claude": "1.2.3"}, "concurrency": 2,
	})
	if machine.Runtimes["claude"] != "1.2.3" {
		t.Fatalf("machine = %+v", machine)
	}

	list := getJSON[struct {
		Items []domain.Machine `json:"items"`
	}](t, ts.URL+"/api/v1/machines")
	if len(list.Items) != 1 || list.Items[0].Runtimes["claude"] != "1.2.3" {
		t.Fatalf("machines = %+v", list.Items)
	}

	detail := getJSON[domain.Machine](t, ts.URL+"/api/v1/machines/"+machine.ID)
	if detail.ID != machine.ID || detail.Runtimes["claude"] != "1.2.3" {
		t.Fatalf("machine detail = %+v", detail)
	}

	raw, _ := json.Marshal(map[string]any{"runtimes": map[string]string{"claude": "1.3.0", "codex": "0.9"}})
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/machines/"+machine.ID+"/heartbeat", bytesReader(raw))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("heartbeat status = %d", resp.StatusCode)
	}

	updated := getJSON[struct {
		Items []domain.Machine `json:"items"`
	}](t, ts.URL+"/api/v1/machines")
	if updated.Items[0].Runtimes["codex"] != "0.9" || updated.Items[0].Runtimes["claude"] != "1.3.0" {
		t.Fatalf("updated = %+v", updated.Items[0].Runtimes)
	}
}

func TestMachineJoinToken(t *testing.T) {
	ts := newTestServer(t)
	created := postJSON[struct {
		Token     string `json:"token"`
		ExpiresAt string `json:"expiresAt"`
	}](t, ts.URL+"/api/v1/machines/join-token", map[string]any{})
	if created.Token == "" || created.ExpiresAt == "" {
		t.Fatalf("join token = %+v", created)
	}
	postJSON[domain.Machine](t, ts.URL+"/api/v1/machines/register", map[string]any{
		"token": created.Token, "name": "one-time-host", "concurrency": 1,
	})

	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/machines/register",
		bytesReader([]byte(`{"token":"`+created.Token+`","name":"replay-host"}`)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("replayed token = %d, want 401", resp.StatusCode)
	}

	info := getJSON[struct {
		BaseURL string `json:"baseUrl"`
	}](t, ts.URL+"/api/v1/system/info")
	if info.BaseURL == "" {
		t.Fatal("missing base url")
	}
}

func TestRuntimeCatalog(t *testing.T) {
	ts := newTestServer(t)
	catalog := getJSON[struct {
		Items []agent.Runtime `json:"items"`
	}](t, ts.URL+"/api/v1/runtimes")
	if len(catalog.Items) < 3 {
		t.Fatalf("catalog = %+v", catalog.Items)
	}
	for _, item := range catalog.Items {
		// Binary-only agents install from the ACP Registry instead of a command.
		if (item.Install == "" && item.RegistryID == "") || item.Docs == "" {
			t.Fatalf("incomplete runtime = %+v", item)
		}
	}
}

func TestMachineIdentityIsStable(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	body := map[string]any{"token": "test-join-token", "name": "stable-host", "agents": []string{"claude"}, "concurrency": 1}
	first := postJSON[domain.Machine](t, ts.URL+"/api/v1/machines/register", body)
	if err := st.SetMachineStatus(t.Context(), first.ID, "offline"); err != nil {
		t.Fatal(err)
	}
	second := postJSON[domain.Machine](t, ts.URL+"/api/v1/machines/register", body)
	if first.ID != second.ID {
		t.Fatalf("ids differ: %s vs %s", first.ID, second.ID)
	}
	list := getJSON[struct {
		Items []domain.Machine `json:"items"`
	}](t, ts.URL+"/api/v1/machines")
	if len(list.Items) != 1 {
		t.Fatalf("machines = %d", len(list.Items))
	}
}

func TestMachineTakeover(t *testing.T) {
	ts := newTestServer(t)
	a := postJSON[domain.Machine](t, ts.URL+"/api/v1/machines/register", map[string]any{"token": "", "name": "old-host", "agents": []string{"claude"}, "concurrency": 1})
	b := postJSON[domain.Machine](t, ts.URL+"/api/v1/machines/register", map[string]any{"token": "", "name": "new-host", "agents": []string{"claude"}, "concurrency": 1})
	agent := postJSON[domain.Agent](t, ts.URL+"/api/v1/agents", map[string]any{"workspaceId": "ws_default", "name": "bound", "backend": "claude", "machineId": a.ID})
	res := postJSON[struct {
		Agents int `json:"agents"`
		Runs   int `json:"runs"`
	}](t, ts.URL+"/api/v1/machines/"+a.ID+"/takeover", map[string]string{"targetId": b.ID})
	if res.Agents != 1 {
		t.Fatalf("takeover agents = %d", res.Agents)
	}
	updated := getJSON[domain.Agent](t, ts.URL+"/api/v1/agents/"+agent.ID)
	if updated.MachineID != b.ID {
		t.Fatalf("machineId = %s", updated.MachineID)
	}

	postJSON[map[string]string](t, ts.URL+"/api/v1/machines/"+b.ID+"/status", map[string]string{"status": "offline"})
	req, _ := http.NewRequest(http.MethodPost,
		ts.URL+"/api/v1/machines/"+a.ID+"/takeover",
		bytesReader([]byte(`{"targetId":"`+b.ID+`"}`)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("offline target takeover = %d, want 400", resp.StatusCode)
	}
}

func TestReRegisteringExitsStaleTerminals(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	type registered struct {
		domain.Machine
		MachineToken string `json:"machineToken"`
	}
	register := func(token string) registered {
		return postJSON[registered](t, ts.URL+"/api/v1/machines/register", map[string]any{"token": token, "name": "build-01", "agents": []string{"claude"}})
	}
	machine := register("test-join-token")
	ctx := t.Context()
	running := &domain.TerminalSession{WorkspaceID: "ws_default", MachineID: machine.ID, Status: "running"}
	pending := &domain.TerminalSession{WorkspaceID: "ws_default", MachineID: machine.ID, Status: "pending"}
	for _, term := range []*domain.TerminalSession{running, pending} {
		if err := st.CreateTerminalSession(ctx, term); err != nil {
			t.Fatal(err)
		}
	}
	register(machine.MachineToken)
	if got, _ := st.GetTerminalSession(ctx, running.ID); got.Status != "exited" {
		t.Fatalf("running terminal after restart = %s", got.Status)
	}
	if got, _ := st.GetTerminalSession(ctx, pending.ID); got.Status != "pending" {
		t.Fatalf("pending terminal after restart = %s", got.Status)
	}
}

func TestSecondAgentdOnTheSameHostGetsItsOwnMachine(t *testing.T) {
	ts, _ := newTestServerWithStore(t)
	type registered struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	register := func() registered {
		return postJSON[registered](t, ts.URL+"/api/v1/machines/register", map[string]any{"token": "test-join-token", "name": "Team-MacBook-Air"})
	}
	desktop, standalone, third := register(), register(), register()
	if standalone.ID == desktop.ID || standalone.Name != "Team-MacBook-Air-2" {
		t.Fatalf("desktop = %+v, standalone = %+v", desktop, standalone)
	}
	if third.Name != "Team-MacBook-Air-3" {
		t.Fatalf("third = %+v", third)
	}
}

func TestMachineRegistersAgainWithItsMachineToken(t *testing.T) {
	ts := newTestServer(t)
	join := postJSON[struct{ Token string }](t, ts.URL+"/api/v1/machines/join-token", map[string]any{})
	type registered struct {
		ID           string `json:"id"`
		MachineToken string `json:"machineToken"`
	}
	first := postJSON[registered](t, ts.URL+"/api/v1/machines/register", map[string]any{"token": join.Token, "name": "laptop"})
	// After a restart the join token is spent; the machine token still works,
	// even if the host was renamed meanwhile.
	again := postJSON[registered](t, ts.URL+"/api/v1/machines/register", map[string]any{"token": first.MachineToken, "name": "laptop-renamed"})
	if again.ID != first.ID || again.MachineToken != first.MachineToken {
		t.Fatalf("first = %+v, again = %+v", first, again)
	}
	resp, err := http.Post(ts.URL+"/api/v1/machines/register", "application/json", bytesReader([]byte(`{"token":"mtk_forged","name":"x"}`)))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("forged machine token = %d", resp.StatusCode)
	}
}

// An agentd whose terminal host kept shells across its restart keeps their
// terminals open; the others ended with it.
func TestReRegisteringKeepsTerminalsTheHostKept(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	type registered struct {
		domain.Machine
		MachineToken string `json:"machineToken"`
	}
	machine := postJSON[registered](t, ts.URL+"/api/v1/machines/register", map[string]any{"token": "test-join-token", "name": "build-01"})
	ctx := t.Context()
	kept := &domain.TerminalSession{WorkspaceID: "ws_default", MachineID: machine.ID, Status: "running"}
	lost := &domain.TerminalSession{WorkspaceID: "ws_default", MachineID: machine.ID, Status: "running"}
	for _, term := range []*domain.TerminalSession{kept, lost} {
		if err := st.CreateTerminalSession(ctx, term); err != nil {
			t.Fatal(err)
		}
	}
	postJSON[registered](t, ts.URL+"/api/v1/machines/register", map[string]any{
		"token": machine.MachineToken, "name": "build-01", "terminalHost": true, "keptTerminals": []string{kept.ID},
	})
	if got, _ := st.GetTerminalSession(ctx, kept.ID); got.Status != "running" {
		t.Fatalf("kept terminal = %s", got.Status)
	}
	if got, _ := st.GetTerminalSession(ctx, lost.ID); got.Status != "exited" {
		t.Fatalf("terminal the host did not keep = %s", got.Status)
	}
}
