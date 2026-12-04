// Package dirlist lists folders for the folder picker. agentd runs it on the
// machine a conversation will use, so the picker shows that machine's disk.
package dirlist

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// Entry is one folder.
type Entry struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// Listing is a folder's subfolders, or the starting points when Path is empty.
type Listing struct {
	Path    string  `json:"path"`
	Parent  string  `json:"parent"`
	Roots   []Entry `json:"roots,omitempty"`
	Entries []Entry `json:"entries"`
}

// ErrNotDir means the path is not a folder on this machine.
var ErrNotDir = errors.New("not a directory")

// List returns the visible subfolders of path; an empty path lists the roots.
func List(path string) (Listing, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return Listing{Roots: roots(), Entries: []Entry{}}, nil
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return Listing{}, ErrNotDir
	}
	items, err := os.ReadDir(path)
	if err != nil {
		if errors.Is(err, os.ErrPermission) && runtime.GOOS == "darwin" {
			return Listing{}, fmt.Errorf("macOS has not let Tandemesh read %s; allow it in System Settings → Privacy & Security → Files and Folders", path)
		}
		return Listing{}, err
	}
	entries := make([]Entry, 0, len(items))
	for _, item := range items {
		if !item.IsDir() || strings.HasPrefix(item.Name(), ".") {
			continue
		}
		entries = append(entries, Entry{Name: item.Name(), Path: filepath.Join(path, item.Name())})
	}
	sort.Slice(entries, func(i, j int) bool { return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name) })
	parent := filepath.Dir(path)
	if parent == path {
		parent = ""
	}
	return Listing{Path: path, Parent: parent, Entries: entries}, nil
}

func roots() []Entry {
	out := []Entry{}
	if home, err := os.UserHomeDir(); err == nil {
		out = append(out, Entry{Name: "Home", Path: home})
	}
	if filepath.Separator == '\\' {
		for drive := 'A'; drive <= 'Z'; drive++ {
			path := string(drive) + ":\\"
			if _, err := os.Stat(path); err == nil {
				out = append(out, Entry{Name: string(drive) + ":", Path: path})
			}
		}
	}
	return out
}
