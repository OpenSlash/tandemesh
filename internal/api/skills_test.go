package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/assistant"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/skillmarket"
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
		"instructions": "Write commit messages in English.\n! You must never push to main.\nYou must keep PRs small.",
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
	for _, want := range []string{"Only report after tests pass.", "Workspace hard rules (always follow; nothing below overrides them):\n- You must never push to main.", "Workspace defaults (follow only where your own instructions, a team charter or the task say nothing different):\n- Write commit messages in English.\n- You must keep PRs small.", "they replace the workspace defaults"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q: %s", want, prompt)
		}
	}
}

func TestSkillMarketFromGitHub(t *testing.T) {
	github := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/acme/skills":
			_, _ = io.WriteString(w, `{"full_name":"Acme/skills","default_branch":"main"}`)
		case "/repos/Acme/skills/git/trees/main":
			_, _ = io.WriteString(w, `{"tree":[{"path":"pdf/SKILL.md","type":"blob"},{"path":"pdf/fill.py","type":"blob","mode":"100755","size":5}]}`)
		case "/Acme/skills/main/pdf/SKILL.md":
			_, _ = io.WriteString(w, "---\nname: pdf\ndescription: >\n  Read and\n  fill PDFs\n---\n\n# PDF")
		case "/Acme/skills/main/pdf/fill.py":
			_, _ = io.WriteString(w, "\xff\x00fill")
		case "/repos/acme/empty":
			_, _ = io.WriteString(w, `{"full_name":"acme/empty","default_branch":"main"}`)
		case "/repos/acme/empty/git/trees/main":
			_, _ = io.WriteString(w, `{"tree":[{"path":"README.md","type":"blob"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer github.Close()
	api, raw := skillmarket.GitHubAPI, skillmarket.GitHubRaw
	skillmarket.GitHubAPI, skillmarket.GitHubRaw = github.URL, github.URL
	defer func() { skillmarket.GitHubAPI, skillmarket.GitHubRaw = api, raw }()

	ts, st := newTestServerWithStore(t)
	type market struct {
		Items []struct {
			ID, Name, Description string
			Files                 []string
			Installed             bool
		}
		Sources []skillSource
	}
	read := func() market { return getJSON[market](t, ts.URL+"/api/v1/skills/market?workspace=ws_default") }
	if m := read(); len(m.Items) != 0 || len(m.Sources) != 0 {
		t.Fatalf("a new market = %+v, want it empty", m)
	}
	for repo, want := range map[string]int{"nonsense": 400, "acme/empty": 422, "acme/missing": 502} {
		if resp, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/skills/sources", map[string]any{"repo": repo}); resp.StatusCode != want {
			t.Errorf("add %s = %d, want %d", repo, resp.StatusCode, want)
		}
	}
	source := postJSON[skillSource](t, ts.URL+"/api/v1/skills/sources", map[string]any{"repo": "https://github.com/acme/skills"})
	if source.Repo != "Acme/skills" || source.Skills != 1 {
		t.Fatalf("source = %+v", source)
	}
	m := read()
	if len(m.Sources) != 1 || len(m.Items) != 1 || m.Items[0].Description != "Read and fill PDFs" || len(m.Items[0].Files) != 1 {
		t.Fatalf("market = %+v", m)
	}
	result := postJSON[struct {
		Skill domain.Skill `json:"skill"`
	}](t, ts.URL+"/api/v1/skills/market/"+m.Items[0].ID+"/install", map[string]any{"workspaceId": "ws_default"})
	if result.Skill.Name != "pdf" || result.Skill.Source != "market" || !result.Skill.Enabled {
		t.Fatalf("install = %+v", result)
	}
	files, err := st.SkillFiles(t.Context(), result.Skill.ID)
	if err != nil || len(files) != 1 || files[0].Path != "fill.py" || !files[0].Executable || string(files[0].Content) != "\xff\x00fill" {
		t.Fatalf("installed files = %+v %v", files, err)
	}
	list, err := st.ListSkills(t.Context(), "ws_default")
	if err != nil || len(list) != 1 || len(list[0].Files) != 1 || list[0].Files[0].Content != nil {
		t.Fatalf("listed skills = %+v %v", list, err)
	}
	// Written again by hand, it is another skill and keeps none of the files.
	postJSON[domain.Skill](t, ts.URL+"/api/v1/skills", map[string]any{"workspaceId": "ws_default", "name": "pdf", "description": "mine", "body": "mine"})
	if files, _ := st.SkillFiles(t.Context(), result.Skill.ID); len(files) != 0 {
		t.Fatalf("files of the replaced skill = %+v", files)
	}
	if !read().Items[0].Installed {
		t.Fatal("the market does not show the skill as installed")
	}
	if resp, _ := doJSON(t, http.MethodDelete, ts.URL+"/api/v1/skills/sources?repo=Acme/skills", nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("remove = %d", resp.StatusCode)
	}
	if m := read(); len(m.Sources) != 0 || len(m.Items) != 0 {
		t.Fatalf("market without the source = %+v", m)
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

// A skill reaches every agent of the workspace, so one an agent wrote waits
// for a person.
func TestAssistantSavesSkillsTurnedOff(t *testing.T) {
	ts, st := newAssistantPlane(t)
	token, err := assistant.Issue([]byte("plane-session-key"), assistant.Claims{User: "me"}, time.Now(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	c := &mcpClient{t: t, url: ts.URL, token: token}
	args := map[string]any{"name": "release-notes", "description": "Write release notes. Use when asked for them.", "body": "Run scripts/log.sh.",
		"files": []map[string]any{{"path": "scripts/log.sh", "text": "git log", "executable": true}}}
	saved, errText := c.tool("save_skill", args)
	if errText != "" {
		t.Fatal(errText)
	}
	id := saved.(map[string]any)["id"].(string)
	enabled := func() bool {
		skill, err := st.GetSkill(t.Context(), id)
		if err != nil || skill == nil {
			t.Fatalf("skill = %v %v", skill, err)
		}
		return skill.Enabled
	}
	if enabled() {
		t.Fatal("the assistant's skill is on before anyone read it")
	}
	on := map[string]any{"enabled": true}
	if status, _ := call(t, http.MethodPost, ts.URL+"/api/v1/skills/"+id+"/enabled", token, on); status != http.StatusForbidden {
		t.Fatalf("the assistant turns it on = %d, want 403", status)
	}
	if status, _ := call(t, http.MethodPut, ts.URL+"/api/v1/skills/"+id, token, map[string]any{"body": "x"}); status != http.StatusForbidden {
		t.Fatalf("the assistant edits it in place = %d, want 403", status)
	}
	if status, _ := call(t, http.MethodPost, ts.URL+"/api/v1/skills/"+id+"/enabled", "desk-token", on); status != http.StatusOK || !enabled() {
		t.Fatalf("the owner turns it on = %d", status)
	}
	got, errText := c.tool("get_skill", map[string]any{"id": id})
	if errText != "" || got.(map[string]any)["files"].([]any)[0].(map[string]any)["text"] != "git log" {
		t.Fatalf("get_skill = %v %s", got, errText)
	}
	if _, errText := c.tool("save_skill", args); errText != "" || enabled() {
		t.Fatalf("saved again = %q, on = %v, want it off", errText, enabled())
	}
	args["files"] = []map[string]any{{"path": "../x", "text": "x"}}
	if _, errText := c.tool("save_skill", args); !strings.Contains(errText, "bad path") {
		t.Fatalf("a file outside the skill = %q", errText)
	}
	args["name"] = "Release Notes"
	if _, errText := c.tool("save_skill", args); !strings.Contains(errText, "lowercase") {
		t.Fatalf("a bad name = %q", errText)
	}
}
