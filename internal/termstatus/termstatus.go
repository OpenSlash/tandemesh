// Package termstatus reads program status reports (OSC 7501, Program Status
// Protocol rev 0.4) out of a terminal's output stream, along with the probe
// for it and the shell's new-prompt mark (OSC 133;A) that ends a program's
// run. The output itself is left alone; callers forward it unchanged.
package termstatus

import (
	"encoding/base64"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

// Limits from the spec. A sequence over maxSequence is dropped whole.
const (
	maxSequence   = 4096
	maxKey        = 16
	maxID         = 128
	maxIDDepth    = 8
	maxSegment    = 32
	maxTitleRaw   = 256
	maxTitleText  = 192
	maxMsgRaw     = 2732
	maxMsgText    = 2048
	statusOSC     = "7501;"
	promptOSC     = "133;A"
	probeBody     = "?"
	escape        = 0x1b
	bell          = 0x07
	stringTerm    = '\\'
	oscIntroducer = ']'
)

// ProbeReply is what a terminal that understands the protocol answers to the
// probe; it lists no states or kinds, which means all of rev 0.4.
const ProbeReply = "\x1b]7501;?\x1b\\"

// Event is what one chunk of output held, in order of arrival.
type Event struct {
	// Report is set for a valid status report.
	Report *domain.ProgramStatus `json:"report,omitempty"`
	// Probe is set when a program asked whether the terminal understands;
	// the terminal answers it and nothing else needs to know.
	Probe bool `json:"-"`
	// Prompt is set when the shell drew a new prompt.
	Prompt bool `json:"prompt,omitempty"`
}

type scanState int

const (
	text scanState = iota
	sawEscape
	inOSC
	oscEscape
)

// Parser keeps the state between chunks, so a sequence split across reads is
// still found. The zero value is ready to use; it is not safe for concurrent use.
type Parser struct {
	state    scanState
	body     []byte
	overflow bool
}

// Feed scans the next chunk of output.
func (p *Parser) Feed(chunk []byte) []Event {
	var events []Event
	for _, b := range chunk {
		switch p.state {
		case text:
			if b == escape {
				p.state = sawEscape
			}
		case sawEscape:
			switch b {
			case oscIntroducer:
				p.state, p.body, p.overflow = inOSC, p.body[:0], false
			case escape:
				// stays a possible introducer
			default:
				p.state = text
			}
		case inOSC:
			switch {
			case b == bell:
				events = p.finish(events)
			case b == escape:
				p.state = oscEscape
			case b == 0x18 || b == 0x1a: // CAN and SUB abort a control string
				p.state = text
			default:
				p.collect(b)
			}
		case oscEscape:
			if b == stringTerm {
				events = p.finish(events)
				continue
			}
			// Any other escape aborts the string and may start a new one.
			p.state = sawEscape
			if b == oscIntroducer {
				p.state, p.body, p.overflow = inOSC, p.body[:0], false
			}
		}
	}
	return events
}

func (p *Parser) collect(b byte) {
	if p.overflow {
		return
	}
	if len(p.body) >= maxSequence {
		p.overflow = true
		return
	}
	p.body = append(p.body, b)
}

func (p *Parser) finish(events []Event) []Event {
	p.state = text
	if p.overflow {
		return events
	}
	body := string(p.body)
	switch {
	case body == promptOSC || strings.HasPrefix(body, promptOSC+";"):
		return append(events, Event{Prompt: true})
	case strings.HasPrefix(body, statusOSC):
		rest := body[len(statusOSC):]
		if strings.TrimSpace(rest) == probeBody {
			return append(events, Event{Probe: true})
		}
		if r, ok := Parse(rest); ok {
			return append(events, Event{Report: r})
		}
	}
	return events
}

// Parse reads the pairs of one report, the part after "7501;". It reports
// false when the whole report must be dropped: no valid state, a malformed
// id, a value over its limit, undecodable base64 or control characters in
// decoded text.
func Parse(pairs string) (*domain.ProgramStatus, bool) {
	values := map[string]string{}
	for _, pair := range strings.Split(pairs, ":") {
		key, value, ok := strings.Cut(pair, "=")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if !ok || !validKey(key) || !validValue(value) {
			continue // a malformed pair is skipped, not the report
		}
		values[key] = value
	}
	r := &domain.ProgramStatus{State: values["state"]}
	switch r.State {
	case domain.ProgramIdle, domain.ProgramWorking, domain.ProgramDone,
		domain.ProgramBlocked, domain.ProgramError, domain.ProgramClear:
	default:
		return nil, false
	}
	if id, ok := values["id"]; ok {
		if !ValidID(id) {
			return nil, false
		}
		r.ID = id
	}
	if r.State == domain.ProgramBlocked {
		switch kind := values["kind"]; kind {
		case "permission", "question", "auth":
			r.Kind = kind
		}
	}
	if r.State == domain.ProgramWorking || r.State == domain.ProgramBlocked {
		if n, err := strconv.Atoi(values["progress"]); err == nil && n >= 0 && n <= 100 {
			r.Progress = &n
		}
	}
	if app := values["app"]; validName(app) {
		r.App = app
	}
	var ok bool
	if r.Title, ok = decodeText(values["title"], maxTitleRaw, maxTitleText); !ok {
		return nil, false
	}
	if r.Msg, ok = decodeText(values["msg"], maxMsgRaw, maxMsgText); !ok {
		return nil, false
	}
	return r, true
}

// Valid reports whether r could have come out of Parse; the plane checks what
// agentd sends with it.
func Valid(r domain.ProgramStatus) bool {
	switch r.State {
	case domain.ProgramIdle, domain.ProgramWorking, domain.ProgramDone,
		domain.ProgramBlocked, domain.ProgramError, domain.ProgramClear:
	default:
		return false
	}
	if r.ID != "" && !ValidID(r.ID) {
		return false
	}
	if r.App != "" && !validName(r.App) {
		return false
	}
	if r.Progress != nil && (*r.Progress < 0 || *r.Progress > 100) {
		return false
	}
	return len(r.Title) <= maxTitleText && len(r.Msg) <= maxMsgText && cleanText(r.Title) && cleanText(r.Msg)
}

func cleanText(s string) bool {
	return utf8.ValidString(s) && safeText(s) && stripInvisible(s) == s
}

// ValidID reports whether id is a record path: segments joined by "/".
func ValidID(id string) bool {
	if id == "" || len(id) > maxID {
		return false
	}
	segments := strings.Split(id, "/")
	if len(segments) > maxIDDepth {
		return false
	}
	for _, s := range segments {
		if len(s) > maxSegment || !validName(s) {
			return false
		}
	}
	return true
}

func validKey(k string) bool {
	if k == "" || len(k) > maxKey {
		return false
	}
	for _, c := range k {
		if c < 'a' || c > 'z' {
			return false
		}
	}
	return true
}

func validValue(v string) bool {
	for _, c := range v {
		if !isAlnum(c) && !strings.ContainsRune("_.,+/=-", c) {
			return false
		}
	}
	return true
}

// validName matches [A-Za-z0-9_.+-]{1,32}.
func validName(s string) bool {
	if s == "" || len(s) > maxSegment {
		return false
	}
	for _, c := range s {
		if !isAlnum(c) && !strings.ContainsRune("_.+-", c) {
			return false
		}
	}
	return true
}

func isAlnum(c rune) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

func decodeText(v string, maxRaw, maxText int) (string, bool) {
	if v == "" {
		return "", true
	}
	if len(v) > maxRaw {
		return "", false
	}
	raw, err := base64.StdEncoding.DecodeString(v)
	if err != nil {
		if raw, err = base64.RawStdEncoding.DecodeString(v); err != nil {
			return "", false
		}
	}
	if len(raw) > maxText || !utf8.Valid(raw) || !safeText(string(raw)) {
		return "", false
	}
	return stripInvisible(string(raw)), true
}

// safeText rejects control characters, newlines and tabs included.
func safeText(s string) bool {
	for _, c := range s {
		if unicode.IsControl(c) {
			return false
		}
	}
	return true
}

// stripInvisible removes bidi overrides and invisible formatting, which could
// make a message read differently from what it says.
func stripInvisible(s string) string {
	return strings.Map(func(c rune) rune {
		if unicode.Is(unicode.Cf, c) {
			return -1
		}
		return c
	}, s)
}
