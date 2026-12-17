package remote

import (
	"testing"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestProtocol1FieldUpdateTranslation(t *testing.T) {
	legacy := legacyFieldUpdate(integration.FieldUpdate{Values: map[string][]string{
		"priority": {"High"}, "components": {"API"}, "fixVersions": {"1.2"}, "team": {"core"},
	}})
	if legacy["priority"] != "High" || legacy["customFields"].(map[string]string)["team"] != "core" {
		t.Fatalf("legacy update = %+v", legacy)
	}
	p := &proxy{slots: map[string]bool{slotWebhook: true, slotWebhookSecret: true, slotFieldCatalog: true, slotFieldWriter: true}}
	var writer integration.FieldWriter
	if !p.Implements(&writer) {
		t.Fatal("protocol 1 plugin lost field writer")
	}
}
