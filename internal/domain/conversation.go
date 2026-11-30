package domain

import "time"

// Conversation is a persistent, human-driven agent conversation. It is
// separate from execution sessions (AgentSession + Run): a conversation may
// live for a long time and is attached to an agent, not to a task.
type Conversation struct {
	ID               string    `json:"id"`
	WorkspaceID      string    `json:"workspaceId"`
	AgentID          string    `json:"agentId"`
	MachineID        string    `json:"machineId"`
	RuntimeID        string    `json:"runtimeId"`
	Title            string    `json:"title"`
	Provider         string    `json:"provider"`
	BackendSessionID string    `json:"backendSessionId,omitempty"`
	HostID           string    `json:"hostId,omitempty"`
	CWD              string    `json:"cwd,omitempty"`
	Status           string    `json:"status"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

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
