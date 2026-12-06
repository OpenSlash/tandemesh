package dirlist

import (
	"os"
	"path/filepath"
	"strings"
)

// File is one file under a folder, for @-mentions.
type File struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Rel  string `json:"rel"`
}

// skipped folders hold dependencies or build output nobody mentions.
var skipped = map[string]bool{"node_modules": true, "dist": true, "build": true, "target": true, "vendor": true}

// Files returns up to limit files under root whose relative path contains
// query, skipping hidden folders and dependency or build folders.
func Files(root, query string, limit int) ([]File, error) {
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return nil, ErrNotDir
	}
	query = strings.ToLower(strings.TrimSpace(query))
	files := []File{}
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			// An unreadable folder is left out; the rest still lists.
			return nil
		}
		if len(files) >= limit {
			return filepath.SkipAll
		}
		if entry.IsDir() {
			name := entry.Name()
			if path != root && (strings.HasPrefix(name, ".") || skipped[name]) {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if query != "" && !strings.Contains(strings.ToLower(rel), query) {
			return nil
		}
		files = append(files, File{Name: entry.Name(), Path: path, Rel: rel})
		return nil
	})
	return files, nil
}
