package domain

import "time"

// GuestViewer is the only guest role so far: it reads tasks and their
// results. Roles that start agents wait for isolated runs.
const GuestViewer = "viewer"

// Guest is an invitation to one workspace and, once accepted, the one
// device that accepted it. It is not an account: it reaches nothing else.
type Guest struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspaceId"`
	Name        string `json:"name"`
	Role        string `json:"role"`
	CreatedBy   string `json:"createdBy"`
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
