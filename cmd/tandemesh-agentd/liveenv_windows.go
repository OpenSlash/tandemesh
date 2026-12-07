//go:build windows

package main

import (
	"os"
	"strings"

	"golang.org/x/sys/windows/registry"

	"github.com/OpenSlash/tandemesh/internal/agent"
)

// environmentForAgent returns the process environment plus Windows per-user
// variables (for example DEEPSEEK_API_KEY) that services may not inherit.
//
// PATH is merged instead of appended as a second PATH entry: Windows command
// resolution keeps the first PATH it sees, so a duplicate registry PATH would
// hide user-installed CLIs such as dsh.
func environmentForAgent() []string {
	env := agent.Environ()
	index := map[string]int{}
	for i, item := range env {
		name, _, ok := strings.Cut(item, "=")
		if ok {
			index[strings.ToUpper(name)] = i
		}
	}

	pathValue := os.Getenv("PATH")
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		key, err := registry.OpenKey(root, `Environment`, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		names, err := key.ReadValueNames(-1)
		if err != nil {
			_ = key.Close()
			continue
		}
		for _, name := range names {
			upper := strings.ToUpper(name)
			value, _, err := key.GetStringValue(name)
			if err != nil || value == "" {
				continue
			}
			if upper == "PATH" {
				pathValue = mergePath(pathValue, value)
				continue
			}
			if _, exists := index[upper]; exists {
				continue
			}
			env = append(env, name+"="+value)
			index[upper] = len(env) - 1
		}
		_ = key.Close()
	}

	if i, ok := index["PATH"]; ok {
		env[i] = "PATH=" + pathValue
	} else if pathValue != "" {
		env = append(env, "PATH="+pathValue)
	}
	return env
}

func mergePath(base, extra string) string {
	base = strings.TrimSpace(base)
	extra = strings.TrimSpace(extra)
	switch {
	case base == "":
		return extra
	case extra == "":
		return base
	default:
		return base + ";" + extra
	}
}
