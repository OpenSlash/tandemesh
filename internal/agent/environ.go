package agent

import (
	"os"
	"strings"
)

// Environ is the environment for a process Tandemesh starts to run agent or
// user code: its own minus every TANDEMESH_ setting, which hold the join
// token, the local and machine tokens and the master key. An agent reads
// untrusted content and must not find them; what a child needs is passed
// explicitly in extra.
func Environ(extra ...string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(kv), "TANDEMESH_") {
			env = append(env, kv)
		}
	}
	return append(env, extra...)
}
