package main

import (
	"encoding/json"
	"strings"
	"time"
)

// alertPrefs is what the person wants to hear about, as chosen in Settings.
type alertPrefs struct {
	Enabled bool `json:"enabled"`
	Sound   bool `json:"sound"`
	// Done also tells of work that finished and waits on nobody.
	Done bool `json:"done"`
	// Titles shows what an alert is about. Off by default: an alert can
	// appear on a locked screen, and a title may quote a command or a ticket.
	Titles bool `json:"titles"`
}

var defaultAlertPrefs = alertPrefs{Enabled: true, Sound: true}

// alert is one thing to tell the person through the system.
type alert struct {
	// key is the same for as long as it is the same event.
	key string
	// kind picks the words: alert.<kind> in locales.
	kind  string
	title string
	// urgent alerts wait on the person or report a failure. The others only
	// tell that work is done, and make no sound.
	urgent bool
	// about is the page a result is read on. The plane can report one result
	// both as a notification and as work to review.
	about string
	// open is what the panel needs to go there: an attention item or a
	// notification, without its text.
	open alertOpen
}

type alertOpen struct {
	Item   *attentionItem `json:"item,omitempty"`
	Notice *planeNotice   `json:"notice,omitempty"`
}

// attentionItem and the types below are the parts of the plane's answers
// alerts are made from (see api/openapi.yaml).
type attentionItem struct {
	Reason         string    `json:"reason"`
	Ref            string    `json:"ref"`
	Since          time.Time `json:"since"`
	WorkspaceID    string    `json:"workspaceId"`
	RunID          string    `json:"runId,omitempty"`
	SessionID      string    `json:"sessionId,omitempty"`
	TaskID         string    `json:"taskId,omitempty"`
	ConversationID string    `json:"conversationId,omitempty"`
	TerminalID     string    `json:"terminalId,omitempty"`
	Title          string    `json:"title,omitempty"`
}

type planeWork struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	Kind        string    `json:"kind"`
	State       string    `json:"state"`
	Title       string    `json:"title"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type planeNotice struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspaceId"`
	Type        string `json:"type"`
	Title       string `json:"title,omitempty"`
	Link        string `json:"link,omitempty"`
}

type planeNews struct {
	Items   []attentionItem
	Work    []planeWork
	Notices []planeNotice
}

// alertsIn lists what the news holds that is worth an alert, waiting work
// first.
func alertsIn(news planeNews) []alert {
	var out []alert
	for _, item := range news.Items {
		a := alert{key: item.Reason + ":" + item.Ref, kind: item.Reason, title: item.Title, urgent: true}
		switch item.Reason {
		case "approval", "question", "confirm", "terminal", "failed", "paused":
		case "direct":
			// The ref names the conversation, which can ask again.
			a.key += ":" + item.Since.UTC().Format(time.RFC3339Nano)
		case "review":
			a.urgent, a.about = false, "/tasks/"+item.TaskID
		case "handed_back":
			// Its own alert, not one result of the task: an earlier review
			// of the same task must not hide it. Its notice is left out below.
		default:
			continue // interrupted work goes on by itself
		}
		item.Title = ""
		a.open.Item = &item
		out = append(out, a)
	}
	for _, w := range news.Work {
		if w.Kind != "conversation" || w.State != "completed" && w.State != "failed" {
			continue
		}
		a := alert{key: "turn:" + w.ID + ":" + w.UpdatedAt.UTC().Format(time.RFC3339Nano), kind: "answered", title: w.Title}
		if w.State == "failed" {
			a.kind, a.urgent = "failed", true
		}
		a.open.Item = &attentionItem{Reason: "direct", Ref: w.ID, WorkspaceID: w.WorkspaceID, ConversationID: w.ID, Since: w.UpdatedAt}
		out = append(out, a)
	}
	for _, n := range news.Notices {
		if n.Type == "run.handed_back" {
			continue // the waiting item already says it, urgently
		}
		a := alert{key: "notice:" + n.ID, kind: "done", title: n.Title, about: n.Link}
		switch n.Type {
		case "automation.recovered":
			a.kind = "recovered"
		case "terminal.error":
			a.kind, a.urgent = "failed", true
		}
		n.Title = ""
		a.open.Notice = &n
		out = append(out, a)
	}
	return out
}

const (
	// alertMemory outlasts a machine that drops out and comes back, which
	// takes what it reports off the plane for a while.
	alertMemory = time.Hour
	// sameResult is how far apart the two reports of one result can be read.
	sameResult = time.Minute
)

// alertTracker decides which alerts are new and which no longer apply.
type alertTracker struct {
	started bool
	seen    map[string]time.Time
	results map[string]time.Time
	// shown maps the alerts on screen to whether they are urgent.
	shown map[string]bool
}

// update takes everything that is current. What was there at the first look
// is old news, and what comes up while the person looks at the window is seen
// there. withdraw is what was dealt with since.
func (t *alertTracker) update(current []alert, watching bool, prefs alertPrefs, now time.Time) (show []alert, withdraw []string) {
	if t.seen == nil {
		t.seen, t.results, t.shown = map[string]time.Time{}, map[string]time.Time{}, map[string]bool{}
	}
	present := map[string]bool{}
	for _, a := range current {
		present[a.key] = true
		_, known := t.seen[a.key]
		t.seen[a.key] = now
		if known || !t.started || watching || !a.urgent && !prefs.Done {
			continue
		}
		if strings.HasPrefix(a.about, "/tasks/") {
			if last, ok := t.results[a.about]; ok && now.Sub(last) < sameResult {
				continue
			}
			t.results[a.about] = now
		}
		t.shown[a.key] = a.urgent
		show = append(show, a)
	}
	for key, urgent := range t.shown {
		// A result is read by looking; what waits stays until it is answered.
		if !present[key] || watching && !urgent {
			delete(t.shown, key)
			withdraw = append(withdraw, key)
		}
	}
	for key, last := range t.seen {
		if now.Sub(last) > alertMemory {
			delete(t.seen, key)
		}
	}
	for about, last := range t.results {
		if now.Sub(last) > sameResult {
			delete(t.results, about)
		}
	}
	t.started = true
	return show, withdraw
}

// openScript has the panel go where the alert points.
func openScript(payload string) string {
	if !json.Valid([]byte(payload)) {
		return ""
	}
	return "window.dispatchEvent(new CustomEvent('tandemesh:alert', { detail: " + payload + " }))"
}
