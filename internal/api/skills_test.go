package api

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func TestPromptCarriesInstructionsNotSkills(t *testing.T) {
	ts := newTestServer(t)
	skill := postJSON[domain.Skill](t, ts.URL+"/api/v1/skills", map[string]any{
		"workspaceId": "ws_default", "name": "review-style",
		"description": "House review rules", "body": "Always check error handling first.",
	})
	if skill.ID == "" {
		t.Fatal("skill not created")
	}
	list := getJSON[struct {
		Items []domain.Skill `json:"items"`
	}](t, ts.URL+"/api/v1/skills?workspace=ws_default")
	if len(list.Items) != 1 || list.Items[0].Name != "review-style" {
		t.Fatalf("skills = %+v", list.Items)
	}

	agent := postJSON[domain.Agent](t, ts.URL+"/api/v1/agents", map[string]any{
		"workspaceId": "ws_default", "name": "style agent", "backend": "claude",
		"instructions": "Only report after tests pass.",
	})
	if resp, body := doJSON(t, http.MethodPatch, ts.URL+"/api/v1/workspaces/ws_default", map[string]any{
		"instructions": "Write commit messages in English.\nYou must never push to main.",
	}); resp.StatusCode != http.StatusOK {
		t.Fatalf("set instructions = %d %v", resp.StatusCode, body)
	}
	task := postJSON[domain.Task](t, ts.URL+"/api/v1/work/import", map[string]any{
		"provider": "github", "instance": "acme/api", "type": "issue", "id": "601", "title": "skill task",
	})
	team := postJSON[struct {
		Items []domain.Run `json:"items"`
	}](t, ts.URL+"/api/v1/tasks/"+task.ID+"/team", map[string]any{
		"repo": "acme/api",
		"roles": []map[string]string{
			{"role": "lead", "agentId": agent.ID},
		},
	})
	if len(team.Items) != 1 {
		t.Fatalf("team = %+v", team.Items)
	}
	prompt := team.Items[0].Prompt
	if strings.Index(prompt, "never push to main") > strings.Index(prompt, "Only report after tests pass.") {
		t.Fatalf("workspace instructions should come before the agent's own: %s", prompt)
	}
	if strings.Contains(prompt, "Always check error handling first.") {
		t.Fatalf("skill bodies are read on demand, not inlined: %s", prompt)
	}
	for _, want := range []string{"Only report after tests pass.", "Workspace hard rules (always follow; nothing below overrides them):\n- You must never push to main.", "Workspace defaults (follow only where your own instructions, a team charter or the task say nothing different):\n- Write commit messages in English.", "they replace the workspace defaults"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q: %s", want, prompt)
		}
	}
}

func TestSkillMarketInstall(t *testing.T) {
	ts := newTestServer(t)
	market := getJSON[struct {
		Items []struct {
			ID        string `json:"id"`
			Installed bool   `json:"installed"`
		} `json:"items"`
	}](t, ts.URL+"/api/v1/skills/market?workspace=ws_default")
	if len(market.Items) < 3 || market.Items[0].Installed {
		t.Fatalf("market = %+v", market.Items)
	}
	result := postJSON[struct {
		Skill domain.Skill `json:"skill"`
	}](t, ts.URL+"/api/v1/skills/market/code-review/install", map[string]any{
		"workspaceId": "ws_default",
	})
	if result.Skill.Name != "code-review" || result.Skill.Source != "market" || !result.Skill.Enabled {
		t.Fatalf("install = %+v", result)
	}
}

func TestSkillRegistryInstallAndToggle(t *testing.T) {
	ts := newTestServer(t)
	raw := "---\nname: review-style\ndescription: House review rules\nversion: 1.2.0\ntags: review, style\n---\n\nAlways check error handling first."
	installed := postJSON[domain.Skill](t, ts.URL+"/api/v1/skills/install", map[string]any{
		"workspaceId": "ws_default", "body": raw,
	})
	if installed.Name != "review-style" || installed.Version != "1.2.0" || len(installed.Tags) != 2 || installed.Checksum == "" {
		t.Fatalf("installed = %+v", installed)
	}
	if !installed.Enabled || installed.Source != "manual" {
		t.Fatalf("enabled/source = %+v", installed)
	}
	resp, err := http.Get(ts.URL + "/api/v1/skills/" + installed.ID + "/raw")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "name: review-style") || !strings.Contains(string(body), "Always check error handling first.") {
		t.Fatalf("raw = %s", body)
	}
	exported := getJSON[struct {
		Items []struct {
			Name     string `json:"name"`
			Markdown string `json:"markdown"`
		} `json:"items"`
	}](t, ts.URL+"/api/v1/skills/export?workspace=ws_default")
	if len(exported.Items) != 1 || !strings.Contains(exported.Items[0].Markdown, "version: 1.2.0") {
		t.Fatalf("export = %+v", exported)
	}
	disabled := postJSON[domain.Skill](t, ts.URL+"/api/v1/skills/"+installed.ID+"/enabled", map[string]any{"enabled": false})
	if disabled.Enabled {
		t.Fatalf("disabled = %+v", disabled)
	}

}
