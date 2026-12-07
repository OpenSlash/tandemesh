//go:build openharmony

package main

/*
#cgo LDFLAGS: -lhilog_ndk.z
#include <stdlib.h>
#include <hilog/log.h>

static void tailnet_log(int level, const char *msg) {
	OH_LOG_Print(LOG_APP, (LogLevel)level, 0x7a17, "TandemeshTailnet", "%{public}s", msg);
}
*/
import "C"

import (
	"bytes"
	"context"
	"log/slog"
	"sync"
	"unsafe"
)

// The app's stderr goes nowhere; send the node's log to hilog instead, where
// `hdc hilog` and DevEco show it.
func init() { slog.SetDefault(slog.New(&hilogHandler{mu: new(sync.Mutex)})) }

type hilogHandler struct {
	mu    *sync.Mutex
	attrs []slog.Attr
	group string
}

func (h *hilogHandler) Enabled(_ context.Context, l slog.Level) bool { return l >= slog.LevelInfo }

func (h *hilogHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	var buf bytes.Buffer
	text := slog.NewTextHandler(&buf, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && (a.Key == slog.TimeKey || a.Key == slog.LevelKey) {
				return slog.Attr{} // hilog records both
			}
			return a
		},
	}).WithAttrs(h.attrs)
	if h.group != "" {
		text = text.WithGroup(h.group)
	}
	if err := text.Handle(context.Background(), r); err != nil {
		return err
	}
	level := C.LOG_INFO
	switch {
	case r.Level >= slog.LevelError:
		level = C.LOG_ERROR
	case r.Level >= slog.LevelWarn:
		level = C.LOG_WARN
	}
	msg := C.CString(string(bytes.TrimRight(buf.Bytes(), "\n")))
	C.tailnet_log(C.int(level), msg)
	C.free(unsafe.Pointer(msg))
	return nil
}

func (h *hilogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &hilogHandler{mu: h.mu, attrs: append(append([]slog.Attr(nil), h.attrs...), attrs...), group: h.group}
}

func (h *hilogHandler) WithGroup(name string) slog.Handler {
	return &hilogHandler{mu: h.mu, attrs: h.attrs, group: name}
}
