package jira

import (
	"regexp"
	"strings"
)

// Jira's version 2 API and its webhooks carry text in wiki markup, while
// agents and the panel read and write Markdown. These convert what people
// commonly use; anything else stays as it is.

var (
	wikiCode    = regexp.MustCompile(`(?s)\{(?:code|noformat)(?::([^}\n]*))?\}(.*?)\{(?:code|noformat)\}`)
	wikiHeading = regexp.MustCompile(`^\s*h([1-6])\.\s+(.*)$`)
	wikiList    = regexp.MustCompile(`^\s*([*#]+|-)\s+(.*)$`)
	wikiStyling = regexp.MustCompile(`\{(?:color|panel)(?::[^}\n]*)?\}`)
	wikiInline  = regexp.MustCompile(`\{\{(.+?)\}\}|\[([^\[\]|\n]+)\|([^\[\]|\s]+)(?:\|[^\[\]\n]*)?\]|\[(https?://[^\[\]|\s]+)\]`)
	wikiBold    = regexp.MustCompile(`(^|[\s(>])\*([^\s*](?:[^*\n]*[^\s*])?)\*($|[\s).,:;!?])`)
	wikiStrike  = regexp.MustCompile(`(^|[\s(>])-([^\s-](?:[^-\n]*[^\s-])?)-($|[\s).,:;!?])`)
)

func wikiToMarkdown(text string) string {
	var out strings.Builder
	last := 0
	for _, m := range wikiCode.FindAllStringSubmatchIndex(text, -1) {
		before := wikiBlocks(text[last:m[0]])
		out.WriteString(before)
		if before != "" && !strings.HasSuffix(before, "\n") {
			out.WriteString("\n")
		}
		language := ""
		if m[2] >= 0 {
			// {code:go} names a language; {code:title=a.go|borderStyle=solid} does not.
			language = strings.SplitN(text[m[2]:m[3]], "|", 2)[0]
			if strings.Contains(language, "=") {
				language = ""
			}
		}
		body := strings.Trim(text[m[4]:m[5]], "\n")
		fence := "```"
		for strings.Contains(body, fence) {
			fence += "`"
		}
		out.WriteString(fence + language + "\n" + body + "\n" + fence)
		if last = m[1]; last < len(text) && text[last] != '\n' {
			out.WriteString("\n")
		}
	}
	out.WriteString(wikiBlocks(text[last:]))
	return out.String()
}

func wikiBlocks(text string) string {
	lines := strings.Split(wikiStyling.ReplaceAllString(text, ""), "\n")
	out := make([]string, 0, len(lines))
	quoting := false
	for _, line := range lines {
		if strings.Contains(line, "{quote}") {
			parts := strings.Split(line, "{quote}")
			for i, part := range parts {
				if i > 0 {
					quoting = !quoting
				}
				if strings.TrimSpace(part) != "" {
					out = append(out, quoteIf(quoting, wikiLine(part)))
				}
			}
			if !quoting {
				// Without a blank line the next one would belong to the quote.
				out = append(out, "")
			}
			continue
		}
		out = append(out, quoteIf(quoting, wikiLine(line)))
		if header := strings.TrimSpace(line); strings.HasPrefix(header, "||") {
			out = append(out, "|"+strings.Repeat(" --- |", strings.Count(strings.Trim(header, "|"), "||")+1))
		}
	}
	return strings.Join(out, "\n")
}

func quoteIf(quoting bool, line string) string {
	if quoting {
		return "> " + line
	}
	return line
}

func wikiLine(line string) string {
	if m := wikiHeading.FindStringSubmatch(line); m != nil {
		return strings.Repeat("#", int(m[1][0]-'0')) + " " + wikiText(m[2])
	}
	if m := wikiList.FindStringSubmatch(line); m != nil {
		indent := ""
		for _, parent := range m[1][:len(m[1])-1] {
			if parent == '#' {
				indent += "   "
			} else {
				indent += "  "
			}
		}
		if m[1][len(m[1])-1] == '#' {
			return indent + "1. " + wikiText(m[2])
		}
		return indent + "- " + wikiText(m[2])
	}
	trimmed := strings.TrimSpace(line)
	switch {
	case trimmed == "----":
		return "---"
	case strings.HasPrefix(trimmed, "bq. "):
		return "> " + wikiText(trimmed[4:])
	case strings.HasPrefix(trimmed, "||"):
		return "| " + strings.Join(strings.Split(wikiText(strings.Trim(trimmed, "|")), "||"), " | ") + " |"
	}
	return wikiText(line)
}

// wikiText converts what is inside a line, leaving code and links' addresses alone.
func wikiText(text string) string {
	var out strings.Builder
	last := 0
	for _, m := range wikiInline.FindAllStringSubmatchIndex(text, -1) {
		out.WriteString(wikiEmphasis(text[last:m[0]]))
		switch {
		case m[2] >= 0:
			out.WriteString("`" + text[m[2]:m[3]] + "`")
		case m[4] >= 0:
			out.WriteString("[" + text[m[4]:m[5]] + "](" + text[m[6]:m[7]] + ")")
		default:
			out.WriteString("<" + text[m[8]:m[9]] + ">")
		}
		last = m[1]
	}
	out.WriteString(wikiEmphasis(text[last:]))
	return out.String()
}

func wikiEmphasis(text string) string {
	// Twice, as neighbours share the space between them.
	for range 2 {
		text = wikiBold.ReplaceAllString(text, "$1**$2**$3")
		text = wikiStrike.ReplaceAllString(text, "$1~~$2~~$3")
	}
	return text
}

var (
	mdFence   = regexp.MustCompile("^\\s*(```+|~~~+)\\s*([\\w+#-]*)")
	mdHeading = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*#*$`)
	mdList    = regexp.MustCompile(`^(\s*)([-*+]|\d+[.)])\s+(.*)$`)
	mdRule    = regexp.MustCompile(`^\s*(-{3,}|\*{3,}|_{3,})\s*$`)
	mdDivider = regexp.MustCompile(`^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$`)
	mdInline  = regexp.MustCompile("`([^`]+)`" +
		`|!?\[([^\]\n]*)\]\(([^)\s]+)\)` +
		`|\*\*(.+?)\*\*|__(.+?)__|~~(.+?)~~` +
		`|\*([^*\s](?:[^*\n]*[^*\s])?)\*` +
		`|<(https?://[^>\s]+)>|(https?://[^\s<>()\[\]{}]+)|([{}\[\]*])`)
)

// wikiLanguages are code languages Jira can highlight; it shows an error in
// place of code marked with another.
var wikiLanguages = map[string]string{
	"bash": "bash", "sh": "bash", "shell": "bash", "c": "c", "cpp": "cpp", "css": "css", "go": "go",
	"html": "html", "java": "java", "javascript": "javascript", "js": "javascript", "json": "json",
	"php": "php", "python": "python", "py": "python", "ruby": "ruby", "sql": "sql", "xml": "xml", "yaml": "yaml", "yml": "yaml",
}

type listLevel struct {
	indent int
	mark   string
}

func markdownToWiki(text string) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	var levels []listLevel
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if m := mdFence.FindStringSubmatch(line); m != nil {
			open := "{code}"
			if language := wikiLanguages[strings.ToLower(m[2])]; language != "" {
				open = "{code:" + language + "}"
			}
			out = append(out, open)
			for i++; i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), m[1]); i++ {
				out = append(out, lines[i])
			}
			out = append(out, "{code}")
			continue
		}
		if mdRule.MatchString(line) {
			out, levels = append(out, "----"), nil
			continue
		}
		if m := mdHeading.FindStringSubmatch(line); m != nil {
			out, levels = append(out, "h"+string(rune('0'+len(m[1])))+". "+mdText(m[2])), nil
			continue
		}
		if m := mdList.FindStringSubmatch(line); m != nil {
			mark := "*"
			if m[2][0] >= '0' && m[2][0] <= '9' {
				mark = "#"
			}
			indent := len(strings.ReplaceAll(m[1], "\t", "    "))
			for len(levels) > 0 && levels[len(levels)-1].indent >= indent {
				levels = levels[:len(levels)-1]
			}
			levels = append(levels, listLevel{indent, mark})
			marks := ""
			for _, level := range levels {
				marks += level.mark
			}
			out = append(out, marks+" "+mdText(m[3]))
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && !strings.HasPrefix(line, " ") {
			levels = nil
		}
		switch {
		case strings.HasPrefix(trimmed, ">"):
			out = append(out, "bq. "+mdText(strings.TrimSpace(strings.TrimPrefix(trimmed, ">"))))
		case strings.HasPrefix(trimmed, "|") && i+1 < len(lines) && strings.Contains(lines[i+1], "-") && mdDivider.MatchString(lines[i+1]):
			cells := strings.Split(strings.Trim(trimmed, "|"), "|")
			for c := range cells {
				cells[c] = mdText(strings.TrimSpace(cells[c]))
			}
			out = append(out, "||"+strings.Join(cells, "||")+"||")
			i++
		default:
			out = append(out, mdText(line))
		}
	}
	return strings.Join(out, "\n")
}

func mdText(text string) string {
	var out strings.Builder
	last := 0
	for _, m := range mdInline.FindAllStringSubmatchIndex(text, -1) {
		out.WriteString(text[last:m[0]])
		last = m[1]
		group := func(n int) string { return text[m[2*n]:m[2*n+1]] }
		has := func(n int) bool { return m[2*n] >= 0 }
		switch {
		case has(1):
			out.WriteString("{{" + strings.NewReplacer("{", `\{`, "}", `\}`).Replace(group(1)) + "}}")
		case has(3):
			if label := strings.NewReplacer("|", " ", "[", "", "`", "").Replace(group(2)); label != "" {
				out.WriteString("[" + label + "|" + group(3) + "]")
			} else {
				out.WriteString("[" + group(3) + "]")
			}
		case has(4):
			out.WriteString("*" + mdText(group(4)) + "*")
		case has(5):
			out.WriteString("*" + mdText(group(5)) + "*")
		case has(6):
			out.WriteString("-" + mdText(group(6)) + "-")
		case has(7):
			out.WriteString("_" + mdText(group(7)) + "_")
		case has(8):
			out.WriteString("[" + group(8) + "]")
		case has(9):
			out.WriteString(group(9))
		default:
			// These start macros, links and bold text in wiki markup.
			out.WriteString(`\` + group(10))
		}
	}
	out.WriteString(text[last:])
	return out.String()
}
