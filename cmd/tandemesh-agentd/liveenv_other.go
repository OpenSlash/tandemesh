//go:build !windows

package main

import "github.com/OpenSlash/tandemesh/internal/agent"

func environmentForAgent() []string {
	return agent.Environ()
}
