// Package sendonly is the template for chat platforms Tandemesh only posts
// to: reminders and approval cards whose buttons open signed links. A
// service supplies its connect fields and how to post; the template fills
// the chat profile's slots.
package sendonly

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// Message is what a service posts: plain text, or an approval card.
type Message struct {
	Text     string
	Approval *integration.ApprovalCard
}

// Service describes one send-only platform.
type Service struct {
	ID, Name string
	Auth     integration.AuthKind
	Fields   []integration.ConfigField
	// Ready reports whether cred names somewhere to post; without it
	// fan-out skips the platform quietly.
	Ready func(cred integration.Credential) bool
	// Check validates cred without posting.
	Check func(ctx context.Context, c *http.Client, cred integration.Credential) error
	// Post sends m and returns a reference Edit accepts, or "".
	Post func(ctx context.Context, c *http.Client, cred integration.Credential, m Message) (string, error)
	// Edit replaces a posted message's text; nil when the platform cannot.
	Edit func(ctx context.Context, c *http.Client, cred integration.Credential, ref, text string) error
}

type adapter struct {
	s      Service
	client *http.Client
}

// New builds the integration for s. client may be nil.
func New(s Service, client *http.Client) *integration.Integration {
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	a := &adapter{s: s, client: client}
	return &integration.Integration{
		Manifest: integration.Manifest{
			ID:           s.ID,
			Name:         s.Name,
			Kind:         integration.KindChat,
			Auth:         s.Auth,
			Capabilities: []integration.Capability{integration.CapSend, integration.CapApprove},
			ConfigFields: s.Fields,
		},
		Chat:     a,
		Approver: a,
		Probe:    a,
	}
}

func (a *adapter) Probe(ctx context.Context, cred integration.Credential) error {
	return a.s.Check(ctx, a.client, cred)
}

func (a *adapter) Send(ctx context.Context, cred integration.Credential, msg integration.ChatMessage) (string, error) {
	if !a.s.Ready(cred) {
		return "", integration.ErrNotConfigured
	}
	return a.s.Post(ctx, a.client, cred, Message{Text: msg.Text})
}

func (a *adapter) Update(ctx context.Context, cred integration.Credential, ref string, msg integration.ChatMessage) error {
	if a.s.Edit == nil {
		return integration.ErrUnsupported
	}
	return a.s.Edit(ctx, a.client, cred, ref, msg.Text)
}

func (a *adapter) RequestApproval(ctx context.Context, cred integration.Credential, card integration.ApprovalCard) (string, error) {
	if !a.s.Ready(cred) {
		return "", integration.ErrNotConfigured
	}
	return a.s.Post(ctx, a.client, cred, Message{Text: CardText(card), Approval: &card})
}

// CardText is an approval card as plain text, for platforms without cards.
func CardText(card integration.ApprovalCard) string {
	text := fmt.Sprintf("Approval needed: %s\n%s", card.Tool, card.Command)
	if card.Risk != "" {
		text += "\nRisk: " + card.Risk
	}
	return text
}

// PublicURL reports whether link can be opened from outside this computer;
// some platforms refuse buttons that point at localhost or a private address.
func PublicURL(link string) bool {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" {
		return false
	}
	host := u.Hostname()
	return host != "localhost" && !strings.HasSuffix(host, ".local") && !privateIP(host)
}

// Do sends a request and returns the response body, failing on a non-2xx
// status with the platform's reply in the error.
func Do(c *http.Client, req *http.Request) ([]byte, error) {
	resp, err := c.Do(req)
	if err != nil {
		// Webhook URLs and bot tokens are secrets, and transport errors
		// repeat the URL; keep only its host.
		var ue *url.Error
		if errors.As(err, &ue) {
			ue.URL = req.URL.Scheme + "://" + req.URL.Host + "/…"
		}
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		return body, &StatusError{Code: resp.StatusCode, Body: strings.TrimSpace(string(body))}
	}
	return body, nil
}

// JSON sends body as JSON and decodes the reply into out when out is not nil.
func JSON(ctx context.Context, c *http.Client, method, endpoint string, body, out any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	reply, err := Do(c, req)
	if err != nil || out == nil {
		return err
	}
	return json.Unmarshal(reply, out)
}

// Clip shortens s to n runes, marking the cut.
func Clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// StatusError is a non-2xx reply.
type StatusError struct {
	Code int
	Body string
}

func (e *StatusError) Error() string {
	if len(e.Body) > 200 {
		return fmt.Sprintf("status %d: %s…", e.Code, e.Body[:200])
	}
	return fmt.Sprintf("status %d: %s", e.Code, e.Body)
}

// IsStatus reports whether err is a reply with the given status.
func IsStatus(err error, code int) bool {
	var s *StatusError
	return errors.As(err, &s) && s.Code == code
}

func privateIP(host string) bool {
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() ||
		netip.MustParsePrefix("100.64.0.0/10").Contains(ip) // Tailscale and other CGNAT
}
