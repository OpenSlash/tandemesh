//go:build windows

package pty

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	gopty "github.com/aymanbagabas/go-pty"
	"golang.org/x/sys/windows"
)

type winSession struct {
	p    gopty.Pty
	cmd  *gopty.Cmd
	once sync.Once
}

// Start launches command inside a Windows ConPTY.
func Start(command, cwd string, cols, rows uint16) (Session, error) {
	p, err := gopty.New()
	if err != nil {
		return nil, err
	}
	fields := strings.Fields(command)
	if len(fields) == 0 {
		fields = []string{"cmd.exe"}
	}
	exe := strings.Trim(fields[0], `"`)
	cmd := p.Command(exe, fields[1:]...)
	cmd.Dir = cwd
	cmd.Env = os.Environ()
	if err := cmd.Start(); err != nil {
		_ = p.Close()
		return nil, err
	}
	if cols > 0 && rows > 0 {
		_ = p.Resize(int(cols), int(rows))
	}
	return &winSession{p: p, cmd: cmd}, nil
}

func (s *winSession) Read(p []byte) (int, error)  { return s.p.Read(p) }
func (s *winSession) Write(p []byte) (int, error) { return s.p.Write(p) }
func (s *winSession) Pid() int                    { return s.cmd.Process.Pid }

// Busy tells whether the shell has started a program: Windows has no
// foreground process group, but a shell at its prompt has no children.
func (s *winSession) Busy() (bool, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false, err
	}
	defer windows.CloseHandle(snap) //nolint:errcheck // closing a snapshot handle
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	pid := uint32(s.cmd.Process.Pid)
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		if entry.ParentProcessID == pid {
			return true, nil
		}
	}
	return false, nil
}

func (s *winSession) Resize(cols, rows uint16) error {
	return s.p.Resize(int(cols), int(rows))
}

func (s *winSession) Wait() (int, error) {
	err := s.cmd.Wait()
	if state := s.cmd.ProcessState; state != nil {
		return state.ExitCode(), err
	}
	return 1, err
}

func (s *winSession) Close() error {
	s.once.Do(func() {
		if s.cmd.Process != nil {
			_ = exec.Command("taskkill", "/PID", strconv.Itoa(s.cmd.Process.Pid), "/T", "/F").Run()
		}
	})
	return nil
}
