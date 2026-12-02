package agent

import "testing"

func TestDefaultACPBackendsCoverCatalog(t *testing.T) {
	for _, id := range []string{"claude", "codex", "deepseek", "gemini", "cursor", "qwen", "opencode"} {
		spec, ok := DefaultACPBackends[id]
		if !ok || spec.Command == "" {
			t.Fatalf("missing ACP backend %q", id)
		}
	}
	found := false
	for _, runtime := range RuntimeCatalog {
		if runtime.ID == "deepseek" {
			found = true
			if !runtime.ACP {
				t.Fatal("deepseek must be ACP")
			}
		}
	}
	if !found {
		t.Fatal("deepseek missing from runtime catalog")
	}
}

func TestEveryACPCatalogEntryHasALauncher(t *testing.T) {
	registry := map[string]string{}
	for _, runtime := range RuntimeCatalog {
		if runtime.ACP {
			if spec, ok := DefaultACPBackends[runtime.ID]; !ok || spec.Command == "" {
				t.Errorf("%s has no ACP launcher", runtime.ID)
			}
		}
		if runtime.RegistryID == "" {
			continue
		}
		if other, dup := registry[runtime.RegistryID]; dup {
			t.Errorf("%s and %s both claim registry agent %s", other, runtime.ID, runtime.RegistryID)
		}
		registry[runtime.RegistryID] = runtime.ID
	}
}
