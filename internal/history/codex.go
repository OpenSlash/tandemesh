package history

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// ScanCodex reads Codex CLI rollout sessions from <home>/.codex/sessions.
func ScanCodex(home string, limit int) ([]Entry, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	root := filepath.Join(home, ".codex", "sessions")
	if _, err := os.Stat(root); os.IsNotExist(err) {
		return []Entry{}, nil
	}
	type rollout struct {
		path     string
		modified time.Time
	}
	var files []rollout
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".jsonl") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		files = append(files, rollout{path, info.ModTime()})
		return nil
	})
	if err != nil {
		return nil, err
	}
	// Rollouts run to gigabytes in total. Codex appends to a rollout as the
	// session goes on, so its modification time orders sessions without
	// reading them; only the newest are parsed.
	sort.SliceStable(files, func(i, j int) bool { return files[i].modified.After(files[j].modified) })
	out := make([]Entry, 0, min(limit, len(files)))
	for _, file := range files {
		if len(out) == limit {
			break
		}
		entry, err := cachedCodexFile(file.path)
		if err != nil || entry.ID == "" {
			continue
		}
		out = append(out, entry)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out, nil
}

// Agentd and the plane rescan every few minutes; a rollout that has not
// changed since the last scan keeps its entry.
var codexCache = struct {
	sync.Mutex
	entries map[string]codexCached
}{entries: map[string]codexCached{}}

type codexCached struct {
	size     int64
	modified time.Time
	entry    Entry
}

func cachedCodexFile(path string) (Entry, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Entry{}, err
	}
	codexCache.Lock()
	cached, ok := codexCache.entries[path]
	codexCache.Unlock()
	if ok && cached.size == info.Size() && cached.modified.Equal(info.ModTime()) {
		return cached.entry, nil
	}
	entry, err := parseCodexFile(path)
	if err != nil {
		return Entry{}, err
	}
	codexCache.Lock()
	codexCache.entries[path] = codexCached{info.Size(), info.ModTime(), entry}
	codexCache.Unlock()
	return entry, nil
}

type codexLine struct {
	Timestamp string          `json:"timestamp"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
}

type codexPayload struct {
	ID      string          `json:"id"`
	Cwd     string          `json:"cwd"`
	Model   string          `json:"model"`
	Type    string          `json:"type"`
	Role    string          `json:"role"`
	Message string          `json:"message"`
	Content json.RawMessage `json:"content"`
	Git     struct {
		Branch string `json:"branch"`
	} `json:"git"`
}

// codexLineSkippable reports whether a line cannot change the index entry. Tool
// output and model replies make up most of a rollout, so they are recognised
// without decoding; a line this cannot place is decoded.
func codexLineSkippable(line []byte) bool {
	head := line[:min(len(line), 120)]
	switch {
	case bytes.Contains(head, []byte(`"type":"session_meta"`)), bytes.Contains(head, []byte(`"type":"turn_context"`)):
		return false
	case bytes.Contains(head, []byte(`"type":"response_item"`)):
		return !bytes.Contains(line, []byte(`"role":"user"`)) && !bytes.Contains(line, []byte(`"role": "user"`))
	case bytes.Contains(head, []byte(`"type":"event_msg"`)):
		return !bytes.Contains(line, []byte(`"type":"user_message"`)) && !bytes.Contains(line, []byte(`"type": "user_message"`))
	case bytes.Contains(head, []byte(`"type":"`)):
		return true
	}
	return false
}

func parseCodexFile(path string) (Entry, error) {
	file, err := os.Open(path)
	if err != nil {
		return Entry{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return Entry{}, err
	}
	entry := Entry{Agent: "codex", Path: path, UpdatedAt: info.ModTime()}
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)
	note := func(text string) {
		candidate := codexTitleCandidate(text)
		if candidate == "" {
			return
		}
		if entry.Title == "" {
			entry.Title = preview(candidate, 80)
		}
		entry.Preview = preview(candidate, 300)
	}
	for scanner.Scan() {
		if codexLineSkippable(scanner.Bytes()) {
			continue
		}
		var line codexLine
		if json.Unmarshal(scanner.Bytes(), &line) != nil || len(line.Payload) == 0 {
			continue
		}
		if line.Timestamp != "" {
			if parsed, err := time.Parse(time.RFC3339Nano, line.Timestamp); err == nil && parsed.After(entry.UpdatedAt) {
				entry.UpdatedAt = parsed
			}
		}
		var payload codexPayload
		if json.Unmarshal(line.Payload, &payload) != nil {
			continue
		}
		switch line.Type {
		case "session_meta":
			if entry.ID == "" {
				entry.ID = strings.TrimSpace(payload.ID)
			}
			if cwd := strings.TrimSpace(payload.Cwd); cwd != "" {
				entry.Cwd = cwd
			}
			if model := strings.TrimSpace(payload.Model); model != "" {
				entry.Model = model
			}
			if branch := strings.TrimSpace(payload.Git.Branch); branch != "" {
				entry.Branch = branch
			}
		case "turn_context":
			if cwd := strings.TrimSpace(payload.Cwd); cwd != "" {
				entry.Cwd = cwd
			}
			if model := strings.TrimSpace(payload.Model); model != "" {
				entry.Model = model
			}
		case "response_item":
			if payload.Type != "message" || payload.Role != "user" {
				continue
			}
			var content any
			if json.Unmarshal(payload.Content, &content) != nil {
				continue
			}
			text := codexContentText(content)
			if text == "" {
				continue
			}
			entry.MessageCount++
			note(text)
		case "event_msg":
			if payload.Type != "user_message" {
				continue
			}
			if text := strings.TrimSpace(payload.Message); text != "" {
				note(text)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return Entry{}, err
	}
	if entry.ID == "" {
		entry.ID = strings.TrimSuffix(filepath.Base(path), ".jsonl")
	}
	if entry.Title == "" {
		entry.Title = "Codex session " + short(entry.ID)
	}
	return entry, nil
}

func codexTitleCandidate(text string) string {
	trimmed := strings.TrimSpace(text)
	for _, prefix := range []string{"<environment_context>", "<user_instructions>", "<permissions instructions>", "# AGENTS.md"} {
		if strings.HasPrefix(trimmed, prefix) {
			return ""
		}
	}
	return trimmed
}

func codexContentText(content any) string {
	blocks, _ := content.([]any)
	for _, raw := range blocks {
		block, _ := raw.(map[string]any)
		kind := stringValue(block["type"])
		if kind != "input_text" && kind != "text" {
			continue
		}
		if text := stringValue(block["text"]); strings.TrimSpace(text) != "" {
			return strings.TrimSpace(text)
		}
	}
	return ""
}

func stringValue(v any) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}
