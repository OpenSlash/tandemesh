package dirlist

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

// Node is one entry of a folder in a session's file browser. Path is
// relative to the session's folder and uses forward slashes.
type Node struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Dir  bool   `json:"dir"`
	Size int64  `json:"size"`
}

// Folder is a folder's entries, folders first.
type Folder struct {
	Path      string `json:"path"`
	Entries   []Node `json:"entries"`
	Truncated bool   `json:"truncated,omitempty"`
}

// FileText is a file's text, cut at the read limit. A binary file has none;
// an image up to MaxImage carries its bytes and type instead.
type FileText struct {
	Path      string `json:"path"`
	Size      int64  `json:"size"`
	Binary    bool   `json:"binary,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
	Text      string `json:"text"`
	Mime      string `json:"mime,omitempty"`
	Data      []byte `json:"data,omitempty"`
}

const (
	// MaxEntries bounds one folder so a huge one cannot stall the reply.
	MaxEntries = 2000
	// MaxText is the most of a file returned for preview.
	MaxText = 512 << 10
	// MaxImage is the largest image returned whole for preview.
	MaxImage = 8 << 20
)

// images are the raster formats a browser shows in an img element. SVG is
// text and previews from its text.
var images = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif",
	".webp": "image/webp", ".avif": "image/avif", ".bmp": "image/bmp", ".ico": "image/x-icon",
}

// ErrOutside means the path leaves the session's folder, directly or
// through a link.
var ErrOutside = errors.New("path is outside the session folder")

// hiddenNodes are never shown: git's internals and Finder's litter.
var hiddenNodes = map[string]bool{".git": true, ".DS_Store": true}

// Browse lists the folder at rel under root.
func Browse(root, rel string) (Folder, error) {
	dir, rel, err := resolve(root, rel)
	if err != nil {
		return Folder{}, err
	}
	items, err := os.ReadDir(dir)
	if err != nil {
		return Folder{}, fmt.Errorf("read folder: %w", err)
	}
	out := Folder{Path: rel, Entries: []Node{}}
	for _, item := range items {
		if hiddenNodes[item.Name()] {
			continue
		}
		if len(out.Entries) == MaxEntries {
			out.Truncated = true
			break
		}
		node := Node{Name: item.Name(), Path: join(rel, item.Name())}
		// Stat follows links so a linked folder opens like one; a broken
		// link is listed as a file that cannot be read.
		if info, err := os.Stat(filepath.Join(dir, item.Name())); err == nil {
			node.Dir = info.IsDir()
			if !node.Dir {
				node.Size = info.Size()
			}
		}
		out.Entries = append(out.Entries, node)
	}
	sort.Slice(out.Entries, func(i, j int) bool {
		a, b := out.Entries[i], out.Entries[j]
		if a.Dir != b.Dir {
			return a.Dir
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return out, nil
}

// ReadText returns up to limit bytes of the file at rel under root.
func ReadText(root, rel string, limit int) (FileText, error) {
	path, rel, err := resolve(root, rel)
	if err != nil {
		return FileText{}, err
	}
	// Checked before opening: opening a named pipe waits for a writer.
	info, err := os.Stat(path)
	if err != nil {
		return FileText{}, fmt.Errorf("stat file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return FileText{}, errors.New("not a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return FileText{}, fmt.Errorf("open file: %w", err)
	}
	defer f.Close()
	if mime := images[strings.ToLower(filepath.Ext(path))]; mime != "" {
		out := FileText{Path: rel, Size: info.Size(), Binary: true, Mime: mime}
		if info.Size() > MaxImage {
			out.Truncated = true
			return out, nil
		}
		if out.Data, err = io.ReadAll(io.LimitReader(f, MaxImage)); err != nil {
			return FileText{}, fmt.Errorf("read image: %w", err)
		}
		return out, nil
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil {
		return FileText{}, fmt.Errorf("read file: %w", err)
	}
	out := FileText{Path: rel, Size: info.Size()}
	if len(data) > limit {
		out.Truncated = true
		data = data[:limit]
		// The cut may split a character; drop its first bytes.
		for i := 0; i < utf8.UTFMax && len(data) > 0 && !utf8.Valid(data); i++ {
			data = data[:len(data)-1]
		}
	}
	if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		out.Binary = true
		return out, nil
	}
	out.Text = string(data)
	return out, nil
}

// resolve turns rel into a path under root, refusing anything that leaves
// root, links included. It returns the real path and rel cleaned.
func resolve(root, rel string) (string, string, error) {
	if !filepath.IsAbs(root) {
		return "", "", ErrNotDir
	}
	base, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", "", ErrNotDir
	}
	if info, err := os.Stat(base); err != nil || !info.IsDir() {
		return "", "", ErrNotDir
	}
	clean := filepath.Clean(filepath.FromSlash(strings.TrimSpace(rel)))
	if clean == "." {
		return base, "", nil
	}
	if filepath.IsAbs(clean) || filepath.VolumeName(clean) != "" || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", "", ErrOutside
	}
	real, err := filepath.EvalSymlinks(filepath.Join(base, clean))
	if err != nil {
		return "", "", fmt.Errorf("find %s: %w", filepath.ToSlash(clean), os.ErrNotExist)
	}
	inside, err := filepath.Rel(base, real)
	if err != nil || inside == ".." || strings.HasPrefix(inside, ".."+string(filepath.Separator)) || filepath.IsAbs(inside) {
		return "", "", ErrOutside
	}
	return real, filepath.ToSlash(clean), nil
}

func join(rel, name string) string {
	if rel == "" {
		return name
	}
	return rel + "/" + name
}
