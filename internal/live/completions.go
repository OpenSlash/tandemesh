package live

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/OpenSlash/agent-bridge/protocol"
	remote "github.com/OpenSlash/agent-bridge/runtime"
	"github.com/OpenSlash/tandemesh/internal/dirlist"
)

// acpState is what an ACP session tells about itself; the native Codex and
// Claude sessions answer the same questions through agent-bridge helpers.
type acpState interface {
	Commands(query string) []protocol.SlashCommandEntry
	SetModel(model string) error
}

// reply answers one client request. Answers are not part of the
// conversation, so they stay out of the replayed history.
func (b *Bridge) reply(msg protocol.Message) {
	data, err := json.Marshal(msg)
	if err != nil {
		return
	}
	b.mu.Lock()
	for c := range b.clients {
		select {
		case c.send <- data:
		default:
		}
	}
	external := b.external
	b.mu.Unlock()
	if external != nil {
		external(msg)
	}
}

func (b *Bridge) currentSession() remote.Session {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.session
}

func (b *Bridge) listCommands(req protocol.ListCommandsPayload) protocol.ListCommandsResponsePayload {
	resp := protocol.ListCommandsResponsePayload{Query: req.Query, RequestID: req.RequestID, Commands: []protocol.SlashCommandEntry{}}
	session := b.currentSession()
	if session == nil {
		resp.Error = "session not started"
		return resp
	}
	if acp, ok := session.(acpState); ok {
		resp.Commands = acp.Commands(req.Query)
		return resp
	}
	commands, err := remote.ListSlashCommandsForRuntime(session.RuntimeID(), b.cfg.WorkingDir, req.Query)
	if err != nil {
		resp.Error = err.Error()
		return resp
	}
	resp.Commands = commands
	return resp
}

// listDir serves @-mentions. It only lists inside the session's folder,
// which is all the agent works on, so a client cannot browse the machine.
func (b *Bridge) listDir(req protocol.ListDirPayload) protocol.ListDirResponsePayload {
	resp := protocol.ListDirResponsePayload{Path: req.Path, RequestID: req.RequestID, Entries: []protocol.DirEntry{}}
	root := b.cfg.WorkingDir
	if root == "" {
		resp.Error = "the session has no folder"
		return resp
	}
	path := root
	if req.Path != "" {
		path = req.Path
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
	}
	if rel, err := filepath.Rel(root, filepath.Clean(path)); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		resp.Error = "outside the session folder"
		return resp
	}
	// A link in there may lead out of it, and an isolated agent can make one.
	if !linkedInside(root, path) {
		resp.Error = "outside the session folder"
		return resp
	}
	limit := req.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	files, err := dirlist.Files(path, req.Query, limit)
	if err != nil {
		resp.Error = err.Error()
		return resp
	}
	resp.Path = path
	for _, file := range files {
		resp.Entries = append(resp.Entries, protocol.DirEntry{Name: file.Name, Path: file.Path, DisplayPath: file.Rel})
	}
	return resp
}

func linkedInside(root, path string) bool {
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	if path, err = filepath.EvalSymlinks(path); err != nil {
		return false
	}
	rel, err := filepath.Rel(root, path)
	return err == nil && filepath.IsLocal(rel)
}

// applyConfig switches the session's model, permission mode or sandbox mode, as
// a client asked. Native Codex and Claude sessions take all three; ACP sessions
// only a model, so asking them for a mode is an error rather than a silent no-op.
func (b *Bridge) applyConfig(cfg protocol.SessionConfigPayload) error {
	session := b.currentSession()
	if session == nil {
		return fmt.Errorf("session not started")
	}
	switch s := session.(type) {
	case *remote.Service:
		if err := s.ApplySessionConfig(cfg); err != nil {
			return fmt.Errorf("apply session config: %w", err)
		}
		go b.announceModels(session)
		return nil
	case acpState:
		if cfg.PermissionMode != "" || cfg.SandboxMode != "" {
			return fmt.Errorf("this session cannot switch permission or sandbox mode")
		}
		if !cfg.ApplyModel {
			return nil
		}
		return s.SetModel(cfg.Model)
	default:
		return fmt.Errorf("this session cannot switch models")
	}
}

// announceModels tells clients which models the native Codex or Claude
// session can switch to, with the model, permission mode and sandbox mode now in
// effect: the plane replays this frame to clients that join later, so it must
// carry the current state, not only the catalog. Codex lists its models itself, so that is asked
// each time; ACP sessions announce theirs on their own.
func (b *Bridge) announceModels(session remote.Session) {
	service, ok := session.(*remote.Service)
	if !ok {
		return
	}
	b.mu.Lock()
	catalog := b.catalog
	b.mu.Unlock()
	if catalog == nil {
		options := remote.RuntimeCatalogOptions{}
		switch service.RuntimeID() {
		case "codex":
			options.CodexEnabled = true
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			models, err := remote.DiscoverCodexRuntimeModels(ctx, service.CommandPath())
			cancel()
			if err != nil {
				b.log.Debug("list codex models", "err", err)
			}
			options.CodexModels = models
		case "claude":
			options.ClaudeEnabled = true
		default:
			return
		}
		catalog = remote.BuildRuntimeCatalog(options)
		b.mu.Lock()
		b.catalog = catalog
		b.mu.Unlock()
	}
	_ = b.broadcast(protocol.Message{
		Type: protocol.TypeKeepalive,
		Payload: protocol.KeepalivePayload{
			Mode:           "live",
			Model:          service.CurrentModel(),
			PermissionMode: service.CurrentPermissionMode(),
			SandboxMode:    service.CurrentSandboxMode(),
			Cwd:            b.cfg.WorkingDir,
			RuntimeCatalog: catalog,
		},
	})
}
