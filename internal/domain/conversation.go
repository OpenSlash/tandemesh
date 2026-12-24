package domain

import "time"

// Conversation is a persistent, human-driven agent conversation. It is
// separate from execution sessions (AgentSession + Run): a conversation may
// live for a long time and is attached to an agent, not to a task.
type Conversation struct {
	ID               string `json:"id"`
	WorkspaceID      string `json:"workspaceId"`
	AgentID          string `json:"agentId"`
	MachineID        string `json:"machineId"`
	RuntimeID        string `json:"runtimeId"`
	Title            string `json:"title"`
	Provider         string `json:"provider"`
	Transport        string `json:"transport,omitempty"`
	BackendSessionID string `json:"backendSessionId,omitempty"`
	HostID           string `json:"hostId,omitempty"`
	CWD              string `json:"cwd,omitempty"`
	Status           string `json:"status"`
	// Isolated: the agent runs in the sandbox, for as long as the
	// conversation lasts.
	Isolated bool `json:"isolated,omitempty"`
	// CreatedBy is the guest who opened it; the owner's own say nothing.
	// GuestName is not stored.
	CreatedBy string `json:"-"`
	GuestName string `json:"guestName,omitempty"`
	// Online and Activity describe the live session right now; they are not
	// stored. Activity is working, waiting (on a permission) or empty.
	Online    bool      `json:"online"`
	Activity  string    `json:"activity,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// What a connected conversation is doing, as Conversation.Activity reports it.
const (
	ConversationWorking = "working"
	ConversationWaiting = "waiting"
)

// ConversationMessage is one persisted transcript entry.
type ConversationMessage struct {
	ID             string    `json:"id"`
	ConversationID string    `json:"conversationId"`
	Role           string    `json:"role"`
	Kind           string    `json:"kind"`
	TurnID         string    `json:"turnId,omitempty"`
	Text           string    `json:"text"`
	CreatedAt      time.Time `json:"createdAt"`
}
