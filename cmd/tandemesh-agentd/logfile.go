package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// maxLogBytes caps the log file; at start a larger one becomes .1.
const maxLogBytes = 10 << 20

// openLogFile appends to the agentd log, keeping one older generation.
func openLogFile(path string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	if info, err := os.Stat(path); err == nil && info.Size() > maxLogBytes {
		_ = os.Rename(path, path+".1") // losing old lines beats an unbounded file
	}
	return os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
}

// windowsLogFile is where the Windows installer has agentd log, since a
// logon task shows no console worth keeping.
func windowsLogFile() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Tandemesh", "agentd.log")
}

// followFile prints the last lines of a file and then what is appended,
// until stop is closed: tail -F for systems without tail.
func followFile(path string, lines int, out io.Writer, stop <-chan struct{}) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	parts := strings.SplitAfter(string(data), "\n")
	if len(parts) > lines+1 {
		parts = parts[len(parts)-lines-1:]
	}
	_, _ = io.WriteString(out, strings.Join(parts, ""))
	offset := int64(len(data))
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return nil
		case <-ticker.C:
		}
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		if info.Size() < offset {
			offset = 0 // rotated at agentd's start
		}
		if info.Size() == offset {
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		var buf bytes.Buffer
		_, _ = f.Seek(offset, io.SeekStart)
		n, _ := io.Copy(&buf, f)
		f.Close()
		offset += n
		_, _ = out.Write(buf.Bytes())
	}
}
