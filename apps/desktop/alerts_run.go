package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/dock"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

const alertInterval = 5 * time.Second

// alertSink is the system's side of alerts, replaced in tests.
type alertSink interface {
	show(a alert, title, body string, sound bool) error
	withdraw(key string)
	badge(count int)
	// permission asks the person when ask is set and they were not asked yet.
	permission(ask bool) string
}

// What the system lets the app do.
const (
	alertsAllowed     = "allowed"
	alertsDenied      = "denied"
	alertsUnavailable = "unavailable"
)

// alerts tells the person through the system what happens while they are not
// looking at the window. It asks the plane itself rather than leave that to
// the web panel: macOS suspends a page nobody sees, and its web view has no
// web notifications.
type alerts struct {
	dataDir  string
	rt       *planeRuntime
	sink     alertSink
	watching func() bool
	client   *http.Client

	mu      sync.Mutex
	prefs   alertPrefs
	tracker alertTracker
	source  string
	count   int
	asked   bool
	lastErr string
}

func newAlerts(dataDir string, rt *planeRuntime, sink alertSink) *alerts {
	return &alerts{dataDir: dataDir, rt: rt, sink: sink, prefs: loadAlertPrefs(dataDir), client: &http.Client{Timeout: 15 * time.Second}}
}

func alertPrefsPath(dataDir string) string { return filepath.Join(dataDir, "alerts.json") }

func loadAlertPrefs(dataDir string) alertPrefs {
	prefs := defaultAlertPrefs
	raw, err := os.ReadFile(alertPrefsPath(dataDir))
	if err != nil {
		return prefs
	}
	if err := json.Unmarshal(raw, &prefs); err != nil {
		log.Printf("alerts: settings: %v", err)
		return defaultAlertPrefs
	}
	return prefs
}

// run looks for news until ctx ends, from when the system can show it: the
// plane can be up first, and what it says then would be lost. watching tells
// whether the person has the window in front.
func (a *alerts) run(ctx context.Context, ready <-chan struct{}, watching func() bool) {
	a.watching = watching
	select {
	case <-ctx.Done():
		return
	case <-ready:
	}
	for {
		a.look(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(alertInterval):
		}
	}
}

func (a *alerts) look(ctx context.Context) {
	a.mu.Lock()
	prefs := a.prefs
	a.mu.Unlock()
	target, host, auth, _ := a.rt.current()
	if !prefs.Enabled || target == nil {
		a.reset("")
		return
	}
	news, err := a.fetch(ctx, strings.TrimRight(target.String(), "/"), host, auth)
	if err != nil {
		// The plane may be restarting or out of reach; the page says so.
		// What is on screen stays, since nothing says it was dealt with.
		a.logOnce(err)
		return
	}
	// The local plane's port can change with a restart, its news does not.
	source := host
	if a.rt.local() {
		source = "local"
	}
	a.reset(source)
	watching := a.watching()
	a.mu.Lock()
	ask := !a.asked
	a.asked = true
	show, withdraw := a.tracker.update(alertsIn(news), watching, prefs, time.Now())
	badge := a.count != len(news.Items)
	a.count = len(news.Items)
	a.mu.Unlock()
	if ask {
		go a.sink.permission(true)
	}
	if badge {
		a.sink.badge(len(news.Items))
	}
	for _, key := range withdraw {
		a.sink.withdraw(key)
	}
	sound := prefs.Sound
	for _, one := range show {
		title, body := alertText(one, prefs.Titles)
		if err := a.sink.show(one, title, body, sound && one.urgent); err != nil {
			a.logOnce(err)
			continue
		}
		if one.urgent {
			sound = false // once for all that came together
		}
	}
	if len(show) == 0 {
		a.mu.Lock()
		a.lastErr = ""
		a.mu.Unlock()
	}
}

// reset forgets everything when alerts now come from another plane, or none.
func (a *alerts) reset(source string) {
	a.mu.Lock()
	if a.source == source {
		a.mu.Unlock()
		return
	}
	shown, count := a.tracker.shown, a.count
	a.tracker, a.source, a.count = alertTracker{}, source, 0
	a.mu.Unlock()
	for key := range shown {
		a.sink.withdraw(key)
	}
	if count != 0 {
		a.sink.badge(0)
	}
}

func (a *alerts) logOnce(err error) {
	a.mu.Lock()
	repeated := a.lastErr == err.Error()
	a.lastErr = err.Error()
	a.mu.Unlock()
	if !repeated {
		log.Printf("alerts: %v", err)
	}
}

func alertText(a alert, titles bool) (title, body string) {
	title = text("alert." + a.kind)
	if titles {
		return title, strings.TrimSpace(a.title)
	}
	return title, text("alert.open")
}

func (a *alerts) fetch(ctx context.Context, base, host, auth string) (planeNews, error) {
	var attention struct {
		Items []attentionItem `json:"items"`
		Work  []planeWork     `json:"work"`
	}
	if err := a.get(ctx, base+"/api/v1/attention?direct=1&mine=1&workspace=all", host, auth, &attention); err != nil {
		return planeNews{}, err
	}
	var notices struct {
		Notifications []planeNotice `json:"notifications"`
	}
	if err := a.get(ctx, base+"/api/v1/notifications?workspaceId=all&unread=1&limit=50", host, auth, &notices); err != nil {
		return planeNews{}, err
	}
	return planeNews{Items: attention.Items, Work: attention.Work, Notices: notices.Notifications}, nil
}

func (a *alerts) get(ctx context.Context, url, host, auth string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Host = host
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return fmt.Errorf("ask the plane for news: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ask the plane for news: HTTP %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(out); err != nil {
		return fmt.Errorf("read the plane's news: %w", err)
	}
	return nil
}

type alertStatus struct {
	alertPrefs
	// Permission is allowed, denied or unavailable.
	Permission string `json:"permission"`
}

// ServeHTTP reads or changes the alert settings.
func (a *alerts) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Tandemesh-Desktop") != "1" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodPut {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if r.Method == http.MethodPut {
		var prefs alertPrefs
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&prefs); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		raw, err := json.Marshal(prefs)
		if err == nil {
			err = os.WriteFile(alertPrefsPath(a.dataDir), raw, 0o600)
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		a.mu.Lock()
		a.prefs = prefs
		a.mu.Unlock()
	}
	a.mu.Lock()
	prefs := a.prefs
	a.mu.Unlock()
	writeJSON(w, http.StatusOK, alertStatus{alertPrefs: prefs, Permission: a.sink.permission(false)})
}

// systemAlerts shows alerts through Wails. It is a service of the app for its
// startup only: a system without notifications must not keep the app from
// starting, which an error from the Wails service itself would.
type systemAlerts struct {
	notes *notifications.NotificationService
	dock  *dock.DockService

	// ready is closed once the services had their chance to start.
	ready chan struct{}

	mu      sync.Mutex
	notesUp bool
	dockUp  bool
}

func newSystemAlerts() *systemAlerts {
	return &systemAlerts{notes: notifications.New(), dock: dock.New(), ready: make(chan struct{})}
}

// ServiceStartup runs once the system's app object exists.
func (s *systemAlerts) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	notesErr, dockErr := s.notes.ServiceStartup(ctx, options), s.dock.ServiceStartup(ctx, options)
	if notesErr != nil {
		log.Printf("alerts: %v", notesErr)
	}
	if dockErr != nil {
		log.Printf("alerts: badge: %v", dockErr)
	}
	s.mu.Lock()
	s.notesUp, s.dockUp = notesErr == nil, dockErr == nil
	s.mu.Unlock()
	close(s.ready)
	return nil
}

func (s *systemAlerts) ServiceShutdown() error {
	s.mu.Lock()
	notesUp, dockUp := s.notesUp, s.dockUp
	s.notesUp, s.dockUp = false, false
	s.mu.Unlock()
	if notesUp {
		if err := s.notes.ServiceShutdown(); err != nil {
			log.Printf("alerts: %v", err)
		}
	}
	if dockUp {
		if err := s.dock.ServiceShutdown(); err != nil {
			log.Printf("alerts: badge: %v", err)
		}
	}
	return nil
}

func (s *systemAlerts) up() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.notesUp
}

// onOpen calls open with the payload of an alert the person clicked.
func (s *systemAlerts) onOpen(open func(payload string)) {
	s.notes.OnNotificationResponse(func(result notifications.NotificationResult) {
		if result.Error != nil {
			log.Printf("alerts: %v", result.Error)
			return
		}
		payload, _ := result.Response.UserInfo["open"].(string)
		// Called on the main thread on macOS, which opening waits for.
		go open(payload)
	})
}

func (s *systemAlerts) show(a alert, title, body string, sound bool) error {
	if !s.up() {
		return nil
	}
	payload, err := json.Marshal(a.open)
	if err != nil {
		return err
	}
	return s.notes.SendNotification(notifications.NotificationOptions{
		ID: a.key, Title: title, Body: body,
		Data:  map[string]any{"open": string(payload)},
		Sound: &notifications.NotificationSound{Silent: !sound},
	})
}

func (s *systemAlerts) withdraw(key string) {
	if !s.up() {
		return
	}
	// Windows keeps it: there the person clears it, or its time runs out.
	if err := s.notes.RemoveDeliveredNotification(key); err != nil {
		log.Printf("alerts: withdraw: %v", err)
	}
}

func (s *systemAlerts) badge(count int) {
	s.mu.Lock()
	up := s.dockUp
	s.mu.Unlock()
	if !up {
		return
	}
	var err error
	if count == 0 {
		err = s.dock.RemoveBadge()
	} else {
		label := strconv.Itoa(count)
		if count > 99 {
			label = "99+"
		}
		err = s.dock.SetBadge(label)
	}
	if err != nil {
		log.Printf("alerts: badge: %v", err)
	}
}

func (s *systemAlerts) permission(ask bool) string {
	if !s.up() {
		return alertsUnavailable
	}
	check := s.notes.CheckNotificationAuthorization
	if ask {
		check = s.notes.RequestNotificationAuthorization
	}
	allowed, err := check()
	if err != nil {
		log.Printf("alerts: permission: %v", err)
	}
	if !allowed {
		return alertsDenied
	}
	return alertsAllowed
}
