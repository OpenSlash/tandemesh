//go:build !windows

package main

import "os"

func environmentForAgent() []string {
	return os.Environ()
}
