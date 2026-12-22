package domain

import "testing"

func TestSkipReason(t *testing.T) {
	skip := Skip{Labels: []string{"Video"}, Words: []string{"Video editor"}}
	cases := []struct {
		name, title, body string
		labels            []string
		want              string
	}{
		{"label ignores case", "Fix login", "", []string{"video"}, `label "Video"`},
		{"word in title", "[1216] video editor: asset swap fails", "", nil, `word "Video editor"`},
		{"word in description", "Bug", "Steps: open the video editor", nil, `word "Video editor"`},
		{"passes", "Skill upload fails", "", []string{"Bug"}, ""},
	}
	for _, c := range cases {
		if got := skip.Reason(c.title, c.body, c.labels); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestSkipCleanDropsBlankAndRepeated(t *testing.T) {
	got := Skip{Labels: []string{" a ", "", "A"}, Words: []string{"  "}}.Clean()
	if len(got.Labels) != 1 || got.Labels[0] != "a" || got.Words != nil || !(Skip{}).Empty() {
		t.Fatalf("clean: %+v", got)
	}
}
