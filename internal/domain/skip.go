package domain

import "strings"

// Skip is the basic check a work item must pass before an agent starts on
// it, read the same way for every platform: an item with one of the labels,
// or whose title or description contains one of the words, is left alone.
type Skip struct {
	Labels []string `json:"labels,omitempty"`
	Words  []string `json:"words,omitempty"`
}

// Empty reports whether the check skips nothing.
func (s Skip) Empty() bool { return len(s.Labels) == 0 && len(s.Words) == 0 }

// Reason returns what makes an item skipped, such as `label "video"`, or ""
// when the item passes. Labels and words compare without case.
func (s Skip) Reason(title, body string, labels []string) string {
	for _, want := range s.Labels {
		want = strings.TrimSpace(want)
		for _, have := range labels {
			if want != "" && strings.EqualFold(strings.TrimSpace(have), want) {
				return "label " + quote(want)
			}
		}
	}
	text := strings.ToLower(title + "\n" + body)
	for _, word := range s.Words {
		word = strings.TrimSpace(word)
		if word != "" && strings.Contains(text, strings.ToLower(word)) {
			return "word " + quote(word)
		}
	}
	return ""
}

// Clean drops blank and repeated entries, so what is stored is what applies.
func (s Skip) Clean() Skip {
	return Skip{Labels: cleanList(s.Labels), Words: cleanList(s.Words)}
}

func cleanList(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" || seen[strings.ToLower(v)] {
			continue
		}
		seen[strings.ToLower(v)] = true
		out = append(out, v)
	}
	return out
}

func quote(s string) string { return `"` + s + `"` }
