package history

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// ScanCodex reads Codex CLI rollout sessions from <home>/.codex/sessions, or
// where CODEX_HOME says, and keeps those `codex resume` offers: conversations
// someone wrote in.
func ScanCodex(home string, limit int) ([]Entry, error) {
	if limit <= 0 || limit > Limit {
		limit = 200
	}
	root := filepath.Join(codexDir(home), "sessions")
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
	Source  json.RawMessage `json:"source"`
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

// Rollouts up to codexWhole are read in full. A longer one, and they reach
// hundreds of megabytes, is read up to its first message and then from
// codexTail before its end, which hold all an entry shows.
const (
	codexWhole = 4 << 20
	codexTail  = 512 << 10
	codexLong  = 8 << 20
)

// eachLine calls handle with every line until it returns false, and returns
// the bytes read. Lines over codexLong are passed over, not an error: tool
// output can be that long in a session that is otherwise fine.
func eachLine(r io.Reader, handle func([]byte) bool) (int64, error) {
	reader := bufio.NewReaderSize(r, 64*1024)
	var (
		read int64
		line []byte
		long bool
	)
	for {
		part, err := reader.ReadSlice('\n')
		read += int64(len(part))
		if long = long || len(line)+len(part) > codexLong; long {
			line = line[:0]
		} else {
			line = append(line, part...)
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil && err != io.EOF {
			return read, err
		}
		if len(line) > 0 && !handle(line) {
			return read, nil
		}
		if err == io.EOF {
			return read, nil
		}
		line, long = line[:0], false
	}
}

// parseCodexFile returns a zero entry for a rollout that is no conversation of
// the user's: a sub-agent's, a scripted one, or one nobody wrote in.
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
	p := codexParser{entry: Entry{Agent: "codex", Path: path, UpdatedAt: info.ModTime()}}
	whole := info.Size() <= codexWhole
	read, err := eachLine(file, func(line []byte) bool {
		p.line(line)
		return !p.hidden && (whole || p.entry.Title == "")
	})
	if err != nil {
		return Entry{}, err
	}
	if !whole && !p.hidden && read < info.Size() {
		// A line cut by the jump does not decode, so it is passed over.
		if _, err := file.Seek(max(read, info.Size()-codexTail), io.SeekStart); err != nil {
			return Entry{}, err
		}
		if _, err := eachLine(file, func(line []byte) bool { p.line(line); return true }); err != nil {
			return Entry{}, err
		}
	}
	entry := p.entry
	if p.hidden || !p.asked {
		return Entry{}, nil
	}
	if entry.ID == "" {
		entry.ID = strings.TrimSuffix(filepath.Base(path), ".jsonl")
	}
	if entry.Title == "" {
		entry.Title = "Codex session " + short(entry.ID)
	}
	return entry, nil
}

type codexParser struct {
	entry  Entry
	asked  bool // someone wrote in it
	hidden bool // Codex does not offer it for resuming
}

func (p *codexParser) note(text string) {
	candidate := codexTitleCandidate(text)
	if candidate == "" {
		return
	}
	p.asked = true
	if p.entry.Title == "" {
		p.entry.Title = preview(candidate, 80)
	}
	p.entry.Preview = preview(candidate, 300)
}

func (p *codexParser) line(raw []byte) {
	if codexLineSkippable(raw) {
		return
	}
	var line codexLine
	if json.Unmarshal(raw, &line) != nil || len(line.Payload) == 0 {
		return
	}
	entry := &p.entry
	if line.Timestamp != "" {
		if parsed, err := time.Parse(time.RFC3339Nano, line.Timestamp); err == nil && parsed.After(entry.UpdatedAt) {
			entry.UpdatedAt = parsed
		}
	}
	var payload codexPayload
	if json.Unmarshal(line.Payload, &payload) != nil {
		return
	}
	switch line.Type {
	case "session_meta":
		// A fork repeats its parent's meta after its own.
		if entry.ID == "" {
			entry.ID = strings.TrimSpace(payload.ID)
			p.hidden = codexSourceHidden(payload.Source)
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
			return
		}
		var content any
		if json.Unmarshal(payload.Content, &content) != nil {
			return
		}
		text := codexContentText(content)
		if text == "" {
			return
		}
		entry.MessageCount++
		p.note(text)
	case "event_msg":
		if payload.Type != "user_message" {
			return
		}
		p.asked = true // also when it was only a picture
		if text := strings.TrimSpace(payload.Message); text != "" {
			p.note(text)
		}
	}
}

// codexSourceHidden reports whether Codex leaves sessions of this source out
// of its resume list. The source is a name, or an object for the kinds that
// carry details, such as {"subagent": …}. Old rollouts have none.
func codexSourceHidden(raw json.RawMessage) bool {
	var name string
	if json.Unmarshal(raw, &name) == nil {
		return name == "exec" || name == "mcp"
	}
	var detailed map[string]json.RawMessage
	if json.Unmarshal(raw, &detailed) != nil {
		return false
	}
	return detailed["subagent"] != nil || detailed["internal"] != nil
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
