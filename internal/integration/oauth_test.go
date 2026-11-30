package integration

import "testing"

func TestOAuthSpecForBase(t *testing.T) {
	spec := OAuthSpec{AuthorizeURL: "https://gitlab.com/oauth/authorize", TokenURL: "https://gitlab.com/oauth/token", SelfHosted: true}
	got := spec.ForBase("https://git.example.com/")
	if got.AuthorizeURL != "https://git.example.com/oauth/authorize" || got.TokenURL != "https://git.example.com/oauth/token" {
		t.Fatalf("self-hosted = %+v", got)
	}
	if got := spec.ForBase(""); got.TokenURL != spec.TokenURL {
		t.Fatalf("empty base changed endpoints: %+v", got)
	}
	cloud := OAuthSpec{TokenURL: "https://api.linear.app/oauth/token"}
	if got := cloud.ForBase("https://other.example.com"); got.TokenURL != cloud.TokenURL {
		t.Fatalf("cloud provider rebased: %+v", got)
	}
}
