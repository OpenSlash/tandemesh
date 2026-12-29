package api

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/oklog/ulid/v2"

	"github.com/OpenSlash/tandemesh/internal/brand"
	"github.com/OpenSlash/tandemesh/internal/domain"
	"github.com/OpenSlash/tandemesh/pkg/integration"
)

// enqueueWritebacks records the result publications for a finished run. The
// outbox worker delivers them, so the API request does not wait on the network.
func (s *Server) enqueueWritebacks(ctx context.Context, run *domain.Run) {
	// Nothing a guest had an agent write goes out in the owner's name.
	if run == nil || domain.GuestIDOf(run.CreatedBy) != "" || run.Work.Provider == "" || run.Work.Provider == "local" {
		return
	}
	var b *domain.Automation
	if run.AutomationID != "" {
		loaded, err := s.store.GetAutomation(ctx, run.AutomationID)
		if err != nil || loaded == nil {
			return
		}
		b = loaded
	} else if run.TaskID != "" {
		// Task runs have no automation id; use an event automation that matches the source.
		if automations, err := s.store.ListAutomations(ctx, run.WorkspaceID); err == nil {
			for _, candidate := range automations {
				if candidate.Schedule != "" || candidate.Provider != run.Work.Provider || !candidate.Enabled || pullRequestTrigger(candidate) {
					continue
				}
				if candidate.Instance == "" || domain.InstanceCovers(candidate.Instance, run.Work.Instance) {
					b = candidate
					break
				}
			}
		}
	} else {
		return
	}
	if run.Outcome == domain.RunOutcomeSkipped {
		// The agent found nothing to do; saying so on the task is noise.
		if _, err := s.store.AppendEvent(ctx, run.ID, "writeback.skipped", map[string]any{
			"provider": run.Work.Provider, "outcome": run.Outcome,
		}); err != nil {
			s.log.Warn("record skipped writeback", "run", run.ID, "err", err)
		}
		return
	}
	binding, _ := s.store.FindBindingForWorkspace(ctx, run.WorkspaceID, run.Work.Provider, run.Work.Instance)
	comment := s.writesComment(ctx, run, b, binding)
	if b == nil && !comment {
		return
	}
	ad, ok := s.integrations.Get(run.Work.Provider)
	if !ok || ad.Work == nil {
		return
	}

	runURL := s.publicRunURL(run.ID)
	now := time.Now().UTC()
	connectionID := ""
	if b != nil {
		connectionID = b.ConnectionID
	}
	if connectionID == "" && binding != nil {
		// An automation for every repository of an owner names no
		// connection; the bound repository has one.
		connectionID = binding.ConnectionID
	}
	accountID := s.store.BindingAccountID(ctx, run.Work.Provider, connectionID, run.Work.Instance)
	var options map[string]any
	if b != nil {
		options = b.Writeback
	}
	var items []*domain.Writeback

	if comment {
		items = append(items, &domain.Writeback{
			ID:       "wb_" + ulid.Make().String(),
			RunID:    run.ID,
			Provider: run.Work.Provider, ConnectionID: connectionID, AccountID: accountID,
			Action:   "comment",
			Work:     run.Work,
			Markdown: commentMarkdown(run, s.writebackDetails(ctx, run), runURL, options),
			NextAt:   now,
		})
	}
	// Work handed back is a person's to move on; the comment says why.
	if b == nil || run.Outcome == domain.RunOutcomeHandedBack {
		s.enqueue(ctx, run, items)
		return
	}

	if boolOption(b.Writeback, "attach", false) && runURL != "" && hasCapability(ad, integration.CapAttach) {
		items = append(items, &domain.Writeback{
			ID:       "wb_" + ulid.Make().String(),
			RunID:    run.ID,
			Provider: b.Provider, ConnectionID: connectionID, AccountID: accountID,
			Action: "attach",
			Work:   run.Work,
			URL:    runURL,
			Kind:   "run",
			NextAt: now,
		})
	}

	if s.cfg.WritebackState && run.Work.Type != domain.WorkPullRequest {
		if target, _ := b.Writeback["transition"].(string); target != "" &&
			run.Status == domain.RunSucceeded && hasCapability(ad, integration.CapTransition) {
			items = append(items, &domain.Writeback{
				ID:       "wb_" + ulid.Make().String(),
				RunID:    run.ID,
				Provider: b.Provider, ConnectionID: connectionID, AccountID: accountID,
				Action: "transition",
				Work:   run.Work,
				URL:    target,
				Kind:   "transition",
				NextAt: now,
			})
		}
	}

	s.enqueue(ctx, run, items)
}

func (s *Server) enqueue(ctx context.Context, run *domain.Run, items []*domain.Writeback) {
	for _, item := range items {
		if err := s.store.EnqueueWriteback(ctx, item); err != nil {
			s.log.Warn("enqueue writeback", "run", run.ID, "action", item.Action, "err", err)
		}
	}
}

const (
	settingWritebackComment = domain.SettingWritebackComment
	explicitCommentKey      = domain.ExplicitCommentKey
)

// writesComment decides whether a run's result goes to the platform as a
// comment. A person who sent their comment to the platform and mentioned
// an agent asked for the answer there too. Otherwise the project's setting
// decides, and without one the automation's, which defaults to on.
func (s *Server) writesComment(ctx context.Context, run *domain.Run, b *domain.Automation, binding *domain.ResourceBinding) bool {
	if asked, err := s.store.IdempotencyClaimed(ctx, explicitCommentKey+run.ID); err == nil && asked {
		return true
	}
	if binding != nil {
		switch binding.Settings[settingWritebackComment] {
		case "off":
			return false
		case "success":
			return run.Status == domain.RunSucceeded
		case "always":
			return true
		}
	}
	return b != nil && boolOption(b.Writeback, "comment", true)
}

func boolOption(options map[string]any, key string, fallback bool) bool {
	if options == nil {
		return fallback
	}
	if v, ok := options[key].(bool); ok {
		return v
	}
	return fallback
}

func hasCapability(ad *integration.Integration, want integration.Capability) bool {
	for _, cap := range ad.Manifest.Capabilities {
		if cap == want {
			return true
		}
	}
	return false
}

// runMarker tags comments this product posts, so inbound webhooks can tell
// them apart from human comments. It stays fixed across product renames.
func runMarker(runID string) string { return "<!-- tandemesh:run=" + runID + " -->" }

// writebackDetail is what a result comment shows besides the run itself.
type writebackDetail struct {
	Agent string
	Reply string
}

func (s *Server) writebackDetails(ctx context.Context, run *domain.Run) writebackDetail {
	d := writebackDetail{Agent: run.AgentID}
	if run.AgentID != "" {
		if agent, err := s.store.GetAgent(ctx, run.AgentID); err == nil && agent != nil && agent.Name != "" {
			d.Agent = agent.Name
		}
	}
	// The tail is enough: the reply is the last message of the run.
	events, err := s.store.ListEventsTail(ctx, run.ID, 2000)
	if err == nil {
		d.Reply = lastAgentReply(events)
	}
	return d
}

// lastAgentReply joins the chunks of the agent's final message, skipping
// thoughts and the runner's own status lines.
func lastAgentReply(events []domain.Event) string {
	var parts []string // newest first
	messageID := ""
	for i := len(events) - 1; i >= 0; i-- {
		ev := events[i]
		if ev.Type != "agent.message" {
			continue
		}
		if role, _ := ev.Payload["role"].(string); role != "" && role != "assistant" {
			continue
		}
		id, _ := ev.Payload["messageId"].(string)
		chunk, _ := ev.Payload["chunk"].(bool)
		if len(parts) > 0 && (!chunk || id != messageID) {
			break
		}
		if !chunk {
			continue
		}
		messageID = id
		text, _ := ev.Payload["text"].(string)
		parts = append(parts, text)
	}
	slices.Reverse(parts)
	return strings.TrimSpace(strings.Join(parts, ""))
}

const maxReplyRunes = 1500

// runStatusMark says how a run ended without words, so the comment reads
// the same whatever language the team on the platform works in.
var runStatusMark = map[domain.RunStatus]string{
	domain.RunSucceeded: "✅",
	domain.RunFailed:    "❌",
	domain.RunCancelled: "⏹",
}

func summaryMarkdown(run *domain.Run, d writebackDetail, runURL string) string {
	head := runStatusMark[run.Status]
	if head == "" {
		head = string(run.Status)
	}
	who := d.Agent
	if who == "" {
		who = brand.Name
	}
	head += " **" + who + "**"
	var lines []string
	lines = append(lines, head)
	if run.Repo != "" {
		meta := "Repository `" + run.Repo + "`"
		if run.Branch != "" {
			meta += ", branch `" + run.Branch + "`"
		}
		lines = append(lines, meta)
	}
	if run.ErrorCode != "" {
		lines = append(lines, "Error: `"+run.ErrorCode+"` "+run.ErrorMessage)
	}
	if d.Reply != "" {
		reply := []rune(d.Reply)
		text := d.Reply
		if len(reply) > maxReplyRunes {
			text = string(reply[:maxReplyRunes]) + "…"
		}
		lines = append(lines, text)
	}
	if runURL != "" {
		lines = append(lines, "[View the run]("+runURL+")")
	}
	return strings.Join(lines, "\n\n")
}

func commentMarkdown(run *domain.Run, d writebackDetail, runURL string, options map[string]any) string {
	if options != nil {
		if tmpl, ok := options["template"].(string); ok && strings.TrimSpace(tmpl) != "" {
			replacer := strings.NewReplacer(
				"{{run_id}}", run.ID,
				"{{status}}", string(run.Status),
				"{{repo}}", run.Repo,
				"{{branch}}", run.Branch,
				"{{url}}", runURL,
				"{{agent}}", d.Agent,
				"{{title}}", run.Snapshot.Title,
				"{{error}}", run.ErrorCode,
				"{{reply}}", d.Reply,
			)
			return handBackNote(run) + replacer.Replace(tmpl) + "\n\n" + runMarker(run.ID)
		}
	}
	return handBackNote(run) + summaryMarkdown(run, d, runURL) + "\n\n" + runMarker(run.ID)
}

// handBackNote leads a handed-back run's comment with the agent's reason, so
// the task's readers see why whatever the reply or template says.
func handBackNote(run *domain.Run) string {
	if run.Outcome != domain.RunOutcomeHandedBack || run.OutcomeReason == "" {
		return ""
	}
	return "**Handed back:** " + run.OutcomeReason + "\n\n"
}

// publicRunURL links to the run only when the control plane has an address
// the task platform's readers can open; a loopback default would be a dead link.
func (s *Server) publicRunURL(runID string) string {
	base := s.cfg.WebURL()
	u, err := url.Parse(base)
	if err != nil || u.Host == "" {
		return ""
	}
	switch host := u.Hostname(); {
	case host == "localhost", strings.HasPrefix(host, "127."), host == "::1", host == "0.0.0.0":
		return ""
	}
	return strings.TrimRight(base, "/") + "/runs/" + runID
}
