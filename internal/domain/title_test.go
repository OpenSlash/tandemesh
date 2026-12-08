package domain

import (
	"strings"
	"testing"
)

func TestTitleFromPrompt(t *testing.T) {
	long := strings.Repeat("字", 70)
	for _, tc := range []struct{ prompt, want string }{
		{"  What failed last night?  ", "What failed last night?"},
		{"Summarize this\nand that", "Summarize this"},
		{long, strings.Repeat("字", 60) + "…"},
	} {
		if got := TitleFromPrompt(tc.prompt); got != tc.want {
			t.Errorf("TitleFromPrompt(%q) = %q, want %q", tc.prompt, got, tc.want)
		}
	}
}
