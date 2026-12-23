package agent

import (
	"context"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func signInWord(v *bool) string {
	if v == nil {
		return "unknown"
	}
	if *v {
		return "yes"
	}
	return "no"
}

func TestClaudeSignedIn(t *testing.T) {
	for out, want := range map[string]string{
		`{"loggedIn": true, "authMethod": "x"}`: "yes",
		`{"loggedIn": false}`:                   "no",
		"warning\n{\"loggedIn\": false}\n":      "no",
		`{"other": 1}`:                          "unknown",
		"error: unknown command 'auth'":         "unknown",
	} {
		if got := signInWord(claudeSignedIn(out)); got != want {
			t.Errorf("%q: got %s, want %s", out, got, want)
		}
	}
}

func TestCodexSignedIn(t *testing.T) {
	tests := []struct {
		name, out string
		ok        bool
		config    string
		want      string
	}{
		{"signed in", "Logged in using ChatGPT", true, "", "yes"},
		{"signed out", "Not logged in", false, "model = \"x\"", "no"},
		{"own provider", "Not logged in", false, "model_provider = \"proxy\"", "unknown"},
		{"broken config", "Error loading configuration", false, "", "unknown"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := signInWord(codexSignedIn(tc.out, tc.ok, tc.config)); got != tc.want {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestDetectRuntimesReportsSignIn(t *testing.T) {
	no := false
	det := DetectRuntimes(context.Background(), DetectOptions{
		LookPath: fakeLookPath("codex", "codex-acp", "goose"),
		Version:  fakeVersion,
		SignedIn: func(_ context.Context, id, _ string) *bool {
			if id == "codex" {
				return &no
			}
			return nil
		},
	})
	codex := statusOf(t, det, "codex")
	if codex.Status != domain.RuntimeReady || signInWord(codex.SignedIn) != "no" {
		t.Fatalf("codex: %+v", codex)
	}
	if goose := statusOf(t, det, "goose"); goose.SignedIn != nil {
		t.Fatalf("goose: %+v", goose)
	}
}
