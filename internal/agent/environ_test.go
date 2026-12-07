package agent

import (
	"strings"
	"testing"
)

// Agents and plane commands do not inherit Tandemesh's tokens and keys.
func TestEnvironDropsTandemeshSettings(t *testing.T) {
	t.Setenv("TANDEMESH_JOIN_TOKEN", "join")
	t.Setenv("TANDEMESH_LOCAL_TOKEN", "local")
	t.Setenv("SOME_API_KEY", "kept")
	joined := strings.Join(Environ("TANDEMESH_ARTIFACT_DIR=/x"), "\n")
	if strings.Contains(joined, "TANDEMESH_JOIN_TOKEN") || strings.Contains(joined, "TANDEMESH_LOCAL_TOKEN") {
		t.Fatalf("tokens leaked: %s", joined)
	}
	if !strings.Contains(joined, "SOME_API_KEY=kept") || !strings.Contains(joined, "TANDEMESH_ARTIFACT_DIR=/x") {
		t.Fatalf("env lost what it should keep: %s", joined)
	}
}
