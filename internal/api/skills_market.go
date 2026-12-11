package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/internal/skillmarket"
)

type marketSkill struct {
	skillmarket.Entry
	Installed bool `json:"installed"`
}

// skillSource is a repository the market lists, and why it could not be read.
type skillSource struct {
	Repo   string `json:"repo"`
	Skills int    `json:"skills"`
	Error  string `json:"error,omitempty"`
}

func (s *Server) skillMarketEntries(ctx context.Context) ([]skillmarket.Entry, []skillSource, error) {
	entries, err := skillmarket.Load(s.cfg.SkillMarketFile)
	if err != nil {
		return nil, nil, err
	}
	if url := strings.TrimSpace(s.cfg.SkillMarketURL); url != "" {
		remote, err := skillmarket.FetchCatalog(ctx, url)
		if err != nil {
			if s.log != nil {
				s.log.Warn("skill market source", "err", err)
			}
		}
		entries = append(entries, remote...)
	}
	repos, err := s.store.ListSkillSources(ctx)
	if err != nil {
		return nil, nil, err
	}
	sources := make([]skillSource, 0, len(repos))
	for _, name := range repos {
		source := skillSource{Repo: name}
		repo, err := s.fetchSkillRepo(ctx, name)
		if err != nil {
			source.Error = err.Error()
		}
		source.Skills = len(repo.Entries)
		sources = append(sources, source)
		entries = append(entries, repo.Entries...)
	}
	return entries, sources, nil
}

func (s *Server) fetchSkillRepo(ctx context.Context, repo string) (skillmarket.Repo, error) {
	return skillmarket.FetchRepo(ctx, repo, s.providerCredential(ctx, "github").AccessToken)
}

// addSkillSource adds a GitHub repository to the market once it has proved
// to hold skills.
func (s *Server) addSkillSource(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "ws_default") {
		return
	}
	var req struct {
		Repo string `json:"repo"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "E_BODY", err.Error())
		return
	}
	name := skillmarket.ParseRepo(req.Repo)
	if name == "" {
		writeErr(w, http.StatusBadRequest, "E_REPO", "repo must be owner/name or a GitHub address")
		return
	}
	repo, err := s.fetchSkillRepo(r.Context(), name)
	if errors.Is(err, skillmarket.ErrNoSkills) {
		writeErr(w, http.StatusUnprocessableEntity, "E_NO_SKILLS", err.Error())
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadGateway, "E_FETCH", err.Error())
		return
	}
	if err := s.store.AddSkillSource(r.Context(), repo.Name); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, skillSource{Repo: repo.Name, Skills: len(repo.Entries)})
}

func (s *Server) removeSkillSource(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "ws_default") {
		return
	}
	if err := s.store.RemoveSkillSource(r.Context(), r.URL.Query().Get("repo")); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listSkillMarket(w http.ResponseWriter, r *http.Request) {
	workspaceID := r.URL.Query().Get("workspace")
	if workspaceID == "" {
		workspaceID = "ws_default"
	}
	if !s.requireWorkspace(w, r, workspaceID) {
		return
	}
	entries, sources, err := s.skillMarketEntries(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_MARKET", err.Error())
		return
	}
	entries = skillmarket.Search(entries, r.URL.Query().Get("q"))
	installed := map[string]bool{}
	if skills, err := s.store.ListSkills(r.Context(), workspaceID); err == nil {
		for _, skill := range skills {
			installed[skill.Name] = true
		}
	}
	items := make([]marketSkill, 0, len(entries))
	for _, entry := range entries {
		items = append(items, marketSkill{Entry: entry, Installed: installed[entry.Name]})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "sources": sources})
}

func (s *Server) installSkillMarket(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	entries, _, err := s.skillMarketEntries(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "E_MARKET", err.Error())
		return
	}
	var entry *skillmarket.Entry
	for i := range entries {
		if entries[i].ID == id {
			entry = &entries[i]
			break
		}
	}
	if entry == nil {
		writeErr(w, http.StatusNotFound, "E_MARKET", "market skill not found")
		return
	}

	var req struct {
		WorkspaceID string `json:"workspaceId"`
	}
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

	sourceURL := entry.SourceURL
	if sourceURL == "" {
		sourceURL = "tandemesh://skill-market/" + entry.ID
	}
	skill := &domain.Skill{
		ID:          "skl_" + ulid.Make().String(),
		WorkspaceID: req.WorkspaceID,
		Name:        entry.Name,
		Description: entry.Description,
		Version:     entry.Version,
		Source:      "market",
		SourceURL:   sourceURL,
		Tags:        entry.Tags,
		Enabled:     true,
		Body:        entry.Body,
	}
	if err := s.store.UpsertSkill(r.Context(), skill); err != nil {
		writeErr(w, http.StatusInternalServerError, "E_DB", err.Error())
		return
	}
	created, _ := s.store.GetSkillByName(r.Context(), req.WorkspaceID, entry.Name)
	if created == nil {
		created = skill
	}

	writeJSON(w, http.StatusCreated, map[string]any{"skill": created})
}
