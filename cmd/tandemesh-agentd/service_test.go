package main

import (
	"bytes"
	"testing"
)

func TestSubcommandsLeaveDaemonFlagsAlone(t *testing.T) {
	var out bytes.Buffer
	for _, args := range [][]string{nil, {"-plane", "http://x"}, {"-help"}} {
		if handled, _ := runSubcommand(args, &out, &out); handled {
			t.Fatalf("%v was taken as a subcommand", args)
		}
	}
	if handled, code := runSubcommand([]string{"help"}, &out, &out); !handled || code != 0 || !bytes.Contains(out.Bytes(), []byte("uninstall")) {
		t.Fatalf("help = %v %d %q", handled, code, out.String())
	}
}
