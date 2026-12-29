// Package assistant gives agents with the assistant role the plane's own
// tools. Each run of such an agent gets the plane's MCP server with a
// short-lived token that acts for the user who opened the session, so the
// assistant can see and change exactly what that user can.
package assistant

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/OpenSlash/tandemesh/internal/agent"
)

// Role marks an agent as the assistant.
const Role = "assistant"

// TokenPrefix starts every assistant token, so auth can tell them apart.
const TokenPrefix = "ast_"

// TokenTTL bounds how long a run's token works. A run gets a fresh one each
// time it is leased.
const TokenTTL = 6 * time.Hour

// MCPPath is the plane's MCP endpoint. Runs carry it relative: agentd
// resolves it against the plane address it reaches the plane at.
const MCPPath = "/api/v1/mcp"

// Claims is what a token stands for.
type Claims struct {
	User      string `json:"u"`
	SessionID string `json:"s,omitempty"`
	RunID     string `json:"r,omitempty"`
	// Scope narrows a token: ScopeRun reaches its own run's tools, and
	// with Docs the documents of Workspace. Empty is the assistant's full
	// reach.
	Scope     string `json:"sc,omitempty"`
	Workspace string `json:"w,omitempty"`
	Docs      bool   `json:"d,omitempty"`
	ExpiresMs int64  `json:"e"`
}

// ScopeDocs is the scope of the token task runs got before ScopeRun: the
// documents of its workspace alone. Runs leased then may still hold one.
const ScopeDocs = "docs"

// ScopeRun is the scope of a task run's token.
const ScopeRun = "run"

// DocsMCPPath serves only the document tools, for ScopeDocs tokens.
const DocsMCPPath = "/api/v1/mcp/docs"

// RunMCPPath serves a task run its own tools.
const RunMCPPath = "/api/v1/mcp/run"

// ReadsDocs reports whether the token reads the documents of Workspace.
func (c Claims) ReadsDocs() bool {
	return c.Scope == ScopeDocs || c.Scope == ScopeRun && c.Docs
}

// RunMCPServer is the MCP server a task run gets.
func RunMCPServer(token string) agent.MCPServer {
	return agent.MCPServer{
		Name:    "tandemesh",
		URL:     RunMCPPath,
		Headers: map[string]string{"Authorization": "Bearer " + token},
	}
}

// DocsMCPServer is the document tools' MCP server as a task run gets it.
func DocsMCPServer(token string) agent.MCPServer {
	return agent.MCPServer{
		Name:    "tandemesh-docs",
		URL:     DocsMCPPath,
		Headers: map[string]string{"Authorization": "Bearer " + token},
	}
}

// Issue signs claims valid for ttl from now.
func Issue(key []byte, c Claims, now time.Time, ttl time.Duration) (string, error) {
	if len(key) == 0 {
		return "", errors.New("no signing key")
	}
	if c.User == "" {
		return "", errors.New("assistant token needs a user")
	}
	c.ExpiresMs = now.Add(ttl).UnixMilli()
	raw, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(raw)
	return TokenPrefix + payload + "." + sign(key, payload), nil
}

// Verify checks a token's signature and expiry.
func Verify(key []byte, token string, now time.Time) (Claims, error) {
	body, ok := strings.CutPrefix(token, TokenPrefix)
	if !ok || len(key) == 0 {
		return Claims{}, errors.New("not an assistant token")
	}
	payload, sig, ok := strings.Cut(body, ".")
	if !ok || !hmac.Equal([]byte(sig), []byte(sign(key, payload))) {
		return Claims{}, errors.New("assistant token signature is invalid")
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return Claims{}, errors.New("assistant token is malformed")
	}
	var c Claims
	if err := json.Unmarshal(raw, &c); err != nil || c.User == "" {
		return Claims{}, errors.New("assistant token is malformed")
	}
	if now.UnixMilli() >= c.ExpiresMs {
		return Claims{}, errors.New("assistant token expired")
	}
	return c, nil
}

func sign(key []byte, payload string) string {
	mac := hmac.New(sha256.New, append([]byte("tandemesh-assistant-v1:"), key...))
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// MCPServer is the plane's MCP server as an agent run receives it.
func MCPServer(token string) agent.MCPServer {
	return agent.MCPServer{
		Name:    "tandemesh",
		URL:     MCPPath,
		Headers: map[string]string{"Authorization": "Bearer " + token},
	}
}
