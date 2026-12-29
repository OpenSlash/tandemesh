package domain

import "time"

// Attention reasons: why a run or session waits on a person.
const (
	AttentionApproval    = "approval"
	AttentionQuestion    = "question"
	AttentionInterrupted = "interrupted"
	AttentionFailed      = "failed"
	// AttentionConfirm is a group's plan waiting for a person to approve it
	// on the task.
	AttentionConfirm = "confirm"
	// AttentionTerminal is a program in a terminal waiting on a person
	// (OSC 7501 blocked). It is answered in the terminal, not through the plane.
	AttentionTerminal = "terminal"
	// AttentionReview is a task whose last run ended well and that waits for
	// a person to close it or send it back.
	AttentionReview = "review"
	// AttentionHandedBack is a task whose agent finished and said a person
	// should take it from here.
	AttentionHandedBack = "handed_back"
)

// Attention is derived from approvals, questions and unread failure
// notifications; it is never stored on its own.
type Attention struct {
	Reason string    `json:"reason"`
	Since  time.Time `json:"since"`
	// Ref is the approval, question or notification id, or the run to review.
	Ref string `json:"ref"`
}

// AttentionItem is one open item in the "needs you" list.
type AttentionItem struct {
	Attention
	WorkspaceID string `json:"workspaceId"`
	RunID       string `json:"runId,omitempty"`
	SessionID   string `json:"sessionId,omitempty"`
	// TaskID is set for items answered on a task: a plan to confirm, a group
	// that stopped or work to review.
	TaskID       string `json:"taskId,omitempty"`
	AutomationID string `json:"automationId,omitempty"`
	Title        string `json:"title"`
	// Owner is who is asked; empty means anyone in the workspace.
	Owner string `json:"owner,omitempty"`
	// GuestName is set when a guest started the run; it is then for anyone in
	// the workspace.
	GuestName string `json:"guestName,omitempty"`
	// Count is how many failures in a row a folded automation item holds.
	Count int `json:"count,omitempty"`
	// Note is the agent's reason for a task it handed back.
	Note string `json:"note,omitempty"`
	// TerminalID and Kind (permission, question, auth) are set for
	// terminal items.
	ConversationID string `json:"conversationId,omitempty"`
	TerminalID     string `json:"terminalId,omitempty"`
	Kind           string `json:"kind,omitempty"`
}
