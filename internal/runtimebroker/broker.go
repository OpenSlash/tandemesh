// Package runtimebroker defines the runtime capability model used by the
// Tandemesh execution broker.
//
// The broker itself always enforces a single writer per conversation. Provider
// runtimes differ in how they resume a session and whether they expose an
// explicit writer lock:
//
//   - Codex uses app-server threads and rejects a second writer.
//   - Claude resumes by session id and has no explicit provider lock.
//   - ACP agents use session/load and their locking depends on the agent.
//
// Adapters describe those differences here instead of scattering runtime
// checks across the API and live host.
package runtimebroker

import "strings"

// ResumeMode describes how an adapter resumes a provider-native session.
type ResumeMode string

const (
	ResumeThread  ResumeMode = "thread"   // Codex app-server thread/resume
	ResumeSession ResumeMode = "session"  // Claude --resume <session-id>
	ResumeACPLoad ResumeMode = "acp_load" // ACP session/load
)

// Capabilities is the runtime contract consumed by the broker and clients.
type Capabilities struct {
	ResumeMode                ResumeMode `json:"resumeMode"`
	ProviderWriterLock        bool       `json:"providerWriterLock"`
	SupportsObserver          bool       `json:"supportsObserver"`
	SupportsTakeover          bool       `json:"supportsTakeover"`
	SupportsNativePermissions bool       `json:"supportsNativePermissions"`
}

// OwnerKind identifies who currently writes a provider-native session.
type OwnerKind string

const (
	OwnerUnknown    OwnerKind = "unknown"
	OwnerTandemesh  OwnerKind = "tandemesh"
	OwnerTerminal   OwnerKind = "terminal"
	OwnerOtherAgent OwnerKind = "other"
)

// Owner is the result of adapter ownership detection.
type Owner struct {
	Kind   OwnerKind `json:"kind"`
	PID    int       `json:"pid,omitempty"`
	Detail string    `json:"detail,omitempty"`
}

// NativeProcess is a provider CLI process that may own a session.
type NativeProcess struct {
	PID     int    `json:"pid"`
	Command string `json:"command"`
	Kind    string `json:"kind"`
}

// ScanNative lists running provider processes for explicit takeover.
func ScanNative(runtimeID string) []NativeProcess {
	needle := strings.ToLower(strings.TrimSpace(runtimeID))
	if needle == "" {
		return nil
	}
	items := make([]NativeProcess, 0, 8)
	for _, process := range scanProcesses() {
		command := strings.ToLower(process.Command)
		if !strings.Contains(command, needle) {
			continue
		}
		kind := "tui"
		if strings.Contains(command, "app-server") || strings.Contains(command, "acp") {
			kind = "server"
		}
		items = append(items, NativeProcess{PID: process.PID, Command: process.Command, Kind: kind})
	}
	return items
}

// KillNative closes a provider CLI process tree after an explicit takeover
// request. The caller must confirm the destructive action with the user.
func KillNative(pid int) error {
	if pid <= 0 {
		return nil
	}
	return killNativeProcess(pid)
}

// Binding identifies one durable conversation session.
type Binding struct {
	ConversationID string
	RuntimeID      string
	BackendSession string
	CWD            string
	HostID         string
}

// Adapter describes one provider runtime.
type Adapter interface {
	Kind() string
	Capabilities() Capabilities
	DetectOwner(binding Binding, startupOutput string) Owner
}

var scanProcesses = scanProviderProcesses

type codexAdapter struct{}

func (codexAdapter) Kind() string { return "codex" }
func (codexAdapter) Capabilities() Capabilities {
	return Capabilities{
		ResumeMode:                ResumeThread,
		ProviderWriterLock:        true,
		SupportsObserver:          true,
		SupportsTakeover:          true,
		SupportsNativePermissions: true,
	}
}

func (codexAdapter) DetectOwner(_ Binding, startupOutput string) Owner {
	if strings.Contains(strings.ToLower(startupOutput), "already has an active writer") {
		return Owner{Kind: OwnerTerminal, Detail: "thread already has an active writer"}
	}
	return Owner{Kind: OwnerUnknown}
}

type claudeAdapter struct{}

func (claudeAdapter) Kind() string { return "claude" }
func (claudeAdapter) Capabilities() Capabilities {
	return Capabilities{
		ResumeMode:                ResumeSession,
		ProviderWriterLock:        false,
		SupportsObserver:          true,
		SupportsTakeover:          true,
		SupportsNativePermissions: false,
	}
}

func (claudeAdapter) DetectOwner(binding Binding, _ string) Owner {
	if strings.TrimSpace(binding.BackendSession) == "" {
		return Owner{Kind: OwnerUnknown}
	}
	for _, process := range scanProcesses() {
		command := strings.ToLower(process.Command)
		if !strings.Contains(command, "claude") {
			continue
		}
		if strings.Contains(command, strings.ToLower(binding.BackendSession)) {
			return Owner{Kind: OwnerTerminal, PID: process.PID, Detail: "claude process holds the session"}
		}
	}
	return Owner{Kind: OwnerUnknown}
}

type acpAdapter struct{}

func (acpAdapter) Kind() string { return "acp" }
func (acpAdapter) Capabilities() Capabilities {
	return Capabilities{
		ResumeMode:                ResumeACPLoad,
		ProviderWriterLock:        false,
		SupportsObserver:          true,
		SupportsTakeover:          true,
		SupportsNativePermissions: true,
	}
}

func (acpAdapter) DetectOwner(Binding, string) Owner { return Owner{Kind: OwnerUnknown} }

// Registry resolves an adapter by runtime id.
type Registry struct {
	adapters map[string]Adapter
}

// NewRegistry returns the default runtime registry.
func NewRegistry() *Registry {
	return &Registry{adapters: map[string]Adapter{
		"codex":  codexAdapter{},
		"claude": claudeAdapter{},
		"acp":    acpAdapter{},
		"dsh":    acpAdapter{},
	}}
}

// For resolves a runtime id, including provider ids such as "codex-cli".
func (r *Registry) For(runtimeID string) Adapter {
	id := strings.ToLower(strings.TrimSpace(runtimeID))
	for key, adapter := range r.adapters {
		if strings.Contains(id, key) {
			return adapter
		}
	}
	return acpAdapter{}
}
