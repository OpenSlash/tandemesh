package api

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestRegisterIssuesMachineToken(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	resp, body := doJSON(t, http.MethodPost, ts.URL+"/api/v1/machines/register", map[string]any{
		"name": "builder", "token": "test-join-token",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register: %d %v", resp.StatusCode, body)
	}
	id, _ := body["id"].(string)
	token, _ := body["machineToken"].(string)
	if id == "" || !strings.HasPrefix(token, "mtk_") {
		t.Fatalf("register body = %v", body)
	}
	if resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/agentd/machine-jobs/"+id, nil, token); resp.StatusCode != http.StatusOK {
		t.Fatalf("issued token rejected: %d %v", resp.StatusCode, body)
	}
	if resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/agentd/machine-jobs/"+id, nil, "test-join-token"); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("join token accepted as machine token: %d %v", resp.StatusCode, body)
	}
	if m, err := st.GetMachine(t.Context(), id); err != nil || m == nil {
		t.Fatalf("machine = %v, %v", m, err)
	}

	// A reinstall that lost its token comes back once the old agentd is
	// offline; registering again rotates the token.
	if err := st.SetMachineStatus(t.Context(), id, "offline"); err != nil {
		t.Fatal(err)
	}
	_, again := doJSON(t, http.MethodPost, ts.URL+"/api/v1/machines/register", map[string]any{
		"name": "builder", "token": "test-join-token",
	})
	if again["id"] != id || again["machineToken"] == token {
		t.Fatal("token not rotated")
	}
	if resp, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/agentd/machine-jobs/"+id, nil, token); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old token still accepted: %d", resp.StatusCode)
	}
}

func TestMachineCannotTouchAnotherMachinesRun(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	run := &domain.Run{
		ID: "run_owned", Work: domain.WorkRef{Provider: "manual", Instance: "t", Type: "task", ID: "1"},
		Status: domain.RunQueued, CreatedAt: time.Now().UTC(),
	}
	if err := st.CreateRun(t.Context(), run); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := st.AssignRun(t.Context(), run.ID, "mch_owner", time.Now().Add(time.Hour)); err != nil || !ok {
		t.Fatalf("assign ok=%v err=%v", ok, err)
	}
	owner := testMachineToken(t, st, "mch_owner")
	intruder := testMachineToken(t, st, "mch_intruder")
	url := ts.URL + "/api/v1/agentd/runs/" + run.ID + "/status"
	if resp, body := doJSON(t, http.MethodGet, url, nil, intruder); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("intruder: %d %v", resp.StatusCode, body)
	}
	if resp, body := doJSON(t, http.MethodGet, url, nil, owner); resp.StatusCode != http.StatusOK {
		t.Fatalf("owner: %d %v", resp.StatusCode, body)
	}
	if resp, body := doJSON(t, http.MethodGet, ts.URL+"/api/v1/agentd/lease?machineId=mch_owner&wait=0s", nil, intruder); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("intruder leased for owner: %d %v", resp.StatusCode, body)
	}
}
