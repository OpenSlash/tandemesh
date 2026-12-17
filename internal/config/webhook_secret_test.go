package config

import "testing"

func TestWebhookRequireSecretDefaults(t *testing.T) {
	t.Setenv("TANDEMESH_WEBHOOK_REQUIRE_SECRET", "")
	t.Setenv("TANDEMESH_PROFILE", "local")
	if Load().WebhookRequireSecret {
		t.Fatal("local profile should allow unsigned webhooks by default")
	}
	t.Setenv("TANDEMESH_PROFILE", "public")
	if !Load().WebhookRequireSecret {
		t.Fatal("public profile should require webhook secrets by default")
	}
	t.Setenv("TANDEMESH_PROFILE", "local")
	t.Setenv("TANDEMESH_WEBHOOK_REQUIRE_SECRET", "1")
	if !Load().WebhookRequireSecret {
		t.Fatal("explicit TANDEMESH_WEBHOOK_REQUIRE_SECRET=1 was ignored")
	}
	t.Setenv("TANDEMESH_PROFILE", "public")
	t.Setenv("TANDEMESH_WEBHOOK_REQUIRE_SECRET", "0")
	if Load().WebhookRequireSecret {
		t.Fatal("explicit TANDEMESH_WEBHOOK_REQUIRE_SECRET=0 was ignored")
	}
}
