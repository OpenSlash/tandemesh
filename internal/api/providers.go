package api

import (
	"net/http"

	"github.com/OpenSlash/tandemesh/internal/integration"
)

// listProviders exposes the integration manifests so the console and the
// policy engine can render capabilities without provider-specific code.
func (s *Server) listProviders(w http.ResponseWriter, r *http.Request) {
	kind := integration.Kind(r.URL.Query().Get("kind"))
	items := s.integrations.List()
	if kind != "" {
		filtered := items[:0]
		for _, m := range items {
			if m.Kind == kind {
				filtered = append(filtered, m)
			}
		}
		items = filtered
	}
	out := make([]providerView, 0, len(items))
	for _, m := range items {
		ad, _ := s.integrations.Get(m.ID)
		out = append(out, providerView{Manifest: m, Features: ad.Features()})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

// providerView is a manifest plus the optional features its adapter implements.
type providerView struct {
	integration.Manifest
	Features []integration.Feature `json:"features"`
}
