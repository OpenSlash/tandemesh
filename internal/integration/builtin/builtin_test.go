package builtin

import (
	"os"
	"testing"
)

// Every plugin directory is registered, under its directory name.
func TestEveryPluginIsRegistered(t *testing.T) {
	reg, err := Registry(WebhookSecrets{})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir("..")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.IsDir() || e.Name() == "builtin" {
			continue
		}
		if _, ok := reg.Get(e.Name()); !ok {
			t.Errorf("internal/integration/%s is not registered in builtin", e.Name())
		}
	}
}
