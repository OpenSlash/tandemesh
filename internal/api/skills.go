package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
	skillslib "github.com/OpenSlash/tandemesh/internal/skills"
)

type skillRequest struct {
	WorkspaceID string   `json:"workspaceId"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Version     string   `json:"version"`
	Source      string   `json:"source"`
	SourceURL   string   `json:"sourceUrl"`
	Tags        []string `json:"tags"`
	Enabled     *bool    `json:"enabled"`
	Body        string   `json:"body"`
	Files       []struct {
		Path       string `json:"path"`
		Text       string `json:"text"`
		Executable bool   `json:"executable"`
	} `json:"files"`
}

// skillName is what the Agent Skills format allows.
var skillName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// byAgent reports whether an agent, not a person, makes a request. What it
// asks for may come from a ticket or a web page it read.
func byAgent(r *http.Request) bool {
	_, assistant := assistantClaims(r.Context())
	return assistant || r.Header.Get("X-Tandemesh-Via") != ""
}

type skillInstallRequest struct {
	WorkspaceID string   `json:"workspaceId"`
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Source      string   `json:"source"`
	SourceURL   string   `json:"sourceUrl"`
	Tags        []string `json:"tags"`
	Enabled     *bool    `json:"enabled"`
	Body        string   `json:"body"`
}

func (s *Server) listSkills(w http.ResponseWriter, r *http.Request) {
	workspaceID := r.URL.Query().Get("workspace")
	if workspaceID == "" {
		workspaceID = "ws_default"
	}
	if !s.requireWorkspace(w, r, workspaceID) {
		return
	}
	items, err := s.store.ListSkills(r.Context(), workspaceID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if items == nil {
		items = []*domain.Skill{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) getSkill(w http.ResponseWriter, r *http.Request) {
	skill, err := s.store.GetSkill(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if skill == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "skill not found")
		return
	}
	if !s.requireWorkspace(w, r, skill.WorkspaceID) {
		return
	}
	writeJSON(w, http.StatusOK, skill)
}

func (s *Server) createSkill(w http.ResponseWriter, r *http.Request) {
	var req skillRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if len(req.Name) > 64 || !skillName.MatchString(req.Name) {
		writeErr(w, http.StatusBadRequest, "E_NAME", "name must be lowercase letters, digits and hyphens, up to 64")
		return
	}
	files := make([]domain.SkillFile, len(req.Files))
	for i, f := range req.Files {
		files[i] = domain.SkillFile{Path: f.Path, Content: []byte(f.Text), Executable: f.Executable}
		files[i].Sum()
	}
	if err := domain.ValidateSkillFiles(files); err != nil {
		writeErr(w, http.StatusBadRequest, "E_FILES", err.Error())
		return
	}
	if req.WorkspaceID == "" {
		req.WorkspaceID = "ws_default"
	}
	if !s.requireWorkspace(w, r, req.WorkspaceID) {
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	source := req.Source
	if source == "" {
		source = "manual"
	}
	if byAgent(r) {
		// Every agent of the workspace would follow it: a person reads it
		// first and turns it on.
		enabled, source = false, "assistant"
	}
	skill := &domain.Skill{
		ID: "skl_" + ulid.Make().String(), WorkspaceID: req.WorkspaceID, Files: files,
		Name: req.Name, Description: req.Description, Version: req.Version,
		Source: source, SourceURL: req.SourceURL, Tags: req.Tags, Enabled: enabled, Body: req.Body,
	}
	created, err := s.store.InstallSkill(r.Context(), skill)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) updateSkill(w http.ResponseWriter, r *http.Request) {
	if byAgent(r) {
		writeErr(w, http.StatusForbidden, "E_FORBIDDEN", "an agent saves a skill again instead, which turns it off until a person reads it")
		return
	}
	skill, err := s.store.GetSkill(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if skill == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "skill not found")
		return
	}
	if !s.requireWorkspace(w, r, skill.WorkspaceID) {
		return
	}
	var req skillRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if req.Name != "" {
		skill.Name = strings.TrimSpace(req.Name)
	}
	skill.Description = req.Description
	skill.Body = req.Body
	if req.Version != "" {
		skill.Version = req.Version
	}
	if req.Source != "" {
		skill.Source = req.Source
	}
	if req.SourceURL != "" {
		skill.SourceURL = req.SourceURL
	}
	if req.Tags != nil {
		skill.Tags = req.Tags
	}
	if req.Enabled != nil {
		skill.Enabled = *req.Enabled
	}
	if err := s.store.UpsertSkill(r.Context(), skill); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	updated, _ := s.store.GetSkillByName(r.Context(), skill.WorkspaceID, skill.Name)
	if updated == nil {
		updated = skill
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) deleteSkill(w http.ResponseWriter, r *http.Request) {
	skill, err := s.store.GetSkill(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if skill == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "skill not found")
		return
	}
	if !s.requireWorkspace(w, r, skill.WorkspaceID) {
		return
	}
	ok, err := s.store.DeleteSkill(r.Context(), skill.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if !ok {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "skill not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) setSkillEnabled(w http.ResponseWriter, r *http.Request) {
	skill, err := s.store.GetSkill(r.Context(), chi.URLParam(r, "id"))
	if err != nil || skill == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "skill not found")
		return
	}
	if !s.requireWorkspace(w, r, skill.WorkspaceID) {
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if req.Enabled && byAgent(r) {
		writeErr(w, http.StatusForbidden, "E_FORBIDDEN", "turning a skill on takes a person")
		return
	}
	updated, err := s.store.SetSkillEnabled(r.Context(), skill.ID, req.Enabled)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) installSkill(w http.ResponseWriter, r *http.Request) {
	var req skillInstallRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	if req.WorkspaceID == "" {
		req.WorkspaceID = "ws_default"
	}
	if !s.requireWorkspace(w, r, req.WorkspaceID) {
		return
	}
	raw := []byte(req.Body)
	var files []domain.SkillFile
	source := req.Source
	if source == "" {
		source = "manual"
	}
	if strings.TrimSpace(req.SourceURL) != "" {
		if !strings.HasPrefix(req.SourceURL, "http://") && !strings.HasPrefix(req.SourceURL, "https://") {
			writeErr(w, http.StatusBadRequest, "E_URL", "sourceUrl must be http(s)")
			return
		}
		bundle, err := s.fetchSkillBundle(r.Context(), req.SourceURL)
		if err != nil {
			writeErr(w, http.StatusBadGateway, "E_FETCH", err.Error())
			return
		}
		if bundle != nil {
			raw, files, req.SourceURL = bundle.SkillMD, bundle.Files, bundle.SourceURL
		} else if raw, err = fetchSkillMD(r.Context(), req.SourceURL); err != nil {
			writeErr(w, http.StatusBadGateway, "E_FETCH", err.Error())
			return
		}
		source = "url"
	}
	if len(raw) == 0 {
		writeErr(w, http.StatusBadRequest, "E_BODY", "body or sourceUrl is required")
		return
	}
	name := strings.TrimSpace(req.Name)
	description := ""
	body := strings.TrimSpace(string(raw))
	version := req.Version
	tags := req.Tags
	if parsed, err := skillslib.Parse(raw); err == nil {
		if name == "" {
			name = parsed.Name
		}
		if description == "" {
			description = parsed.Description
		}
		if parsed.Body != "" {
			body = parsed.Body
		}
		if version == "" {
			version = parsed.Version
		}
		if len(tags) == 0 {
			tags = parsed.Tags
		}
	}
	if name == "" {
		writeErr(w, http.StatusBadRequest, "E_NAME", "name is required when the document has no frontmatter")
		return
	}
	sum := sha256.Sum256(raw)
	enabled := !byAgent(r)
	if req.Enabled != nil {
		enabled = enabled && *req.Enabled
	}
	skill := &domain.Skill{
		ID: "skl_" + ulid.Make().String(), WorkspaceID: req.WorkspaceID, Name: name,
		Description: description, Version: version, Source: source, SourceURL: req.SourceURL,
		Tags: tags, Enabled: enabled, Checksum: hex.EncodeToString(sum[:]), Body: body, Files: files,
	}
	installed, err := s.store.InstallSkill(r.Context(), skill)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, installed)
}

// fetchSkillMD downloads a single SKILL.md.
func fetchSkillMD(ctx context.Context, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, errors.New("source returned " + resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}

// skillFiles returns a skill's files with their content.
func (s *Server) skillFiles(w http.ResponseWriter, r *http.Request) {
	skill, err := s.store.GetSkill(r.Context(), chi.URLParam(r, "id"))
	if err != nil || skill == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "skill not found")
		return
	}
	if !s.requireWorkspace(w, r, skill.WorkspaceID) {
		return
	}
	files, err := s.store.SkillFiles(r.Context(), skill.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": files})
}

// agentdRunSkill gives a machine the files of a skill its run may use.
func (s *Server) agentdRunSkill(w http.ResponseWriter, r *http.Request) {
	run, err := s.store.GetRun(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	skill, err := s.store.GetSkill(r.Context(), chi.URLParam(r, "skillId"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	if run == nil || skill == nil || skill.WorkspaceID != run.WorkspaceID {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "skill not found")
		return
	}
	files, err := s.store.SkillFiles(r.Context(), skill.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": files})
}

func (s *Server) rawSkill(w http.ResponseWriter, r *http.Request) {
	skill, err := s.store.GetSkill(r.Context(), chi.URLParam(r, "id"))
	if err != nil || skill == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "skill not found")
		return
	}
	if !s.requireWorkspace(w, r, skill.WorkspaceID) {
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	_, _ = w.Write([]byte(skillslib.Render(skillslib.Skill{
		Name: skill.Name, Description: skill.Description, Version: skill.Version, Tags: skill.Tags, Body: skill.Body,
	})))
}

func (s *Server) exportSkills(w http.ResponseWriter, r *http.Request) {
	workspaceID := r.URL.Query().Get("workspace")
	if workspaceID == "" {
		workspaceID = "ws_default"
	}
	if !s.requireWorkspace(w, r, workspaceID) {
		return
	}
	items, err := s.store.ListSkills(r.Context(), workspaceID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	out := make([]map[string]any, 0, len(items))
	for _, skill := range items {
		files, err := s.store.SkillFiles(r.Context(), skill.ID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
			return
		}
		out = append(out, map[string]any{
			"id": skill.ID, "name": skill.Name, "version": skill.Version, "enabled": skill.Enabled,
			"files": files,
			"markdown": skillslib.Render(skillslib.Skill{
				Name: skill.Name, Description: skill.Description, Version: skill.Version, Tags: skill.Tags, Body: skill.Body,
			}),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

// instructionsPrompt is what an agent reads before any task: the
// workspace's instructions, then its own. Workspace instructions are plain
// text for everyone; tasks go to an agent or a group, and who does what
// belongs in a group's charter. Skills are not here: agentd lists them for
// the agent to open on demand.
func (s *Server) instructionsPrompt(ctx context.Context, workspaceID, agentID string) string {
	if agentID == "" {
		return ""
	}
	agent, err := s.store.GetAgent(ctx, agentID)
	if err != nil || agent == nil {
		return ""
	}
	var parts []string
	ownHeader := "Agent instructions:"
	if ws, err := s.store.GetWorkspace(ctx, workspaceID); err == nil && ws != nil {
		if text := workspacePrompt(ws.Instructions); text != "" {
			parts = append(parts, text)
			ownHeader = "Agent instructions (yours; they replace the workspace defaults above where they differ):"
		}
	}
	if instructions := strings.TrimSpace(agent.Instructions); instructions != "" {
		parts = append(parts, ownHeader+"\n"+instructions)
	}
	return strings.Join(parts, "\n\n")
}

// A line that starts with "!" is a hard rule. A mark rather than words like
// "must" works in every language the instructions are written in. Splitting
// the lines into rules and defaults, rather than explaining a ranking, is
// what models follow reliably when an agent's own instructions disagree.
const hardRuleMark = "!"

// workspacePrompt renders workspace instructions as hard rules that nothing
// overrides and defaults that a charter, an agent or the task may replace.
func workspacePrompt(text string) string {
	var rules, defaults []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "-*•"))
		if line == "" {
			continue
		}
		if rule, ok := strings.CutPrefix(line, hardRuleMark); ok {
			if rule = strings.TrimSpace(rule); rule != "" {
				rules = append(rules, rule)
			}
		} else {
			defaults = append(defaults, line)
		}
	}
	var parts []string
	if len(rules) > 0 {
		parts = append(parts, "Workspace hard rules (always follow; nothing below overrides them):\n- "+strings.Join(rules, "\n- "))
	}
	if len(defaults) > 0 {
		parts = append(parts, "Workspace defaults (follow only where your own instructions, a team charter or the task say nothing different):\n- "+strings.Join(defaults, "\n- "))
	}
	return strings.Join(parts, "\n\n")
}
