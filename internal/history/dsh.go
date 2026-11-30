package history

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
)

// ScanDSH discovers DeepSeek Harness ACP sessions. DSH stores each session as
// a zstd-compressed JSONL file under ~/.dsh/sessions/<cwd-key>/<session-id>.
func ScanDSH(home string, limit int) ([]Entry, error) {
	pattern := filepath.Join(home, ".dsh", "sessions", "*", "*", "session.v4.jsonl.zstd")
	paths, err := filepath.Glob(pattern)
	if err != nil {
		return nil, err
	}
	if limit > 0 && len(paths) > limit*2 {
		paths = paths[:limit*2]
	}
	entries := make([]Entry, 0, len(paths))
	for _, path := range paths {
		entry, err := readDSHEntry(path)
		if err != nil || entry.ID == "" {
			continue
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func readDSHEntry(path string) (Entry, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Entry{}, err
	}
	file, err := os.Open(path)
	if err != nil {
		return Entry{}, err
	}
	defer file.Close()
	reader, err := zstd.NewReader(file)
	if err != nil {
		return Entry{}, err
	}
	defer reader.Close()

	entry := Entry{Agent: "dsh", Path: path, UpdatedAt: info.ModTime().UTC()}
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		var line struct {
			Type      string         `json:"type"`
			ID        string         `json:"id"`
			Cwd       string         `json:"cwd"`
			CreatedAt float64        `json:"createdAt"`
			Data      map[string]any `json:"data"`
		}
		if json.Unmarshal(scanner.Bytes(), &line) != nil {
			continue
		}
		switch line.Type {
		case "session":
			entry.ID = line.ID
			entry.Cwd = line.Cwd
			if line.CreatedAt > 0 {
				entry.UpdatedAt = time.UnixMilli(int64(line.CreatedAt)).UTC()
			}
		case "session/title":
			if title := stringValue(line.Data["title"]); title != "" {
				entry.Title = title
			}
		case "user/message":
			entry.MessageCount++
			if entry.Title == "" {
				content, _ := line.Data["content"].([]any)
				text := dshContentText(content)
				if text != "" && !strings.HasPrefix(text, "<system-reminder>") {
					entry.Title = preview(text, 80)
				}
			}
		case "assistant/message":
			entry.MessageCount++
		}
	}
	if err := scanner.Err(); err != nil {
		return Entry{}, err
	}
	if entry.Title == "" {
		entry.Title = "DSH session " + short(entry.ID)
	}
	return entry, nil
}
