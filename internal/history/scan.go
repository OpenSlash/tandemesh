package history

import (
	"os"
	"path/filepath"
	"sort"
)

// Limit is how many sessions one machine's index holds. A folder's history is
// picked out of the index, so it has to reach back past the busiest folders.
const Limit = 1000

// cliDir is where a CLI keeps its files: under home, unless setting moves it.
func cliDir(home, setting, name string) string {
	if dir := os.Getenv(setting); dir != "" {
		return dir
	}
	return filepath.Join(home, name)
}

func claudeDir(home string) string { return cliDir(home, "CLAUDE_CONFIG_DIR", ".claude") }
func codexDir(home string) string  { return cliDir(home, "CODEX_HOME", ".codex") }

// Scan discovers all supported agent CLI sessions on this host.
func Scan(home string, limit int) ([]Entry, error) {
	claude, err := ScanClaude(home, limit)
	if err != nil {
		return nil, err
	}
	codex, err := ScanCodex(home, limit)
	if err != nil {
		return nil, err
	}
	opencode, err := ScanOpenCode(home, limit)
	if err != nil {
		return nil, err
	}
	gemini, err := ScanGemini(home, limit)
	if err != nil {
		return nil, err
	}
	cursor, err := ScanCursor(home, limit)
	if err != nil {
		return nil, err
	}
	cursorIDE, err := ScanCursorIDE(home, limit)
	if err != nil {
		return nil, err
	}
	dsh, err := ScanDSH(home, limit)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(claude)+len(codex)+len(opencode)+len(gemini)+len(cursor)+len(cursorIDE)+len(dsh))
	out := make([]Entry, 0, len(claude)+len(codex)+len(opencode)+len(gemini)+len(cursor)+len(cursorIDE)+len(dsh))
	for _, entry := range append(append(append(append(append(append(claude, codex...), opencode...), gemini...), cursor...), cursorIDE...), dsh...) {
		key := entry.Agent + ":" + entry.ID
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, entry)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
