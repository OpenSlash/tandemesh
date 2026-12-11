package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// What a skill may bring beside its SKILL.md.
const (
	MaxSkillFiles = 500
	MaxSkillBytes = 20 << 20
)

// SkillFile is one file of a skill's folder. Path is relative to it, with
// forward slashes.
type SkillFile struct {
	Path       string `json:"path"`
	Size       int64  `json:"size"`
	Executable bool   `json:"executable,omitempty"`
	Checksum   string `json:"checksum,omitempty"`
	Content    []byte `json:"content,omitempty"`
}

// Sum sets the size and checksum from the content.
func (f *SkillFile) Sum() {
	f.Size = int64(len(f.Content))
	sum := sha256.Sum256(f.Content)
	f.Checksum = hex.EncodeToString(sum[:])
}

// SkillFilesChecksum identifies a set of files, or is "" for none.
func SkillFilesChecksum(files []SkillFile) string {
	if len(files) == 0 {
		return ""
	}
	lines := make([]string, 0, len(files))
	for _, f := range files {
		lines = append(lines, fmt.Sprintf("%s\x00%t\x00%s", f.Path, f.Executable, f.Checksum))
	}
	slices.Sort(lines)
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:])
}

// ValidateSkillFiles refuses files that would land outside the skill's
// folder or over its SKILL.md, and skills that are too big.
func ValidateSkillFiles(files []SkillFile) error {
	if len(files) > MaxSkillFiles {
		return fmt.Errorf("the skill has %d files, more than %d", len(files), MaxSkillFiles)
	}
	var total int64
	for _, f := range files {
		total += f.Size
		if f.Path != path.Clean(f.Path) || strings.Contains(f.Path, "\\") || !filepath.IsLocal(filepath.FromSlash(f.Path)) ||
			strings.EqualFold(f.Path, "SKILL.md") {
			return fmt.Errorf("the skill has a file with a bad path: %q", f.Path)
		}
	}
	if total > MaxSkillBytes {
		return errors.New("the skill's files are over 20 MB")
	}
	return nil
}
