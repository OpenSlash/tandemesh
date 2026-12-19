package api

import (
	"slices"
	"strings"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func hasNativeBridge(id string) bool { return id == "codex" || id == "claude" }

// A CLI can work natively even when its separate ACP launcher is missing
// or broken. Keep the scheduling status ACP-only and derive this on read
// so older daemons don't need to re-register.
func directTransports(r domain.RuntimeStatus) []string {
	var modes []string
	if hasNativeBridge(r.ID) && r.CLI != "" {
		modes = append(modes, "native")
	}
	if r.Status == domain.RuntimeReady {
		modes = append(modes, "acp")
	}
	return modes
}

func describeDirect(m *domain.Machine) {
	for i, r := range m.RuntimeDetails {
		m.RuntimeDetails[i].DirectTransports = directTransports(r)
	}
}

// Legacy rows used substring matching. Keep that only for old bindings;
// a custom runtime named e.g. my-codex must use its own launcher today.
func legacyCommand(provider string) string {
	for _, command := range []string{"codex", "claude"} {
		if strings.Contains(provider, command) {
			return command
		}
	}
	return ""
}

func savedTransport(c *domain.Conversation) string {
	if c.Transport != "" {
		return c.Transport
	}
	if legacyCommand(c.Provider) != "" {
		return "native"
	}
	return "acp"
}

// An empty result rejects the request before creating a conversation.
// A supplied CLI history id cannot be silently moved to another protocol.
func resolveTransport(m *domain.Machine, provider, requested string, fromHistory bool) string {
	auto := requested == "" || requested == "auto"
	if auto && fromHistory && hasNativeBridge(provider) {
		requested, auto = "native", false
	}
	for _, r := range m.RuntimeDetails {
		if r.ID != provider {
			continue
		}
		modes := directTransports(r)
		if auto && len(modes) > 0 {
			return modes[0]
		}
		if slices.Contains(modes, requested) {
			return requested
		}
		return ""
	}
	// Old hosts without detailed detection still validate the launcher on start.
	if len(m.RuntimeDetails) == 0 {
		native := hasNativeBridge(provider)
		if native && (auto || requested == "native") {
			return "native"
		}
		if auto || requested == "acp" {
			return "acp"
		}
	}
	return ""
}

// Both create and resume use the binding, never current machine preference.
func conversationStart(c *domain.Conversation) domain.LiveStart {
	req := domain.LiveStart{
		HostID: c.HostID, ConversationID: c.ID, Name: c.Title,
		CWD: c.CWD, Thread: c.BackendSessionID, Transport: savedTransport(c),
	}
	if req.Transport == "native" {
		req.Command = legacyCommand(c.Provider)
	} else {
		req.Runtime = c.Provider
		if req.Runtime == "dsh" {
			req.Runtime = "deepseek"
		}
	}
	return req
}
