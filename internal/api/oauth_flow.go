package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// flowCookies are the state cookies of browser flows, by the path the
// platform returns to.
var flowCookies = map[string]string{
	"tandemesh_oauth_state": "/api/v1/integrations",
	"tandemesh_gh_state":    "/api/v1/integrations/github",
}

// handOff sends the browser to a platform through the plane address the
// platform returns to. The state cookie is set there, so a flow started
// elsewhere, such as through the desktop app's local address for a remote
// plane, still finds it on return.
func (s *Server) handOff(w http.ResponseWriter, r *http.Request, cookie, state, target string) {
	s.handOffAt(w, r, s.oauthBaseURL(), cookie, state, target)
}

// handOffAt sets the state cookie on base, which must be the host the
// platform returns to, or the callback arrives without it.
func (s *Server) handOffAt(w http.ResponseWriter, r *http.Request, base, cookie, state, target string) {
	values := url.Values{"c": {cookie}, "s": {state}, "to": {target}}
	values.Set("sig", s.flowSignature(cookie, state, target))
	http.Redirect(w, r, strings.TrimRight(base, "/")+"/api/v1/integrations/flow?"+values.Encode(), http.StatusFound)
}

func (s *Server) flowSignature(cookie, state, target string) string {
	mac := hmac.New(sha256.New, s.oauthKey())
	mac.Write([]byte("flow\x00" + cookie + "\x00" + state + "\x00" + target))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// oauthFlow sets a flow's state cookie and continues to the platform. It is
// reached without the console's credentials, so it acts only on a hand-off
// the plane signed.
func (s *Server) oauthFlow(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	cookie, signed, target := q.Get("c"), q.Get("s"), q.Get("to")
	path, known := flowCookies[cookie]
	if !known || !hmac.Equal([]byte(q.Get("sig")), []byte(s.flowSignature(cookie, signed, target))) {
		writeErr(w, http.StatusBadRequest, "E_OAUTH", "invalid hand-off")
		return
	}
	state, ok := s.verifyOAuthState(signed)
	if !ok {
		writeErr(w, http.StatusBadRequest, "E_OAUTH", "sign-in expired; start again")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookie, Value: signed, Path: path, HttpOnly: true, SameSite: http.SameSiteLaxMode,
		MaxAge: int(time.Until(time.Unix(state.Expires, 0)).Seconds()),
	})
	http.Redirect(w, r, target, http.StatusFound)
}
