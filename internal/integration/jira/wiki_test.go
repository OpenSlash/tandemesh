package jira

import "testing"

func TestWikiToMarkdown(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"headings", "h1. Top\nh3. What happens", "# Top\n### What happens"},
		{"code with a language", "{code:go}\na := *b*\n{code}\nafter", "```go\na := *b*\n```\nafter"},
		{"code with options", "{code:title=a.go|borderStyle=solid}\nx\n{code}", "```\nx\n```"},
		{"code on one line", "Run {code}go test{code} first", "Run \n```\ngo test\n```\n first"},
		{"noformat", "{noformat}h1. kept{noformat}", "```\nh1. kept\n```"},
		{"monospace keeps marks", "use {{a *b* c}} here", "use `a *b* c` here"},
		{"bold and strike", "*one* *two* and -gone-.", "**one** **two** and ~~gone~~."},
		{"hyphens and products stay", "a well-known 2*3*4 -x option", "a well-known 2*3*4 -x option"},
		{"links", "[docs|https://a.test/x] [https://b.test]", "[docs](https://a.test/x) <https://b.test>"},
		{"nested lists", "* a\n** b\n# c\n## d\n- e", "- a\n  - b\n1. c\n   1. d\n- e"},
		{"quotes", "bq. one\n{quote}two\nthree{quote}\nfour", "> one\n> two\n> three\n\nfour"},
		{"table", "||Name||Age||\n|Ann|3|", "| Name | Age |\n| --- | --- |\n|Ann|3|"},
		{"colour is dropped", "{color:red}hot{color}", "hot"},
		{"plain text", "Totals are off, see SHOP-1.", "Totals are off, see SHOP-1."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := wikiToMarkdown(tc.in); got != tc.want {
				t.Fatalf("got\n%q\nwant\n%q", got, tc.want)
			}
		})
	}
}

func TestMarkdownToWiki(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"result comment", "**Opened a draft pull request**: https://git.test/acme/a_b/pulls/1\n\nAll `4` tests pass.", "*Opened a draft pull request*: https://git.test/acme/a_b/pulls/1\n\nAll {{4}} tests pass."},
		{"headings", "## Fix\n### Tests ###", "h2. Fix\nh3. Tests"},
		{"fence", "```go\nx := []int{1}\n```", "{code:go}\nx := []int{1}\n{code}"},
		{"fence with an unknown language", "```dockerfile\nFROM a\n```", "{code}\nFROM a\n{code}"},
		{"unclosed fence", "```\nx", "{code}\nx\n{code}"},
		{"links", "[View](https://a.test/t/1) <https://b.test>", "[View|https://a.test/t/1] [https://b.test]"},
		{"emphasis", "*it* and ~~old~~ and **a `b`**", "_it_ and -old- and *a {{b}}*"},
		{"nested lists", "- a\n  - b\n1. c\n   1. d\n- e", "* a\n** b\n# c\n## d\n* e"},
		{"list apart from the next", "- a\n\ntext\n\n  - b", "* a\n\ntext\n\n* b"},
		{"table", "| A | B |\n|---|---|\n| 1 | 2 |", "||A||B||\n| 1 | 2 |"},
		{"quote and rule", "> said\n\n---", "bq. said\n\n----"},
		{"macros cannot start", "type {code} or [x] or 2 * 3", `type \{code\} or \[x\] or 2 \* 3`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := markdownToWiki(tc.in); got != tc.want {
				t.Fatalf("got\n%q\nwant\n%q", got, tc.want)
			}
		})
	}
}
