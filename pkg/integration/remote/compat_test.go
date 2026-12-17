package remote

import (
	"testing"

	"github.com/OpenSlash/tandemesh/pkg/integration"
)

func TestProtocol1KeepsNonFieldCapabilities(t *testing.T) {
	p := &proxy{slots: map[string]bool{
		slotWebhook: true, slotWebhookSecret: true, slotFieldCatalog: true, slotFieldWriter: true,
	}}
	applyProtocolCompatibility(p, 1)
	var writer integration.FieldWriter
	if p.Implements(&writer) {
		t.Fatal("protocol 1 plugin exposed v2 field writer")
	}
	var catalog integration.FieldCatalog
	if !p.Implements(&catalog) {
		t.Fatal("protocol 1 plugin lost field catalog")
	}
	var secret integration.SecretVerifier
	if !p.Implements(&secret) {
		t.Fatal("protocol 1 plugin lost webhook verification")
	}
}
