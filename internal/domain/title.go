package domain

import "strings"

// DefaultSessionTitle names a session opened without a title until its first
// message names it.
const DefaultSessionTitle = "Agent session"

// TitleFromPrompt is a prompt's first line, cut to a list row's length: the
// name of a chat opened without one.
func TitleFromPrompt(prompt string) string {
	line := strings.TrimSpace(prompt)
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = strings.TrimSpace(line[:i])
	}
	const max = 60
	if runes := []rune(line); len(runes) > max {
		return string(runes[:max]) + "…"
	}
	return line
}
