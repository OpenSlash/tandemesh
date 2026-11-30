package api

import (
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/OpenSlash/tandemesh/internal/config"
	"github.com/OpenSlash/tandemesh/internal/hub"
	"github.com/OpenSlash/tandemesh/internal/store"
)

func TestClaimBurstUsesConfiguredWindow(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "debounce.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	on := New(config.Config{WebhookDebounce: time.Minute}, st, nil, hub.New(), testRegistry(), nil, log)
	if on.claimBurst(t.Context(), "linear:ENG-1") {
		t.Fatal("first event treated as burst")
	}
	if !on.claimBurst(t.Context(), "linear:ENG-1") {
		t.Fatal("second event within window not treated as burst")
	}

	off := New(config.Config{}, st, nil, hub.New(), testRegistry(), nil, log)
	if off.claimBurst(t.Context(), "linear:ENG-2") || off.claimBurst(t.Context(), "linear:ENG-2") {
		t.Fatal("zero window should disable debounce")
	}
}
