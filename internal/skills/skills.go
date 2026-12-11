// Package skills loads SKILL.md playbooks from the user and repository scopes
// and renders them into an agent prompt.
package skills

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// Skill is one playbook.
type Skill struct {
	Name        string
	Description string
	Version     string
	Tags        []string
	Body        string
	Path        string
	Files       []domain.SkillFile
}

// Parse reads a SKILL.md document. Frontmatter is optional but recommended.
func Parse(data []byte) (Skill, error) {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	skill := Skill{}
	body := text

	if strings.HasPrefix(text, "---\n") {
		rest := text[4:]
		if idx := strings.Index(rest, "\n---"); idx >= 0 {
			front := rest[:idx]
			body = rest[idx+4:]
			for _, line := range unfold(front) {
				key, value, ok := strings.Cut(line, ":")
				if !ok {
					continue
				}
				switch strings.ToLower(strings.TrimSpace(key)) {
				case "name":
					skill.Name = strings.Trim(strings.TrimSpace(value), `"'`)
				case "description":
					skill.Description = strings.Trim(strings.TrimSpace(value), `"'`)
				case "version":
					skill.Version = strings.Trim(strings.TrimSpace(value), `"'`)
				case "tags":
					raw := strings.TrimSpace(value)
					raw = strings.Trim(raw, "[]")
					for _, tag := range strings.Split(raw, ",") {
						if tag = strings.Trim(strings.TrimSpace(tag), `"'`); tag != "" {
							skill.Tags = append(skill.Tags, tag)
						}
					}
				}
			}
		}
	}
	skill.Body = strings.TrimSpace(body)
	if skill.Name == "" {
		return Skill{}, errors.New("skill: missing name")
	}
	return skill, nil
}

// unfold returns the top-level lines of a frontmatter, each with the
// indented lines below it joined on: many skills spread their description
// over several lines (description: >).
func unfold(front string) []string {
	var out []string
	for _, line := range strings.Split(front, "\n") {
		text := strings.TrimSpace(line)
		if text == "" {
			continue
		}
		if len(out) == 0 || !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") && !strings.HasPrefix(line, "- ") {
			out = append(out, text)
			continue
		}
		last := &out[len(out)-1]
		key, value, _ := strings.Cut(*last, ":")
		switch strings.TrimSpace(value) {
		case "", ">", ">-", ">+", "|", "|-", "|+":
			value = ""
		}
		*last = key + ": " + strings.TrimSpace(value+listSep(value, text)+strings.TrimPrefix(text, "- "))
	}
	return out
}

// listSep is what joins a folded line to the ones above: a comma for list
// items, a space for text.
func listSep(value, text string) string {
	switch {
	case value == "":
		return ""
	case strings.HasPrefix(text, "- "):
		return ", "
	}
	return " "
}

// Discover loads skills from the given directories, optionally filtered by
// name. Each skill is a directory containing SKILL.md. Duplicate names keep the
// first occurrence, so repository scopes win when listed first.
func Discover(dirs []string, names []string, maxBytes int) ([]Skill, error) {
	if maxBytes <= 0 {
		maxBytes = 32 * 1024
	}
	wanted := map[string]bool{}
	for _, n := range names {
		wanted[strings.ToLower(strings.TrimSpace(n))] = true
	}

	seen := map[string]bool{}
	var out []Skill
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		candidates := []string{dir}
		for _, entry := range entries {
			if entry.IsDir() {
				candidates = append(candidates, filepath.Join(dir, entry.Name()))
			}
		}
		for _, candidate := range candidates {
			path := filepath.Join(candidate, "SKILL.md")
			raw, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			skill, err := Parse(raw)
			if err != nil {
				continue
			}
			key := strings.ToLower(skill.Name)
			if len(wanted) > 0 && !wanted[key] {
				continue
			}
			if seen[key] {
				continue
			}
			if len(skill.Body) > maxBytes {
				skill.Body = skill.Body[:maxBytes] + "\n\n[truncated]"
			}
			skill.Path = path
			seen[key] = true
			out = append(out, skill)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Catalog renders skills as a list an agent reads on demand: one line per
// skill with its file, so the prompt stays short however many there are and
// the agent opens only the playbooks that fit the task.
func Catalog(items []Skill) string {
	if len(items) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("Skills you can use. Each is a playbook in a file: when one fits the task, read its file first and follow it; ignore the others. Paths a playbook mentions are relative to its file.\n")
	for _, s := range items {
		fmt.Fprintf(&b, "- %s", s.Name)
		if s.Description != "" {
			fmt.Fprintf(&b, ": %s", s.Description)
		}
		fmt.Fprintf(&b, "\n  file: %s\n", s.Path)
	}
	return b.String()
}

// Write saves skills as SKILL.md files under dir, one folder per skill, and
// returns them with their paths.
func Write(dir string, items []Skill) ([]Skill, error) {
	out := make([]Skill, 0, len(items))
	for _, s := range items {
		folder := filepath.Join(dir, safeName(s.Name))
		if err := os.MkdirAll(folder, 0o700); err != nil {
			return out, err
		}
		path := filepath.Join(folder, "SKILL.md")
		s.Description = strings.ReplaceAll(s.Description, "\n", " ")
		if err := os.WriteFile(path, []byte(Render(s)), 0o600); err != nil {
			return out, err
		}
		if err := WriteFiles(folder, s.Files); err != nil {
			return out, fmt.Errorf("skill %s: %w", s.Name, err)
		}
		s.Path = path
		out = append(out, s)
	}
	return out, nil
}

// WriteFiles saves what a skill brings beside its SKILL.md under folder.
func WriteFiles(folder string, files []domain.SkillFile) error {
	if err := domain.ValidateSkillFiles(files); err != nil {
		return err
	}
	for _, f := range files {
		path := filepath.Join(folder, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		mode := os.FileMode(0o600)
		if f.Executable {
			mode = 0o700
		}
		if err := os.WriteFile(path, f.Content, mode); err != nil {
			return err
		}
	}
	return nil
}

// safeName keeps a skill name usable as a folder name.
func safeName(name string) string {
	clean := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			return r
		}
		return '-'
	}, strings.TrimSpace(name))
	clean = strings.Trim(clean, ".")
	if clean == "" {
		clean = "skill"
	}
	return clean
}

// Render renders a skill as a SKILL.md document with frontmatter.
func Render(skill Skill) string {
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("name: " + skill.Name + "\n")
	if skill.Description != "" {
		b.WriteString("description: " + skill.Description + "\n")
	}
	if skill.Version != "" {
		b.WriteString("version: " + skill.Version + "\n")
	}
	if len(skill.Tags) > 0 {
		b.WriteString("tags: " + strings.Join(skill.Tags, ", ") + "\n")
	}
	b.WriteString("---\n\n")
	b.WriteString(skill.Body)
	b.WriteString("\n")
	return b.String()
}
