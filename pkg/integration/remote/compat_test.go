package remote

import (
	"testing"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestProtocol1FieldUpdateTranslation(t *testing.T) {
	legacy, err := legacyFieldUpdate(integration.FieldUpdate{Values: map[string][]string{
		"priority": {"High"}, "components": {"API"}, "fixVersions": {"1.2"}, "team": {"core"}, "sprint": {},
	}})
	if err != nil {
		t.Fatal(err)
	}
	custom := legacy["customFields"].(map[string]string)
	if legacy["priority"] != "High" || custom["team"] != "core" {
		t.Fatalf("legacy update = %+v", legacy)
	}
	// A cleared custom field is sent as an empty value, not dropped.
	if cleared, ok := custom["sprint"]; !ok || cleared != "" {
		t.Fatalf("cleared custom field = %q present=%v", cleared, ok)
	}
	// Protocol 1 reads an empty priority as unchanged, so clearing it fails
	// instead of reporting success.
	if _, err := legacyFieldUpdate(integration.FieldUpdate{Values: map[string][]string{"priority": {}}}); err == nil {
		t.Fatal("clearing priority over protocol 1 succeeded")
	}
	p := &proxy{slots: map[string]bool{slotWebhook: true, slotWebhookSecret: true, slotFieldCatalog: true, slotFieldWriter: true}}
	var writer integration.FieldWriter
	if !p.Implements(&writer) {
		t.Fatal("protocol 1 plugin lost field writer")
	}
}
