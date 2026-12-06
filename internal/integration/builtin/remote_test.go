package builtin

import (
	"slices"
	"testing"

	"github.com/OpenSlash/tandemesh/pkg/integration"
	"github.com/OpenSlash/tandemesh/pkg/integration/conformance"
)

// Every built-in, served out of process, looks the same to the plane: the
// same slots and the same optional interfaces. This keeps the plugin
// protocol complete as the contract grows.
func TestBuiltinsSurviveThePluginProtocol(t *testing.T) {
	reg, err := Registry(WebhookSecrets{})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range reg.List() {
		local, _ := reg.Get(m.ID)
		t.Run(m.ID, func(t *testing.T) {
			remote := conformance.OutOfProcess(t, local)
			if got, want := surface(remote), surface(local); !slices.Equal(got, want) {
				t.Fatalf("across the wire:\n got  %v\n want %v", got, want)
			}
			if got, want := remote.Features(), local.Features(); !slices.Equal(got, want) {
				t.Fatalf("features %v, want %v", got, want)
			}
		})
	}
}

// surface lists the slots an integration fills and the optional interfaces
// served on each.
func surface(it *integration.Integration) []string {
	var out []string
	for _, s := range []struct {
		name string
		v    any
		nil  bool
	}{
		{"webhook", it.Webhook, it.Webhook == nil},
		{"registrar", it.Registrar, it.Registrar == nil},
		{"work", it.Work, it.Work == nil},
		{"chat", it.Chat, it.Chat == nil},
		{"approver", it.Approver, it.Approver == nil},
		{"listener", it.Listener, it.Listener == nil},
		{"docs", it.Docs, it.Docs == nil},
		{"probe", it.Probe, it.Probe == nil},
		{"reader", it.Reader, it.Reader == nil},
		{"states", it.States, it.States == nil},
	} {
		if s.nil {
			continue
		}
		out = append(out, s.name)
		for iface, ok := range optional(s.v) {
			if ok {
				out = append(out, s.name+"."+iface)
			}
		}
	}
	slices.Sort(out)
	return out
}

func optional(v any) map[string]bool {
	return map[string]bool{
		"SecretVerifier":      has[integration.SecretVerifier](v),
		"WebhookUnregistrar":  has[integration.WebhookUnregistrar](v),
		"CatalogReader":       has[integration.CatalogReader](v),
		"AccountReader":       has[integration.AccountReader](v),
		"CommentReader":       has[integration.CommentReader](v),
		"UserSearcher":        has[integration.UserSearcher](v),
		"FieldCatalog":        has[integration.FieldCatalog](v),
		"FieldMetadataReader": has[integration.FieldMetadataReader](v),
		"FieldWriter":         has[integration.FieldWriter](v),
		"AssigneeWriter":      has[integration.AssigneeWriter](v),
		"ImportReader":        has[integration.ImportReader](v),
		"ImportPager":         has[integration.ImportPager](v),
		"PullRequestReader":   has[integration.PullRequestReader](v),
		"CommitReader":        has[integration.CommitReader](v),
		"CommitReaderForRef":  has[integration.CommitReaderForRef](v),
		"AttachmentReader":    has[integration.AttachmentReader](v),
	}
}

func has[T any](v any) bool {
	_, ok := integration.As[T](v)
	return ok
}
