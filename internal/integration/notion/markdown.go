package notion

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// block is one Notion block as the API takes it.
type block map[string]any

// maxRichText is how long one Notion text object may be.
const maxRichText = 2000

var (
	orderedItem = regexp.MustCompile(`^\d+[.)]\s+`)
	inline      = regexp.MustCompile("\\*\\*[^*]+\\*\\*|`[^`]+`|\\[[^\\]]+\\]\\([^)\\s]+\\)|~~[^~]+~~|\\*[^*\\s][^*]*\\*|_[^_\\s][^_]*_")
	mdLink      = regexp.MustCompile(`^\[([^\]]+)\]\(([^)\s]+)\)$`)
)

// codeLanguages maps a fence's language to one Notion knows; others are
// plain text.
var codeLanguages = map[string]string{
	"bash": "bash", "sh": "shell", "shell": "shell", "zsh": "shell", "c": "c", "cpp": "c++", "c++": "c++",
	"cs": "c#", "csharp": "c#", "css": "css", "diff": "diff", "dockerfile": "docker", "docker": "docker",
	"go": "go", "graphql": "graphql", "html": "html", "java": "java", "js": "javascript",
	"javascript": "javascript", "json": "json", "kotlin": "kotlin", "makefile": "makefile",
	"markdown": "markdown", "md": "markdown", "mermaid": "mermaid", "php": "php", "py": "python",
	"python": "python", "ruby": "ruby", "rust": "rust", "sql": "sql", "swift": "swift",
	"ts": "typescript", "tsx": "typescript", "typescript": "typescript", "yaml": "yaml", "yml": "yaml",
}

// markdownBlocks turns Markdown into Notion blocks: headings, paragraphs,
// lists, to-dos, quotes, code and dividers, with bold, italic, code,
// strikethrough and links inside them. Nesting is flattened; anything else
// stays as its text.
func markdownBlocks(md string) []block {
	var out []block
	var para []string
	flush := func() {
		if len(para) > 0 {
			out = append(out, textBlock("paragraph", strings.Join(para, "\n")))
			para = nil
		}
	}
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], " \t")
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "":
			flush()
		case strings.HasPrefix(trimmed, "```"):
			flush()
			lang := codeLanguages[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(trimmed, "```")))]
			if lang == "" {
				lang = "plain text"
			}
			var code []string
			for i++; i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), "```"); i++ {
				code = append(code, lines[i])
			}
			out = append(out, block{"object": "block", "type": "code", "code": map[string]any{
				"rich_text": plainText(strings.Join(code, "\n")), "language": lang,
			}})
		case trimmed == "---" || trimmed == "***" || trimmed == "___":
			flush()
			out = append(out, block{"object": "block", "type": "divider", "divider": map[string]any{}})
		case strings.HasPrefix(trimmed, "#"):
			flush()
			level := len(trimmed) - len(strings.TrimLeft(trimmed, "#"))
			text := strings.TrimSpace(trimmed[level:])
			if level > 3 {
				level = 3
			}
			out = append(out, textBlock("heading_"+string(rune('0'+level)), text))
		case strings.HasPrefix(trimmed, "- [ ] ") || strings.HasPrefix(trimmed, "- [x] ") || strings.HasPrefix(trimmed, "- [X] "):
			flush()
			b := textBlock("to_do", trimmed[6:])
			b["to_do"].(map[string]any)["checked"] = trimmed[3] != ' '
			out = append(out, b)
		case strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") || strings.HasPrefix(trimmed, "+ "):
			flush()
			out = append(out, textBlock("bulleted_list_item", trimmed[2:]))
		case orderedItem.MatchString(trimmed):
			flush()
			out = append(out, textBlock("numbered_list_item", orderedItem.ReplaceAllString(trimmed, "")))
		case strings.HasPrefix(trimmed, ">"):
			flush()
			out = append(out, textBlock("quote", strings.TrimSpace(strings.TrimPrefix(trimmed, ">"))))
		default:
			para = append(para, trimmed)
		}
	}
	flush()
	return out
}

func textBlock(kind, text string) block {
	return block{"object": "block", "type": kind, kind: map[string]any{"rich_text": richTextOf(text)}}
}

// richTextOf reads inline Markdown into Notion text objects.
func richTextOf(text string) []map[string]any {
	var out []map[string]any
	add := func(s string, ann map[string]bool, link string) {
		for _, part := range chunks(s) {
			t := map[string]any{"type": "text", "text": map[string]any{"content": part}}
			if link != "" {
				t["text"].(map[string]any)["link"] = map[string]any{"url": link}
			}
			if len(ann) > 0 {
				t["annotations"] = ann
			}
			out = append(out, t)
		}
	}
	last := 0
	for _, m := range inline.FindAllStringIndex(text, -1) {
		if m[0] > last {
			add(text[last:m[0]], nil, "")
		}
		tok := text[m[0]:m[1]]
		switch {
		case strings.HasPrefix(tok, "**"):
			add(tok[2:len(tok)-2], map[string]bool{"bold": true}, "")
		case strings.HasPrefix(tok, "`"):
			add(tok[1:len(tok)-1], map[string]bool{"code": true}, "")
		case strings.HasPrefix(tok, "~~"):
			add(tok[2:len(tok)-2], map[string]bool{"strikethrough": true}, "")
		case strings.HasPrefix(tok, "["):
			parts := mdLink.FindStringSubmatch(tok)
			if strings.HasPrefix(parts[2], "http://") || strings.HasPrefix(parts[2], "https://") {
				add(parts[1], nil, parts[2])
			} else {
				add(tok, nil, "")
			}
		default:
			add(tok[1:len(tok)-1], map[string]bool{"italic": true}, "")
		}
		last = m[1]
	}
	if last < len(text) {
		add(text[last:], nil, "")
	}
	return out
}

func plainText(text string) []map[string]any {
	var out []map[string]any
	for _, part := range chunks(text) {
		out = append(out, map[string]any{"type": "text", "text": map[string]any{"content": part}})
	}
	return out
}

// chunks splits text into pieces Notion takes, on rune boundaries.
func chunks(s string) []string {
	var out []string
	for utf8.RuneCountInString(s) > maxRichText {
		r := []rune(s)
		out = append(out, string(r[:maxRichText]))
		s = string(r[maxRichText:])
	}
	if s != "" {
		out = append(out, s)
	}
	return out
}
