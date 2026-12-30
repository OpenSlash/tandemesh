package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// runDiff returns the latest unified diff reported by the agent daemon.
func (s *Server) runDiff(w http.ResponseWriter, r *http.Request) {
	run, err := s.store.GetRun(r.Context(), chi.URLParam(r, "id"))
	if err != nil || run == nil {
		writeErr(w, http.StatusNotFound, "E_NOT_FOUND", "run not found")
		return
	}
	if !s.requireWorkspace(w, r, run.WorkspaceID) {
		return
	}
	s.writeRunDiff(w, r, run)
}

// writeRunDiff answers for a run the caller has checked access to.
func (s *Server) writeRunDiff(w http.ResponseWriter, r *http.Request, run *domain.Run) {
	events, err := s.store.ListEventsOfTypes(r.Context(), run.ID, "workspace.diff")
	if err != nil {
		// Guests read this too, so the database's own words go to the log.
		s.log.Warn("read run changes", "run", run.ID, "error", err)
		writeErr(w, http.StatusInternalServerError, "E_DB", "could not read the run's changes")
		return
	}
	diff := ""
	truncated := false
	if len(events) > 0 {
		// A resumed run reports again; the last report is the whole change.
		last := events[len(events)-1]
		diff, _ = last.Payload["diff"].(string)
		truncated, _ = last.Payload["truncated"].(bool)
	}
	body := map[string]any{
		"runId":     run.ID,
		"diff":      diff,
		"truncated": truncated,
	}
	if run.DetailsClearedAt != nil {
		body["detailsClearedAt"] = run.DetailsClearedAt
	}
	writeJSON(w, http.StatusOK, body)
}

// addDiffStats says on each run how much code it changed, so a task's
// activity shows which runs touched code without loading every diff.
func (s *Server) addDiffStats(ctx context.Context, runs []*domain.Run) error {
	ids := make([]string, len(runs))
	for i, run := range runs {
		ids[i] = run.ID
	}
	diffs, err := s.store.RunDiffs(ctx, ids)
	if err != nil {
		return err
	}
	for _, run := range runs {
		if diff, ok := diffs[run.ID]; ok {
			stat := diffStat(diff)
			run.DiffStat = &stat
		}
	}
	return nil
}

// diffStat counts the files and lines a unified git diff changes. Lines
// count only inside hunks, so a removed line that begins with "--" is not
// taken for a file header.
func diffStat(diff string) domain.DiffStat {
	var stat domain.DiffStat
	inHunk := false
	for line := range strings.SplitSeq(diff, "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			stat.Files++
			inHunk = false
		case strings.HasPrefix(line, "@@"):
			inHunk = true
		case !inHunk:
		case strings.HasPrefix(line, "+"):
			stat.Additions++
		case strings.HasPrefix(line, "-"):
			stat.Deletions++
		}
	}
	return stat
}
