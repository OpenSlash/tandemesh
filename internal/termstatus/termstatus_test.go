package termstatus

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

func TestParse(t *testing.T) {
	tests := []struct {
		name  string
		pairs string
		ok    bool
		want  domain.ProgramStatus
	}{
		{"blocked with everything", "state=blocked:kind=permission:app=claude-code:progress=40:msg=" + b64("Run rm -rf build?"),
			true, domain.ProgramStatus{State: "blocked", Kind: "permission", App: "claude-code", Msg: "Run rm -rf build?"}},
		{"unpadded base64", "state=done:title=" + strings.TrimRight(b64("ok"), "="), true, domain.ProgramStatus{State: "done", Title: "ok"}},
		{"child record", "state=working:id=build/test", true, domain.ProgramStatus{State: "working", ID: "build/test"}},
		{"whitespace and repeated key", " state = idle : state=error ", true, domain.ProgramStatus{State: "error"}},
		{"kind only on blocked", "state=working:kind=permission", true, domain.ProgramStatus{State: "working"}},
		{"unknown kind dropped", "state=blocked:kind=coffee", true, domain.ProgramStatus{State: "blocked"}},
		{"unknown key ignored", "state=idle:color=red", true, domain.ProgramStatus{State: "idle"}},
		{"malformed pair skipped", "state=idle:app=bad app", true, domain.ProgramStatus{State: "idle"}},
		{"clear", "state=clear:id=a", true, domain.ProgramStatus{State: "clear", ID: "a"}},
		{"bidi override stripped", "state=done:msg=" + b64("a‮b"), true, domain.ProgramStatus{State: "done", Msg: "ab"}},
		{"missing state", "app=x", false, domain.ProgramStatus{}},
		{"unknown state", "state=sleeping", false, domain.ProgramStatus{}},
		{"malformed id drops report", "state=idle:id=a//b", false, domain.ProgramStatus{}},
		{"id too deep", "state=idle:id=" + strings.Repeat("a/", 8) + "a", false, domain.ProgramStatus{}},
		{"bad base64", "state=done:msg=abcde", false, domain.ProgramStatus{}},
		{"value outside the charset skips the pair", "state=done:msg=!!!", true, domain.ProgramStatus{State: "done"}},
		{"newline in msg", "state=done:msg=" + b64("a\nb"), false, domain.ProgramStatus{}},
		{"msg too long", "state=done:msg=" + b64(strings.Repeat("x", maxMsgText+1)), false, domain.ProgramStatus{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Parse(tt.pairs)
			if ok != tt.ok {
				t.Fatalf("ok = %v, want %v", ok, tt.ok)
			}
			if !ok {
				return
			}
			tt.want.Progress, got.Progress = nil, nil
			if *got != tt.want {
				t.Errorf("got %+v, want %+v", *got, tt.want)
			}
		})
	}
}

func TestParseProgress(t *testing.T) {
	for pairs, want := range map[string]int{"state=working:progress=0": 0, "state=blocked:progress=100": 100} {
		r, ok := Parse(pairs)
		if !ok || r.Progress == nil || *r.Progress != want {
			t.Errorf("%s: got %+v", pairs, r)
		}
	}
	for _, pairs := range []string{"state=working:progress=101", "state=working:progress=x", "state=done:progress=50"} {
		if r, ok := Parse(pairs); !ok || r.Progress != nil {
			t.Errorf("%s: progress kept: %+v", pairs, r)
		}
	}
}

func TestFeedFindsSequencesAcrossChunks(t *testing.T) {
	stream := "hello \x1b]7501;state=working:app=cargo\x07 more \x1b]7501;?\x1b\\" +
		"\x1b]133;A\x07\x1b]0;title\x07\x1b]7501;state=done\x1b\\"
	for split := 0; split <= len(stream); split++ {
		var p Parser
		events := append(p.Feed([]byte(stream[:split])), p.Feed([]byte(stream[split:]))...)
		if len(events) != 4 {
			t.Fatalf("split %d: %d events: %+v", split, len(events), events)
		}
		if events[0].Report == nil || events[0].Report.App != "cargo" || !events[1].Probe || !events[2].Prompt ||
			events[3].Report == nil || events[3].Report.State != "done" {
			t.Fatalf("split %d: %+v", split, events)
		}
	}
}

func TestFeedDropsOversizedAndAbortedSequences(t *testing.T) {
	var p Parser
	long := "\x1b]7501;state=idle:x=" + strings.Repeat("a", maxSequence) + "\x07"
	aborted := "\x1b]7501;state=idle\x18"
	interrupted := "\x1b]7501;state=idle\x1b[0m"
	if events := p.Feed([]byte(long + aborted + interrupted + "\x1b]7501;state=error\x07")); len(events) != 1 ||
		events[0].Report.State != "error" {
		t.Fatalf("events = %+v", events)
	}
}

func TestValid(t *testing.T) {
	n := 120
	for _, r := range []domain.ProgramStatus{{State: "nope"}, {State: "idle", ID: "a b"}, {State: "idle", Progress: &n},
		{State: "done", Msg: "a\tb"}, {State: "done", Msg: "a‮b"}} {
		if Valid(r) {
			t.Errorf("Valid(%+v) = true", r)
		}
	}
	if !Valid(domain.ProgramStatus{State: "blocked", Kind: "question", App: "codex", Msg: "Which branch?"}) {
		t.Error("valid report refused")
	}
}

func FuzzFeed(f *testing.F) {
	f.Add([]byte("\x1b]7501;state=blocked:msg=" + b64("hi") + "\x07"))
	f.Add([]byte("\x1b]7501;?\x1b\\\x1b]133;A\x07"))
	f.Fuzz(func(t *testing.T, data []byte) {
		var p Parser
		for _, e := range p.Feed(data) {
			if e.Report != nil && !Valid(*e.Report) {
				t.Fatalf("Feed returned an invalid report: %+v", *e.Report)
			}
		}
	})
}
