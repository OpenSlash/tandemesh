package domain

import (
	"strings"
	"time"
)

// Guest roles. Both read tasks and their results; a collaborator also starts
// agents on them, always isolated.
const (
	GuestViewer       = "viewer"
	GuestCollaborator = "collaborator"
)

// CodeGuest fails a run whose guest's access ended before it started.
const CodeGuest = "E_GUEST"

const guestActor = "guest:"

// GuestActor names a guest where a user is named, as who started a run.
func GuestActor(id string) string { return guestActor + id }

// GuestIDOf returns the guest an actor names, or "" for anyone else.
func GuestIDOf(actor string) string {
	id, ok := strings.CutPrefix(actor, guestActor)
	if !ok {
		return ""
	}
	return id
}

// Guest is an invitation to one workspace and, once accepted, the one
// device that accepted it. It is not an account: it reaches nothing else.
type Guest struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspaceId"`
	Name        string `json:"name"`
	Role        string `json:"role"`
	// Unisolated has the agents of this guest work without a sandbox, unless
	// the workspace isolates everyone's.
	Unisolated bool   `json:"unisolated,omitempty"`
	CreatedBy  string `json:"createdBy"`
	// InviteExpiresAt ends the invitation if nobody accepted it; ExpiresAt
	// ends the access itself.
	InviteExpiresAt time.Time  `json:"inviteExpiresAt"`
	ExpiresAt       time.Time  `json:"expiresAt"`
	DeviceName      string     `json:"deviceName,omitempty"`
	JoinedAt        *time.Time `json:"joinedAt,omitempty"`
	LastUsedAt      *time.Time `json:"lastUsedAt,omitempty"`
	RevokedAt       *time.Time `json:"revokedAt,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
}
