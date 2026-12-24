//go:build !windows

package sandbox

import (
	"context"
	"errors"
)

var systemEnv []string

var errWindows = errors.New("only for Windows")

func windowsWalls() error { return errWindows }

// Setup prepares a Windows computer for isolation.
func Setup(context.Context, string) error { return errWindows }

func openFolders(_, read []string) ([]string, error) { return read, nil }

func gitShell() (string, error) { return "", errWindows }

func (t *Tool) launch(Rules, string, []string) ([]string, func(), error) {
	return nil, nil, errWindows
}
