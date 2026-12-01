package models

import (
	"time"

	"github.com/google/uuid"
)

// AuditLogEntry is one row of the platform audit log, for admins.
// ActorID is nil for a system change, or after the actor's account is deleted.
type AuditLogEntry struct {
	ID        int64          `json:"id"`
	ActorID   *uuid.UUID     `json:"actorId"`
	ActorName string         `json:"actorName"`
	Action    string         `json:"action"`
	Entity    string         `json:"entity"`
	EntityID  string         `json:"entityId"`
	Data      map[string]any `json:"data"`
	CreatedAt time.Time      `json:"createdAt"`
}

// AuditLogPage is one newest-first page. NextCursor is empty on the last page.
type AuditLogPage struct {
	Entries    []AuditLogEntry `json:"entries"`
	NextCursor string          `json:"nextCursor"`
}
