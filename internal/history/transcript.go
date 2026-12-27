package history

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
)

// TranscriptMessage is a provider-native message reconstructed from rollout
// files. It is intentionally minimal: role + text, no broker metadata.
type TranscriptMessage struct {
	Role string `json:"role"`
	Text string `json:"text"`
	At   string `json:"at,omitempty"`
}

// TranscriptForSession reads a provider-native transcript by session id. It is
// used for read-only display while another CLI process owns the session.
func TranscriptForSession(home, agent, sessionID string, limit int) ([]TranscriptMessage, error) {
	if strings.EqualFold(agent, "dsh") || strings.EqualFold(agent, "deepseek") {
		if path := dshTranscriptPath(home, sessionID); path != "" {
			return readDSHTranscript(path, limit)
		}
	}
	// Claude and Codex name their files after the session, so a scan cannot
	// find what the name does not, and scanning every session on the host
	// took minutes on large histories.
	if path, known := sessionFile(home, agent, sessionID); known {
		if path == "" {
			return nil, nil
		}
		return readTranscript(agent, path, limit)
	}
	entries, err := Scan(home, 500)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.ID != sessionID {
			continue
		}
		if agent != "" && !strings.EqualFold(entry.Agent, agent) {
			continue
		}
		if entry.Path == "" {
			continue
		}
		return readTranscript(entry.Agent, entry.Path, limit)
	}
	return nil, nil
}

// sessionFile reports whether agent stores sessions by name and, if so, the
// file for sessionID.
func sessionFile(home, agent, sessionID string) (string, bool) {
	var pattern string
	switch strings.ToLower(agent) {
	case "claude":
		pattern = filepath.Join(claudeDir(home), "projects", "*", sessionID+".jsonl")
	case "codex":
		pattern = filepath.Join(codexDir(home), "sessions", "*", "*", "*", "rollout-*-"+sessionID+".jsonl")
	default:
		return "", false
	}
	if sessionID == "" || strings.ContainsAny(sessionID, `/\*?[`) {
		return "", true
	}
	matches, _ := filepath.Glob(pattern)
	if len(matches) == 0 {
		return "", true
	}
	return matches[0], true
}

func readTranscript(agent, path string, limit int) ([]TranscriptMessage, error) {
	switch strings.ToLower(agent) {
	case "codex":
		return readCodexTranscript(path, limit)
	case "dsh", "deepseek", "acp":
		return readDSHTranscript(path, limit)
	default:
		return readClaudeTranscript(path, limit)
	}
}

func dshTranscriptPath(home, sessionID string) string {
	if strings.TrimSpace(sessionID) == "" {
		return ""
	}
	matches, _ := filepath.Glob(filepath.Join(home, ".dsh", "sessions", "*", sessionID, "session.v4.jsonl.zstd"))
	if len(matches) == 0 {
		return ""
	}
	return matches[0]
}

func readDSHTranscript(path string, limit int) ([]TranscriptMessage, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	reader, err := zstd.NewReader(file)
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	messages := make([]TranscriptMessage, 0, 64)
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		var line struct {
			Type string         `json:"type"`
			Data map[string]any `json:"data"`
		}
		if json.Unmarshal(scanner.Bytes(), &line) != nil {
			continue
		}
		switch line.Type {
		case "user/message":
			content, _ := line.Data["content"].([]any)
			text := dshContentText(content)
			if text == "" || strings.HasPrefix(text, "<system-reminder>") {
				continue
			}
			messages = append(messages, TranscriptMessage{Role: "user", Text: text})
		case "assistant/message":
			message, _ := line.Data["message"].(map[string]any)
			content, _ := message["content"].([]any)
			text := dshContentText(content)
			if text != "" {
				messages = append(messages, TranscriptMessage{Role: "assistant", Text: text})
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return lastMessages(messages, limit), nil
}

func dshContentText(content []any) string {
	var out strings.Builder
	for _, raw := range content {
		block, _ := raw.(map[string]any)
		if stringValue(block["type"]) != "text" {
			continue
		}
		if text := stringValue(block["text"]); text != "" {
			if out.Len() > 0 {
				out.WriteString("\n")
			}
			out.WriteString(text)
		}
	}
	return strings.TrimSpace(out.String())
}

// codexTranscriptTail is how much of a rollout's end is read first. Long sessions run to
// hundreds of megabytes, of which a client shows only the last messages.
const codexTranscriptTail = 8 << 20

func readCodexTranscript(path string, limit int) ([]TranscriptMessage, error) {
	messages, _, err := readCodexTail(path, limit)
	return messages, err
}

// codexQuiet is how long a turn may write nothing and still count as running.
// A terminal that was killed never records the end of its turn.
const codexQuiet = 10 * time.Minute

// CodexWorking reports whether a Codex session is in the middle of a turn, as
// far as its own record tells.
func CodexWorking(home, sessionID string) bool {
	path := TranscriptPath(home, sessionID)
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	if err != nil || time.Since(info.ModTime()) > codexQuiet {
		return false
	}
	_, working, err := readCodexTail(path, 1)
	return err == nil && working
}

func readCodexTail(path string, limit int) ([]TranscriptMessage, bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, false, err
	}
	for tail := int64(codexTranscriptTail); ; tail *= 4 {
		start := max(info.Size()-tail, 0)
		messages, working, err := codexMessages(io.NewSectionReader(file, start, info.Size()-start), start > 0)
		if err != nil {
			return nil, false, err
		}
		if start == 0 || limit > 0 && len(messages) >= limit {
			return lastMessages(messages, limit), working, nil
		}
	}
}

// codexMessages reads the messages of a rollout, or of its end when partial,
// where the first line is likely cut. It also reports whether the last turn
// is still open; a part without any turn mark lies inside one.
func codexMessages(r io.Reader, partial bool) ([]TranscriptMessage, bool, error) {
	working := partial
	messages := make([]TranscriptMessage, 0, 64)
	_, err := eachLine(r, func(raw []byte) bool {
		if partial {
			partial = false
			return true
		}
		mark := bytes.Contains(raw, []byte(`"task_`)) || bytes.Contains(raw, []byte(`"turn_aborted"`))
		if !mark && !bytes.Contains(raw, []byte(`"response_item"`)) {
			return true
		}
		var line struct {
			Type    string `json:"type"`
			At      string `json:"timestamp"`
			Payload struct {
				Type    string `json:"type"`
				Role    string `json:"role"`
				Content any    `json:"content"`
			} `json:"payload"`
		}
		if json.Unmarshal(raw, &line) != nil {
			return true
		}
		if line.Type == "event_msg" {
			switch line.Payload.Type {
			case "task_started":
				working = true
			case "task_complete", "turn_aborted":
				working = false
			}
			return true
		}
		if line.Type != "response_item" || line.Payload.Type != "message" {
			return true
		}
		role := strings.ToLower(line.Payload.Role)
		if role != "user" && role != "assistant" {
			return true
		}
		text := codexTranscriptText(line.Payload.Content)
		if text == "" || codexSkippable(text) {
			return true
		}
		if role == "user" {
			text = codexUserText(text)
		}
		messages = append(messages, TranscriptMessage{Role: role, Text: text, At: line.At})
		return true
	})
	return messages, working, err
}

func codexTranscriptText(content any) string {
	blocks, _ := content.([]any)
	var out strings.Builder
	for _, raw := range blocks {
		block, _ := raw.(map[string]any)
		switch stringValue(block["type"]) {
		case "input_text", "output_text", "text":
			if text := stringValue(block["text"]); text != "" {
				if out.Len() > 0 {
					out.WriteString("\n")
				}
				out.WriteString(text)
			}
		}
	}
	return strings.TrimSpace(out.String())
}

func codexSkippable(text string) bool {
	trimmed := strings.TrimSpace(text)
	for _, prefix := range []string{"<environment_context>", "<user_instructions>", "<permissions instructions>", "<skills_instructions>", "# AGENTS.md"} {
		if strings.HasPrefix(trimmed, prefix) {
			return true
		}
	}
	return false
}

func codexUserText(text string) string {
	trimmed := strings.TrimSpace(text)
	if strings.HasPrefix(trimmed, "<environment_context>") {
		return ""
	}
	return trimmed
}

// Claude transcripts are JSONL with a top-level "type" and optional message
// object. We keep this best-effort; Codex is the primary observer path.
func readClaudeTranscript(path string, limit int) ([]TranscriptMessage, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	messages := make([]TranscriptMessage, 0, 64)
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		var line struct {
			Type    string         `json:"type"`
			At      string         `json:"timestamp"`
			Message map[string]any `json:"message"`
		}
		if json.Unmarshal(scanner.Bytes(), &line) != nil {
			continue
		}
		role := strings.ToLower(stringValue(line.Message["role"]))
		if role != "user" && role != "assistant" {
			continue
		}
		text := claudeContentText(line.Message["content"])
		if text == "" {
			continue
		}
		messages = append(messages, TranscriptMessage{Role: role, Text: text, At: line.At})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return lastMessages(messages, limit), nil
}

func claudeContentText(content any) string {
	switch value := content.(type) {
	case string:
		return strings.TrimSpace(value)
	case []any:
		var out strings.Builder
		for _, raw := range value {
			block, _ := raw.(map[string]any)
			if stringValue(block["type"]) == "text" {
				if text := stringValue(block["text"]); text != "" {
					if out.Len() > 0 {
						out.WriteString("\n")
					}
					out.WriteString(text)
				}
			}
		}
		return strings.TrimSpace(out.String())
	}
	return ""
}

func lastMessages(values []TranscriptMessage, limit int) []TranscriptMessage {
	if limit > 0 && len(values) > limit {
		return values[len(values)-limit:]
	}
	return values
}

// TranscriptPath is exposed for tests and adapters that need the rollout file.
func TranscriptPath(home, sessionID string) string {
	matches, _ := filepath.Glob(filepath.Join(codexDir(home), "sessions", "*", "*", "*", "rollout-*"+sessionID+"*.jsonl"))
	if len(matches) == 0 {
		return ""
	}
	return matches[0]
}
