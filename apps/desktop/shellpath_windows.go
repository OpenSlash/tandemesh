package main

import (
	"os"

	"golang.org/x/sys/windows/registry"
)

// inheritLoginShellPath merges the user's registry PATH into this process.
// Windows GUI apps started from an IDE, terminal or service can have a
// reduced PATH even though agent CLIs such as dsh are installed per-user.
func inheritLoginShellPath() {
	path := os.Getenv("PATH")
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		key, err := registry.OpenKey(root, `Environment`, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		value, _, err := key.GetStringValue("Path")
		_ = key.Close()
		if err != nil {
			continue
		}
		path = mergePathLists(path, os.ExpandEnv(value))
	}
	_ = os.Setenv("PATH", path)
}
