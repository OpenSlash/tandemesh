package assistant

import (
	"strings"
	"testing"
	"time"
)

func TestTokensVerifyUntilTheyExpire(t *testing.T) {
	key := []byte("plane-session-key")
	now := time.Now()
	token, err := Issue(key, Claims{User: "me", SessionID: "sess_1"}, now, time.Hour)
	if err != nil || !strings.HasPrefix(token, TokenPrefix) {
		t.Fatalf("issue = %q %v", token, err)
	}
	c, err := Verify(key, token, now.Add(59*time.Minute))
	if err != nil || c.User != "me" || c.SessionID != "sess_1" {
		t.Fatalf("verify = %+v %v", c, err)
	}
	if _, err := Verify(key, token, now.Add(time.Hour)); err == nil {
		t.Fatal("an expired token verified")
	}
	if _, err := Verify([]byte("another plane"), token, now); err == nil {
		t.Fatal("a token verified under another key")
	}
	// Changing the claims breaks the signature.
	payload, sig, _ := strings.Cut(strings.TrimPrefix(token, TokenPrefix), ".")
	forged := TokenPrefix + payload[:len(payload)-2] + "xx." + sig
	if _, err := Verify(key, forged, now); err == nil {
		t.Fatal("a forged token verified")
	}
	if _, err := Issue(key, Claims{}, now, time.Hour); err == nil {
		t.Fatal("a token without a user was issued")
	}
}

func TestMCPServerIsRelativeToThePlane(t *testing.T) {
	s := MCPServer("ast_x")
	if s.URL != "/api/v1/mcp" || s.Headers["Authorization"] != "Bearer ast_x" {
		t.Fatalf("server = %+v", s)
	}
}
