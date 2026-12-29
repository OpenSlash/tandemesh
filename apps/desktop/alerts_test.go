package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	alertNow = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	allOn    = alertPrefs{Enabled: true, Sound: true, Done: true}
)

func keysOf(alerts []alert) []string {
	var keys []string
	for _, a := range alerts {
		keys = append(keys, a.key)
	}
	return keys
}

func TestAlertsInPicksWhatToTell(t *testing.T) {
	got := alertsIn(planeNews{
		Items: []attentionItem{
			{Reason: "approval", Ref: "a1", Title: "rm -rf build"},
			{Reason: "interrupted", Ref: "r1"},
			{Reason: "review", Ref: "r2", TaskID: "t1"},
			{Reason: "handed_back", Ref: "r5", TaskID: "t2"},
			{Reason: "direct", Ref: "direct:c1", ConversationID: "c1", Since: alertNow},
		},
		Work: []planeWork{
			{ID: "c2", Kind: "conversation", State: "completed", UpdatedAt: alertNow},
			{ID: "c3", Kind: "conversation", State: "working", UpdatedAt: alertNow},
			{ID: "c4", Kind: "conversation", State: "failed", UpdatedAt: alertNow},
			{ID: "term", Kind: "terminal", State: "completed", UpdatedAt: alertNow},
		},
		Notices: []planeNotice{{ID: "n1", Type: "run.succeeded", Link: "/tasks/t1"}, {ID: "n2", Type: "terminal.error"}, {ID: "n3", Type: "run.handed_back", Link: "/tasks/t2"}},
	})
	var lines []string
	for _, a := range got {
		line := a.kind
		if a.urgent {
			line += "!"
		}
		lines = append(lines, line)
	}
	if want := []string{"approval!", "review", "handed_back!", "direct!", "answered", "failed!", "done", "failed!"}; !slices.Equal(lines, want) {
		t.Fatalf("got %v, want %v", lines, want)
	}
	raw, _ := json.Marshal(got[0].open)
	if strings.Contains(string(raw), "rm -rf") {
		t.Errorf("the payload carries the title: %s", raw)
	}
}

// Every kind has words in every language; TestDesktopTextComplete covers the
// other languages.
func TestAlertKindsHaveWords(t *testing.T) {
	for _, kind := range []string{"approval", "question", "confirm", "terminal", "direct", "paused", "failed", "review", "handed_back", "done", "recovered", "answered", "open"} {
		if desktopText["en"]["alert."+kind] == "" {
			t.Errorf("no words for %q", kind)
		}
	}
}

func TestTrackerTellsOnlyWhatIsNew(t *testing.T) {
	var tr alertTracker
	old, fresh := alert{key: "old", urgent: true}, alert{key: "new", urgent: true}
	if show, _ := tr.update([]alert{old}, false, allOn, alertNow); len(show) != 0 {
		t.Fatalf("told what was there at the start: %v", keysOf(show))
	}
	if show, _ := tr.update([]alert{old, fresh}, false, allOn, alertNow); !slices.Equal(keysOf(show), []string{"new"}) {
		t.Fatalf("got %v", keysOf(show))
	}
	if show, _ := tr.update([]alert{old, fresh}, false, allOn, alertNow); len(show) != 0 {
		t.Fatalf("told twice: %v", keysOf(show))
	}
	_, withdraw := tr.update([]alert{old}, false, allOn, alertNow)
	if !slices.Equal(withdraw, []string{"new"}) {
		t.Fatalf("withdrew %v", withdraw)
	}
	// A machine that drops out and comes back reports the same things.
	if show, _ := tr.update([]alert{old, fresh}, false, allOn, alertNow.Add(time.Minute)); len(show) != 0 {
		t.Fatalf("told again: %v", keysOf(show))
	}
}

func TestTrackerIsQuietWhileWatched(t *testing.T) {
	var tr alertTracker
	tr.update(nil, false, allOn, alertNow)
	seen := []alert{{key: "seen", urgent: true}}
	if show, _ := tr.update(seen, true, allOn, alertNow); len(show) != 0 {
		t.Fatalf("told while the window is in front: %v", keysOf(show))
	}
	if show, _ := tr.update(seen, false, allOn, alertNow); len(show) != 0 {
		t.Fatalf("told what was seen: %v", keysOf(show))
	}
	both := append(seen, alert{key: "asks", urgent: true}, alert{key: "done"})
	tr.update(both, false, allOn, alertNow)
	if _, withdraw := tr.update(both, true, allOn, alertNow); !slices.Equal(withdraw, []string{"done"}) {
		t.Fatalf("looking withdrew %v, want only the result", withdraw)
	}
}

func TestTrackerLeavesOutFinishedWork(t *testing.T) {
	var tr alertTracker
	tr.update(nil, false, defaultAlertPrefs, alertNow)
	current := []alert{{key: "done"}, {key: "failed", urgent: true}}
	if show, _ := tr.update(current, false, defaultAlertPrefs, alertNow); !slices.Equal(keysOf(show), []string{"failed"}) {
		t.Fatalf("got %v", keysOf(show))
	}
	// Turning it on later does not bring up what came before.
	if show, _ := tr.update(current, false, allOn, alertNow); len(show) != 0 {
		t.Fatalf("got %v", keysOf(show))
	}
}

func TestTrackerTellsOneResultOnce(t *testing.T) {
	var tr alertTracker
	tr.update(nil, false, allOn, alertNow)
	review, notice := alert{key: "review", about: "/tasks/t1"}, alert{key: "notice", about: "/tasks/t1"}
	if show, _ := tr.update([]alert{notice}, false, allOn, alertNow); len(show) != 1 {
		t.Fatalf("got %v", keysOf(show))
	}
	if show, _ := tr.update([]alert{review, notice}, false, allOn, alertNow.Add(alertInterval)); len(show) != 0 {
		t.Fatalf("told the same result again: %v", keysOf(show))
	}
	next := alert{key: "review 2", about: "/tasks/t1"}
	if show, _ := tr.update([]alert{review, notice, next}, false, allOn, alertNow.Add(time.Hour/2)); !slices.Equal(keysOf(show), []string{"review 2"}) {
		t.Fatalf("got %v", keysOf(show))
	}
}

// A task handed back right after a review of the same task is still told:
// it waits on the person.
func TestTrackerTellsAHandBackAfterAReview(t *testing.T) {
	var tr alertTracker
	tr.update(nil, false, allOn, alertNow)
	review := alertsIn(planeNews{Items: []attentionItem{{Reason: "review", Ref: "r1", TaskID: "t1"}}})
	if show, _ := tr.update(review, false, allOn, alertNow); len(show) != 1 {
		t.Fatalf("got %v", keysOf(show))
	}
	handedBack := alertsIn(planeNews{
		Items:   []attentionItem{{Reason: "handed_back", Ref: "r2", TaskID: "t1"}},
		Notices: []planeNotice{{ID: "n2", Type: "run.handed_back", Link: "/tasks/t1"}},
	})
	if show, _ := tr.update(handedBack, false, allOn, alertNow.Add(alertInterval)); !slices.Equal(keysOf(show), []string{"handed_back:r2"}) {
		t.Fatalf("got %v", keysOf(show))
	}
}

type fakeSink struct {
	mu     sync.Mutex
	shown  []string
	gone   []string
	badges []int
}

func (f *fakeSink) show(a alert, title, body string, sound bool) error {
	line := a.key + "|" + body
	if sound {
		line += "|sound"
	}
	f.shown = append(f.shown, line)
	return nil
}
func (f *fakeSink) withdraw(key string)    { f.gone = append(f.gone, key) }
func (f *fakeSink) badge(count int)        { f.badges = append(f.badges, count) }
func (f *fakeSink) permission(bool) string { return alertsAllowed }

func TestAlertsFollowThePlane(t *testing.T) {
	var items []attentionItem
	plane := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/api/v1/attention" {
			writeJSON(w, http.StatusOK, map[string]any{"items": items, "work": []any{}})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"notifications": []any{}})
	}))
	defer plane.Close()
	target, _ := url.Parse(plane.URL)
	rt := &planeRuntime{target: target, auth: "Bearer secret", cfg: planeConfig{Mode: "local"}}
	sink := &fakeSink{}
	a := newAlerts(t.TempDir(), rt, sink)
	a.watching = func() bool { return false }

	a.look(context.Background())
	items = []attentionItem{{Reason: "approval", Ref: "1", Title: "git push"}, {Reason: "question", Ref: "2", Title: "Which one?"}}
	a.look(context.Background())
	hint := text("alert.open")
	if want := []string{"approval:1|" + hint + "|sound", "question:2|" + hint}; !slices.Equal(sink.shown, want) {
		t.Fatalf("shown %v, want %v", sink.shown, want)
	}

	req := httptest.NewRequest(http.MethodPut, "/desktop/alerts", strings.NewReader(`{"enabled":true,"sound":false,"titles":true}`))
	req.Header.Set("X-Tandemesh-Desktop", "1")
	res := httptest.NewRecorder()
	a.ServeHTTP(res, req)
	if want := `"permission":"allowed"`; res.Code != http.StatusOK || !strings.Contains(res.Body.String(), want) {
		t.Fatalf("PUT: %d %s", res.Code, res.Body)
	}
	if got, want := loadAlertPrefs(a.dataDir), (alertPrefs{Enabled: true, Titles: true}); got != want {
		t.Fatalf("saved %+v, want %+v", got, want)
	}
	items = []attentionItem{{Reason: "approval", Ref: "3", Title: "git push"}}
	a.look(context.Background())
	if got := sink.shown[len(sink.shown)-1]; got != "approval:3|git push" {
		t.Fatalf("got %q", got)
	}
	slices.Sort(sink.gone)
	if !slices.Equal(sink.gone, []string{"approval:1", "question:2"}) {
		t.Fatalf("withdrew %v", sink.gone)
	}

	// Off takes everything back.
	a.prefs.Enabled = false
	a.look(context.Background())
	if !slices.Equal(sink.badges, []int{2, 1, 0}) || !slices.Contains(sink.gone, "approval:3") {
		t.Fatalf("badges %v, withdrew %v", sink.badges, sink.gone)
	}
}

func TestAlertSettingsRefuseOtherPages(t *testing.T) {
	a := newAlerts(t.TempDir(), &planeRuntime{}, &fakeSink{})
	res := httptest.NewRecorder()
	a.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/desktop/alerts", nil))
	if res.Code != http.StatusForbidden {
		t.Fatalf("got %d", res.Code)
	}
}

func TestOpenScriptTakesOnlyJSON(t *testing.T) {
	if openScript(`{}); alert(1`) != "" || openScript("") != "" {
		t.Error("ran something that is not a payload")
	}
	if !strings.Contains(openScript(`{"item":{}}`), `detail: {"item":{}}`) {
		t.Error("payload missing")
	}
}
