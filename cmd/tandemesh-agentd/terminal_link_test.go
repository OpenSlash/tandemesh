package main

import "testing"

func TestTerminalSocketURL(t *testing.T) {
	for plane, want := range map[string]string{
		"http://127.0.0.1:8080":      "ws://127.0.0.1:8080/api/v1/agentd/terminals/term_1/ws",
		"https://plane.example.com/": "wss://plane.example.com/api/v1/agentd/terminals/term_1/ws",
	} {
		if got := terminalSocketURL(plane, "term_1"); got != want {
			t.Errorf("terminalSocketURL(%q) = %q, want %q", plane, got, want)
		}
	}
}
