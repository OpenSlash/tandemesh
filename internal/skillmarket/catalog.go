// Package skillmarket contains the discovery catalog for installable skills.
package skillmarket

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
)

// Entry is one skill available in the marketplace.
type Entry struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Version     string   `json:"version"`
	Author      string   `json:"author"`
	Tags        []string `json:"tags"`
	Body        string   `json:"body"`
	Source      string   `json:"source,omitempty"`
	SourceURL   string   `json:"sourceUrl,omitempty"`
	// ExtraFiles counts the files beside SKILL.md, which are not installed.
	ExtraFiles int `json:"extraFiles,omitempty"`
}

// Load reads a catalog from a JSON file. No file is an empty catalog.
func Load(path string) ([]Entry, error) {
	if strings.TrimSpace(path) == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var entries []Entry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, err
	}
	for i := range entries {
		if entries[i].Source == "" {
			entries[i].Source = "catalog"
		}
	}
	return entries, nil
}

// Search filters entries by name, description, author or tags.
func Search(entries []Entry, query string) []Entry {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return entries
	}
	out := make([]Entry, 0, len(entries))
	for _, entry := range entries {
		text := strings.ToLower(entry.Name + " " + entry.Description + " " + entry.Author + " " + strings.Join(entry.Tags, " "))
		if strings.Contains(text, query) {
			out = append(out, entry)
		}
	}
	return out
}
