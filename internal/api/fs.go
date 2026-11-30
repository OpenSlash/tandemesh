package api

import (
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type directoryEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// listDirectories exposes a small local folder browser for choosing a
// conversation working directory.
func (s *Server) listDirectories(w http.ResponseWriter, r *http.Request) {
	requested := strings.TrimSpace(r.URL.Query().Get("path"))
	if requested == "" {
		writeJSON(w, http.StatusOK, map[string]any{
			"path":    "",
			"parent":  "",
			"roots":   directoryRoots(),
			"entries": []directoryEntry{},
		})
		return
	}
	info, err := os.Stat(requested)
	if err != nil || !info.IsDir() {
		writeErr(w, http.StatusBadRequest, "E_PATH", "not a directory")
		return
	}
	items, err := os.ReadDir(requested)
	if err != nil {
		writeErr(w, http.StatusForbidden, "E_PATH", err.Error())
		return
	}
	entries := make([]directoryEntry, 0, len(items))
	for _, item := range items {
		if !item.IsDir() {
			continue
		}
		name := item.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		entries = append(entries, directoryEntry{Name: name, Path: filepath.Join(requested, name)})
	}
	sort.Slice(entries, func(i, j int) bool { return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name) })
	parent := filepath.Dir(requested)
	if parent == requested {
		parent = ""
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":    requested,
		"parent":  parent,
		"entries": entries,
	})
}

type fileEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Rel  string `json:"rel"`
}

// listFiles returns workspace files for @-mentions in the conversation input.
func (s *Server) listFiles(w http.ResponseWriter, r *http.Request) {
	root := strings.TrimSpace(r.URL.Query().Get("path"))
	query := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("query")))
	if root == "" {
		writeErr(w, http.StatusBadRequest, "E_PATH", "path is required")
		return
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		writeErr(w, http.StatusBadRequest, "E_PATH", "not a directory")
		return
	}
	entries := []fileEntry{}
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || len(entries) >= 80 {
			return nil
		}
		if entry.IsDir() {
			name := entry.Name()
			if path != root && (strings.HasPrefix(name, ".") || name == "node_modules" || name == "dist" || name == "build" || name == ".git") {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		if query != "" && !strings.Contains(strings.ToLower(rel), query) {
			return nil
		}
		entries = append(entries, fileEntry{Name: entry.Name(), Path: path, Rel: filepath.ToSlash(rel)})
		return nil
	})
	writeJSON(w, http.StatusOK, map[string]any{"items": entries})
}

func directoryRoots() []directoryEntry {
	roots := []directoryEntry{}
	if home, err := os.UserHomeDir(); err == nil {
		roots = append(roots, directoryEntry{Name: "Home", Path: home})
	}
	if cwd, err := os.Getwd(); err == nil {
		roots = append(roots, directoryEntry{Name: "Current directory", Path: cwd})
	}
	if filepath.Separator == '\\' {
		for drive := 'A'; drive <= 'Z'; drive++ {
			path := string(drive) + ":\\"
			if _, err := os.Stat(path); err == nil {
				roots = append(roots, directoryEntry{Name: string(drive) + ":", Path: path})
			}
		}
	}
	return roots
}
