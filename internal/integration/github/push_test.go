package github

import "testing"

func TestParsePushNormalizesEvent(t *testing.T) {
	body := []byte(`{"ref":"refs/heads/main","repository":{"full_name":"acme/api"},"commits":[{"id":"abc","url":"https://github.com/acme/api/commit/abc","message":"ENG-7 fix","author":{"name":"Alice","username":"alice"}}]}`)
	ev, err := (&Adapter{}).Parse(body)
	if err != nil {
		t.Fatal(err)
	}
	if ev.Kind != "push" || ev.Push == nil || ev.Push.Repo != "acme/api" || ev.Push.Ref != "refs/heads/main" {
		t.Fatalf("event = %+v", ev)
	}
	if len(ev.Push.Commits) != 1 || ev.Push.Commits[0].Author != "alice" || ev.Push.Commits[0].Message != "ENG-7 fix" {
		t.Fatalf("commits = %+v", ev.Push.Commits)
	}
}
