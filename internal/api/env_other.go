//go:build !windows

package api

import "os"

func environmentForAgent() []string {
	return os.Environ()
}
