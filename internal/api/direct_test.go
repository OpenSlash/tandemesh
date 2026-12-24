package api

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestDirectTransportSelection(t *testing.T) {
	for _, tc := range []struct {
		name, id, cli, status, requested string
		imported                         bool
		want                             string
	}{
		{"native without adapter", "codex", "codex", "adapter-missing", "", false, "native"},
		{"native with broken adapter", "codex", "codex", "broken", "auto", false, "native"},
		{"auto preference", "codex", "codex", "ready", "auto", false, "native"},
		{"explicit ACP", "codex", "codex", "ready", "acp", false, "acp"},
		{"no adapter", "codex", "codex", "adapter-missing", "acp", false, ""},
		{"adapter only", "codex", "", "ready", "auto", false, "acp"},
		{"no native", "codex", "", "ready", "native", false, ""},
		{"native history cannot switch", "codex", "", "ready", "auto", true, ""},
		{"custom", "my-codex", "custom", "ready", "auto", false, "acp"},
		{"ACP only", "gemini", "gemini", "ready", "native", false, ""},
		{"shell is not a conversation", "gemini", "gemini", "ready", "pty", false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &domain.Machine{RuntimeDetails: []domain.RuntimeStatus{{ID: tc.id, CLI: tc.cli, Status: tc.status}}}
			if got := resolveTransport(m, tc.id, tc.requested, tc.imported); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDirectTransportBinding(t *testing.T) {
	_, st := newTestServerWithStore(t)
	c := &domain.Conversation{ID: "conv_1", Provider: "codex", Transport: "acp", BackendSessionID: "previous"}
	if err := st.CreateConversation(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	saved, err := st.GetConversation(t.Context(), c.ID)
	if err != nil || saved == nil {
		t.Fatalf("get: %v, %v", saved, err)
	}
	start := conversationStart(saved)
	if start.Transport != "acp" || start.Runtime != "codex" || start.Command != "" || start.Thread != "previous" {
		t.Fatalf("resume: %+v", start)
	}
}

func TestDirectLegacyBinding(t *testing.T) {
	start := conversationStart(&domain.Conversation{Provider: "codex", BackendSessionID: "existing"})
	if start.Transport != "native" || start.Command != "codex" || start.Runtime != "" {
		t.Fatalf("legacy resume: %+v", start)
	}
}

func TestDirectMachineCapabilities(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	machine := &domain.Machine{ID: "m", Name: "test", Status: "online", RuntimeDetails: []domain.RuntimeStatus{
		{ID: "codex", CLI: "codex", Status: domain.RuntimeAdapterMissing},
		{ID: "custom", Status: domain.RuntimeReady},
	}}
	if err := st.UpsertMachine(t.Context(), machine); err != nil {
		t.Fatal(err)
	}
	res, err := http.Get(ts.URL + "/api/v1/machines")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body struct{ Items []domain.Machine }
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if len(body.Items) != 1 || len(body.Items[0].RuntimeDetails) != 2 {
		t.Fatalf("missing machine details: %+v", body)
	}
	details := body.Items[0].RuntimeDetails
	if !slices.Equal(details[0].DirectTransports, []string{"native"}) || details[0].Status != domain.RuntimeAdapterMissing || !slices.Equal(details[1].DirectTransports, []string{"acp"}) {
		t.Fatalf("wrong direct capability: %+v", details)
	}
	// A stale picker must not cause the plane to start a different protocol.
	fail, err := http.Post(ts.URL+"/api/v1/conversations", "application/json", strings.NewReader(`{"machineId":"m","runtimeId":"codex","transport":"acp"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer fail.Body.Close()
	if fail.StatusCode != http.StatusBadRequest {
		t.Fatalf("unsupported adapter: %s", fail.Status)
	}
}

func TestDirectRejectsACPSandbox(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	machine := &domain.Machine{ID: "m", Name: "test", Status: "online", RuntimeDetails: []domain.RuntimeStatus{{ID: "codex", Status: domain.RuntimeReady}}}
	if err := st.UpsertMachine(t.Context(), machine); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"auto", "acp"} {
		t.Run(mode, func(t *testing.T) {
			body := `{"machineId":"m","runtimeId":"codex","transport":"` + mode + `","sandboxMode":"read-only"}`
			res, err := http.Post(ts.URL+"/api/v1/conversations", "application/json", strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != http.StatusBadRequest {
				t.Fatalf("sandbox override: %s", res.Status)
			}
		})
	}
}

func TestResumeGoesOnWithTheAgentsSession(t *testing.T) {
	yes, no := true, false
	for name, tc := range map[string]struct {
		loads *bool
		want  string
	}{"can": {&yes, "thread-1"}, "cannot": {&no, ""}, "unknown": {nil, ""}} {
		t.Run(name, func(t *testing.T) {
			ts, st := newTestServerWithStore(t)
			m := &domain.Machine{ID: "m", Name: "test", Status: "online", RuntimeDetails: []domain.RuntimeStatus{{ID: "gemini", Status: domain.RuntimeReady, LoadSession: tc.loads}}}
			if err := st.UpsertMachine(t.Context(), m); err != nil {
				t.Fatal(err)
			}
			if err := st.CreateConversation(t.Context(), &domain.Conversation{ID: "conv_1", MachineID: "m", Provider: "gemini", RuntimeID: "gemini", Transport: "acp", Status: "disconnected"}); err != nil {
				t.Fatal(err)
			}
			if err := st.SetConversationRuntimeSession(t.Context(), "conv_1", "thread-1"); err != nil {
				t.Fatal(err)
			}
			done := make(chan struct{})
			go func() {
				defer close(done)
				if resp, err := http.Post(ts.URL+"/api/v1/conversations/conv_1/resume", "application/json", nil); err == nil {
					resp.Body.Close()
				}
			}()
			var jobs []*domain.MachineJob
			for deadline := time.Now().Add(4 * time.Second); len(jobs) == 0 && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
				var err error
				if jobs, err = st.ClaimMachineJobs(t.Context(), "m", 1); err != nil {
					t.Fatal(err)
				}
			}
			if len(jobs) == 0 {
				t.Fatal("no start job")
			}
			var start domain.LiveStart
			if err := json.Unmarshal(jobs[0].Payload, &start); err != nil || start.Thread != tc.want {
				t.Fatalf("resumes %q, want %q (%v)", start.Thread, tc.want, err)
			}
			if err := st.FinishMachineJob(t.Context(), jobs[0].ID, "m", "failed", nil, "test stop"); err != nil {
				t.Fatal(err)
			}
			<-done
		})
	}
}
