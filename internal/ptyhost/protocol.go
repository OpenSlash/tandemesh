// Package ptyhost keeps terminal shells alive across agentd restarts.
//
// A host is agentd run as "tandemesh-agentd pty-host": it owns the
// shells' pseudo terminals and a buffer of each one's recent output, and
// talks to agentd over a local socket only the same user can open. agentd
// keeps everything else (the plane link, program status, history), so the
// host stays small and rarely changes. See ADR 0008.
package ptyhost

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Protocol is the host protocol's major version. A host and an agentd
// with different majors do not talk; a host is never replaced while it
// has shells, so bumping this ends shells on upgrade.
const Protocol = 1

// maxFrame bounds one frame, so a broken peer cannot make the other
// allocate without limit.
const maxFrame = 4 << 20

// Frame is one message either way. Type says which fields matter.
//
// From agentd: hello, list, open, attach, input, resize, close,
// closeIfIdle, shutdown. From the host: hello, shells, output, exited,
// idle, error.
type Frame struct {
	Type     string `json:"type"`
	Protocol int    `json:"protocol,omitempty"`
	Version  string `json:"version,omitempty"`
	ID       string `json:"id,omitempty"`
	Command  string `json:"command,omitempty"`
	Cwd      string `json:"cwd,omitempty"`
	Cols     int    `json:"cols,omitempty"`
	Rows     int    `json:"rows,omitempty"`
	// Offset is where Data starts in the shell's output since it started;
	// for attach, where agentd wants it to resume.
	Offset int64  `json:"offset,omitempty"`
	Data   []byte `json:"data,omitempty"`
	// Truncated: output between the requested offset and Offset is gone
	// from the buffer.
	Truncated bool    `json:"truncated,omitempty"`
	Code      *int    `json:"code,omitempty"`
	Closed    bool    `json:"closed,omitempty"`
	Shells    []Shell `json:"shells,omitempty"`
	Error     string  `json:"error,omitempty"`
}

// Shell describes one shell the host holds.
type Shell struct {
	ID     string `json:"id"`
	Exited bool   `json:"exited,omitempty"`
	Code   int    `json:"code,omitempty"`
	// End is the offset after its last output byte.
	End int64 `json:"end"`
	// Pid is the shell's process; 0 from a host too old to say.
	Pid int `json:"pid,omitempty"`
	// Busy: a program runs in it. Absent when that could not be told.
	Busy *bool `json:"busy,omitempty"`
}

// ErrNoHost means nothing listens on the socket.
var ErrNoHost = errors.New("no terminal host is running")

func writeFrame(w io.Writer, f Frame) error {
	raw, err := json.Marshal(f)
	if err != nil {
		return err
	}
	if len(raw) > maxFrame {
		return fmt.Errorf("frame of %d bytes is too large", len(raw))
	}
	var head [4]byte
	binary.BigEndian.PutUint32(head[:], uint32(len(raw)))
	if _, err := w.Write(append(head[:], raw...)); err != nil {
		return err
	}
	return nil
}

func readFrame(r io.Reader) (Frame, error) {
	var head [4]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return Frame{}, err
	}
	n := binary.BigEndian.Uint32(head[:])
	if n > maxFrame {
		return Frame{}, fmt.Errorf("frame of %d bytes is too large", n)
	}
	raw := make([]byte, n)
	if _, err := io.ReadFull(r, raw); err != nil {
		return Frame{}, err
	}
	var f Frame
	if err := json.Unmarshal(raw, &f); err != nil {
		return Frame{}, fmt.Errorf("decode frame: %w", err)
	}
	return f, nil
}
