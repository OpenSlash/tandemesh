package api

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestAgentQuestionLifecycle(t *testing.T) {
	ts, st := newTestServerWithStore(t)
	agent := postJSON[domain.Agent](t, ts.URL+"/api/v1/agents", map[string]any{
		"workspaceId": "ws_default", "name": "question agent", "backend": "claude",
	})
	sess := postJSON[domain.AgentSession](t, ts.URL+"/api/v1/sessions", map[string]any{
		"workspaceId": "ws_default", "title": "question chat", "agentId": agent.ID,
	})
	run := postJSON[domain.Run](t, ts.URL+"/api/v1/sessions/"+sess.ID+"/runs", map[string]any{"prompt": "ask"})
	if _, ok, err := st.AssignRun(t.Context(), run.ID, "mch_q", time.Now().Add(time.Hour)); err != nil || !ok {
		t.Fatalf("assign run ok=%v err=%v", ok, err)
	}
	machineDo[domain.Event](t, http.MethodPost, ts.URL+"/api/v1/agentd/runs/"+run.ID+"/events", testMachineToken(t, st, "mch_q"), map[string]any{
		"type": "agent.question",
		"payload": map[string]any{
			"question": "Which branch?", "options": []string{"main", "release"},
		},
	})
	questions := getJSON[struct {
		Items []domain.AgentQuestion `json:"items"`
	}](t, ts.URL+"/api/v1/sessions/"+sess.ID+"/questions")
	if len(questions.Items) != 1 || questions.Items[0].Question != "Which branch?" {
		t.Fatalf("questions = %+v", questions.Items)
	}
	postJSON[domain.AgentQuestion](t, ts.URL+"/api/v1/questions/"+questions.Items[0].ID+"/answer", map[string]any{
		"answer": "release",
	})
	messages := getJSON[struct {
		Messages []sessionMessage `json:"messages"`
	}](t, ts.URL+"/api/v1/sessions/"+sess.ID+"/messages")
	found := false
	for _, message := range messages.Messages {
		if message.Kind == "question" && strings.Contains(message.Text, "A: release") {
			found = true
		}
	}
	if !found {
		t.Fatalf("question answer missing from transcript: %+v", messages.Messages)
	}
}
