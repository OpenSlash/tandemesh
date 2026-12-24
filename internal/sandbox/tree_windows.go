package sandbox

import (
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// OwnGroup makes cancelling cmd end all it started, and keeps it from opening
// a window.
func OwnGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.Cancel = func() error { return KillTree(cmd) }
}

// KillTree ends the command and its descendants. Those of the sandbox's own
// account end with the job the sandbox keeps them in.
func KillTree(cmd *exec.Cmd) error {
	killTree(uint32(cmd.Process.Pid))
	return cmd.Process.Kill()
}

// EndChildren ends all this process started, and what that started.
func EndChildren() {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return // they end with their pipes to this process
	}
	defer windows.CloseHandle(snapshot)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if entry.ParentProcessID == uint32(os.Getpid()) {
			killTree(entry.ProcessID)
		}
	}
}

func killTree(pid uint32) {
	kill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(int(pid)))
	kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	_ = kill.Run() // fails for one that already ended
}
