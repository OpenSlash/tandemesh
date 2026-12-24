// Package config loads runtime configuration from environment variables.
// Every value has a working default except the master key, which is only
// required when credentials are stored.
package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Config is the control-plane configuration.
type Config struct {
	Listen         string
	Profile        string
	PublicURL      string
	OAuthRedirect  string
	AuthMode       string
	AdminPassword  string
	LocalToken     string
	WritebackState bool
	DBPath         string
	MasterKey      string

	RunTimeout  time.Duration
	LeaseTTL    time.Duration
	MaxAttempts int
	// ResumeGrace is how long a run lost without notice waits for its
	// machine to continue its agent session before starting fresh.
	ResumeGrace           time.Duration
	MaxActivePerWorkspace int
	MaxActivePerAgent     int
	JoinToken             string
	AgentdReleaseURL      string
	SkillMarketFile       string
	SkillMarketURL        string
	// PluginDir holds integration plugin executables; empty means a
	// plugins directory next to the database.
	PluginDir              string
	GitHubWebhookSecret    string
	GitHubAppID            string
	GitHubAppSlug          string
	GitHubAppPrivateKey    string
	GitHubAppWebhookSecret string
	AppURL                 string
	GitHubAPIURL           string
	JiraAPIURL             string
	GitLabWebhookSecret    string
	PlaneWebhookSecret     string
	AllowInsecure          bool
	// OAuthClients holds OAuth apps set as TANDEMESH_<PROVIDER>_CLIENT_ID and
	// TANDEMESH_<PROVIDER>_CLIENT_SECRET, keyed by provider id.
	OAuthClients        map[string]OAuthClient
	LinearWebhookSecret string
	JiraWebhookSecret   string
	SlackSigningSecret  string
	ApprovalKey         string
	User                string
	SessionKey          string
	AllowHeaderAuth     bool
	// MobilePairingCode is a fixed, reusable pairing code, for a plane that
	// app store reviewers pair with. Empty disables it.
	MobilePairingCode string

	// LocalRebuild drops locally derived tables on start (TANDEMESH_LOCAL_REBUILD=1).
	LocalRebuild bool
	// AttachmentDir caches downloaded task attachments; empty means next to the DB.
	AttachmentDir   string
	SyncInterval    time.Duration
	PRSyncInterval  time.Duration
	WebhookDebounce time.Duration
	// WebhookRequireSecret rejects unsigned webhooks unless a per-connection or
	// adapter webhook secret is configured. Defaults to true for the public
	// profile and false for local unless set explicitly.
	WebhookRequireSecret bool
	ImportConcurrency    int

	// Tailscale runs an embedded tailnet node next to the normal listener.
	Tailscale Tailscale
}

// Tailscale configures the embedded tailnet node (TANDEMESH_TAILSCALE_*).
type Tailscale struct {
	Enabled    bool
	Hostname   string
	Dir        string
	AuthKey    string
	ControlURL string
	HTTPS      bool
	// Funnel opens the plane's webhook paths, and only those, to the
	// internet through Tailscale Funnel.
	Funnel bool
	// FunnelGuests opens the guest API the same way.
	FunnelGuests bool
}

// DefaultJoinToken lets a loopback development plane accept a local agent
// without setup. It is public, so the plane refuses it on other interfaces.
const DefaultJoinToken = "dev-join-token"

// Load reads configuration from the environment.
func Load() Config {
	cfg := Config{
		Listen:                 env("TANDEMESH_LISTEN", "127.0.0.1:8080"),
		Profile:                env("TANDEMESH_PROFILE", "local"),
		PublicURL:              env("TANDEMESH_PUBLIC_URL", ""),
		OAuthRedirect:          env("TANDEMESH_OAUTH_REDIRECT", "auto"),
		AuthMode:               env("TANDEMESH_AUTH", "none"),
		LocalToken:             env("TANDEMESH_LOCAL_TOKEN", ""),
		AdminPassword:          env("TANDEMESH_ADMIN_PASSWORD", ""),
		WritebackState:         env("TANDEMESH_WRITEBACK_STATE", "") == "1",
		DBPath:                 env("TANDEMESH_DB_PATH", defaultDBPath()),
		MasterKey:              env("TANDEMESH_MASTER_KEY", ""),
		RunTimeout:             duration("TANDEMESH_RUN_TIMEOUT", 30*time.Minute),
		LeaseTTL:               duration("TANDEMESH_LEASE_TTL", 30*time.Second),
		MaxAttempts:            integer("TANDEMESH_MAX_ATTEMPTS", 3),
		ResumeGrace:            duration("TANDEMESH_RESUME_GRACE", 10*time.Minute),
		MaxActivePerWorkspace:  integer("TANDEMESH_MAX_ACTIVE_PER_WORKSPACE", 0),
		MaxActivePerAgent:      integer("TANDEMESH_MAX_ACTIVE_PER_AGENT", 0),
		JoinToken:              env("TANDEMESH_JOIN_TOKEN", DefaultJoinToken),
		AgentdReleaseURL:       env("TANDEMESH_AGENTD_RELEASE_URL", "https://github.com/OpenSlash/tandemesh/releases/download"),
		SkillMarketFile:        env("TANDEMESH_SKILL_MARKET_FILE", ""),
		SkillMarketURL:         env("TANDEMESH_SKILL_MARKET_URL", ""),
		PluginDir:              env("TANDEMESH_PLUGIN_DIR", ""),
		GitHubWebhookSecret:    env("TANDEMESH_GITHUB_WEBHOOK_SECRET", ""),
		LinearWebhookSecret:    env("TANDEMESH_LINEAR_WEBHOOK_SECRET", ""),
		JiraWebhookSecret:      env("TANDEMESH_JIRA_WEBHOOK_SECRET", ""),
		GitHubAppID:            env("TANDEMESH_GITHUB_APP_ID", ""),
		GitHubAppSlug:          env("TANDEMESH_GITHUB_APP_SLUG", ""),
		GitHubAppPrivateKey:    env("TANDEMESH_GITHUB_APP_PRIVATE_KEY", ""),
		GitHubAppWebhookSecret: env("TANDEMESH_GITHUB_APP_WEBHOOK_SECRET", ""),
		AppURL:                 env("TANDEMESH_APP_URL", ""),
		GitHubAPIURL:           "https://api.github.com",
		JiraAPIURL:             "https://api.atlassian.com",
		GitLabWebhookSecret:    env("TANDEMESH_GITLAB_WEBHOOK_SECRET", ""),
		PlaneWebhookSecret:     env("TANDEMESH_PLANE_WEBHOOK_SECRET", ""),
		AllowInsecure:          env("TANDEMESH_ALLOW_INSECURE", "") == "1",
		OAuthClients:           oauthClients(os.Environ()),
		SlackSigningSecret:     env("TANDEMESH_SLACK_SIGNING_SECRET", ""),
		ApprovalKey:            env("TANDEMESH_APPROVAL_KEY", env("TANDEMESH_JOIN_TOKEN", DefaultJoinToken)),
		User:                   env("TANDEMESH_USER", "me"),
		SessionKey:             env("TANDEMESH_SESSION_KEY", env("TANDEMESH_APPROVAL_KEY", env("TANDEMESH_JOIN_TOKEN", DefaultJoinToken))),
		AllowHeaderAuth:        env("TANDEMESH_ALLOW_HEADER_AUTH", "on") == "on",
		MobilePairingCode:      env("TANDEMESH_MOBILE_PAIRING_CODE", ""),
		LocalRebuild:           env("TANDEMESH_LOCAL_REBUILD", "") == "1",
		AttachmentDir:          env("TANDEMESH_ATTACHMENT_DIR", ""),
		SyncInterval:           duration("TANDEMESH_SYNC_INTERVAL", 5*time.Minute),
		PRSyncInterval:         duration("TANDEMESH_PR_SYNC_INTERVAL", 10*time.Minute),
		WebhookDebounce:        duration("TANDEMESH_WEBHOOK_DEBOUNCE", 3*time.Second),
		ImportConcurrency:      integer("TANDEMESH_IMPORT_CONCURRENCY", 2),
	}
	switch strings.ToLower(strings.TrimSpace(env("TANDEMESH_WEBHOOK_REQUIRE_SECRET", ""))) {
	case "1", "true", "yes", "on":
		cfg.WebhookRequireSecret = true
	case "0", "false", "no", "off":
		cfg.WebhookRequireSecret = false
	default:
		cfg.WebhookRequireSecret = strings.EqualFold(cfg.Profile, "public")
	}
	cfg.Tailscale = Tailscale{
		Enabled:      env("TANDEMESH_TAILSCALE", "") == "on",
		Hostname:     env("TANDEMESH_TAILSCALE_HOSTNAME", TailscaleHostname(computerName())),
		Dir:          env("TANDEMESH_TAILSCALE_DIR", filepath.Join(cfg.DataDir(), "tailscale")),
		AuthKey:      env("TANDEMESH_TAILSCALE_AUTHKEY", ""),
		ControlURL:   env("TANDEMESH_TAILSCALE_CONTROL_URL", ""),
		HTTPS:        env("TANDEMESH_TAILSCALE_HTTPS", "") == "on",
		Funnel:       env("TANDEMESH_TAILSCALE_FUNNEL", "") == "on",
		FunnelGuests: env("TANDEMESH_TAILSCALE_FUNNEL_GUESTS", "") == "on",
	}
	return cfg
}

func computerName() string {
	host, _ := os.Hostname() // an unnamed computer still gets a usable name from TailscaleHostname
	return host
}

// TailscaleHostname names a tailnet node after a computer or machine, in the
// letters, digits and hyphens a tailnet name allows.
func TailscaleHostname(host string) string {
	host = strings.ToLower(strings.SplitN(host, ".", 2)[0])
	var b strings.Builder
	for _, r := range host {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	name := strings.Trim(b.String(), "-")
	if name == "" {
		return "tandemesh"
	}
	return "tandemesh-" + name
}

// OAuthClient is an operator-provided OAuth app.
type OAuthClient struct {
	ID     string
	Secret string
}

// oauthClients collects OAuth apps from TANDEMESH_<PROVIDER>_CLIENT_ID and
// _CLIENT_SECRET pairs, so a new provider needs no new configuration code.
func oauthClients(environ []string) map[string]OAuthClient {
	const prefix, idSuffix, secretSuffix = "TANDEMESH_", "_CLIENT_ID", "_CLIENT_SECRET"
	values := map[string]string{}
	for _, entry := range environ {
		if key, value, ok := strings.Cut(entry, "="); ok && strings.HasPrefix(key, prefix) {
			values[key] = value
		}
	}
	clients := map[string]OAuthClient{}
	for key, id := range values {
		name, ok := strings.CutSuffix(strings.TrimPrefix(key, prefix), idSuffix)
		if !ok || name == "" || id == "" {
			continue
		}
		secret := values[prefix+name+secretSuffix]
		if secret == "" {
			continue
		}
		clients[strings.ToLower(name)] = OAuthClient{ID: id, Secret: secret}
	}
	return clients
}

func defaultDBPath() string {
	return "tandemesh.db"
}

// postgres reports whether DBPath is a Postgres DSN rather than a SQLite file.
func (c Config) postgres() bool {
	return strings.HasPrefix(c.DBPath, "postgres://") || strings.HasPrefix(c.DBPath, "postgresql://")
}

// DataDir is where the plane keeps files beside its database: the SQLite
// file's directory, or the working directory when the database is Postgres,
// whose DSN is not a path.
func (c Config) DataDir() string {
	if c.postgres() {
		return "."
	}
	return filepath.Dir(c.DBPath)
}

// DBLabel names the database for logs: a Postgres DSN carries a password.
func (c Config) DBLabel() string {
	if !c.postgres() {
		return c.DBPath
	}
	u, err := url.Parse(c.DBPath)
	if err != nil {
		return "postgres"
	}
	return u.Redacted()
}

// Loopback reports whether Listen binds only the loopback interface.
func (c Config) Loopback() bool {
	host, _, err := net.SplitHostPort(c.Listen)
	if err != nil || host == "" {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// CheckSecrets refuses the built-in development secrets when the plane is
// reachable from other hosts, since anyone could then join a machine, forge
// approval links or decrypt stored credentials. The embedded tailnet node
// makes the plane reachable as much as a LAN listener does.
func (c Config) CheckSecrets() error {
	// The fixed code never expires, so a short one could be guessed.
	if code := strings.NewReplacer("-", "", " ", "").Replace(c.MobilePairingCode); code != "" && len(code) < 8 {
		return fmt.Errorf("TANDEMESH_MOBILE_PAIRING_CODE needs at least 8 characters")
	}
	if (c.Loopback() && !c.Tailscale.Enabled) || c.AllowInsecure {
		return nil
	}
	where := fmt.Sprintf("listening on %q", c.Listen)
	if c.Loopback() {
		where = "the embedded Tailscale node"
	}
	var missing []string
	if c.JoinToken == "" || c.JoinToken == DefaultJoinToken {
		missing = append(missing, "TANDEMESH_JOIN_TOKEN")
	}
	if c.MasterKey == "" {
		missing = append(missing, "TANDEMESH_MASTER_KEY")
	}
	if len(missing) > 0 {
		pronoun := "it"
		if len(missing) > 1 {
			pronoun = "them"
		}
		return fmt.Errorf("%s requires %s; set %s or listen on 127.0.0.1 only", where, strings.Join(missing, " and "), pronoun)
	}
	return nil
}

// LocalURL is the plane's own loopback address, derived from Listen.
func (c Config) LocalURL() string {
	host, port, err := net.SplitHostPort(c.Listen)
	if err != nil || port == "" {
		return "http://127.0.0.1:8080"
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}

// ExternalURL is where the plane is reached from outside: PublicURL when set,
// otherwise the local address.
func (c Config) ExternalURL() string {
	if c.PublicURL != "" {
		return strings.TrimRight(c.PublicURL, "/")
	}
	return c.LocalURL()
}

// WebURL is where the console is served. It differs from ExternalURL only when
// the web UI runs on its own dev server.
func (c Config) WebURL() string {
	if c.AppURL != "" {
		return strings.TrimRight(c.AppURL, "/")
	}
	return c.ExternalURL()
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func duration(key string, fallback time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return fallback
}

func integer(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}
