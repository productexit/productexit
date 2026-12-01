package service

import (
	"context"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

const (
	maxAuditActionLen   = 100
	maxAuditEntityLen   = 64
	maxAuditEntityIDLen = 320
)

// AuditQuery is the raw search from GET /admin/audit.
type AuditQuery struct {
	ActorID  string
	Action   string
	Entity   string
	EntityID string
	From     string // RFC3339, inclusive; empty means no lower bound
	To       string // RFC3339, exclusive; empty means no upper bound
	Cursor   string
	Limit    int
}

// AuditLog searches the audit log. Admins only: entries include role changes,
// money movement, and sign-in addresses, so support staff cannot read them.
func (s *AdminService) AuditLog(ctx context.Context, actorID uuid.UUID, q AuditQuery) (models.AuditLogPage, error) {
	if err := s.Authorize(ctx, actorID); err != nil {
		return models.AuditLogPage{}, err
	}
	f, err := auditFilter(q)
	if err != nil {
		return models.AuditLogPage{}, err
	}
	return repos.ListAuditLog(ctx, s.pool, f)
}

func auditFilter(q AuditQuery) (repos.AuditListFilter, error) {
	var f repos.AuditListFilter
	actor := strings.TrimSpace(q.ActorID)
	if actor != "" {
		id, err := uuid.Parse(actor)
		if err != nil {
			return f, apierr.Validation("Actor id must be an account id.")
		}
		f.ActorID = &id
	}
	f.Action = strings.TrimSpace(q.Action)
	if utf8.RuneCountInString(f.Action) > maxAuditActionLen {
		return f, apierr.Validation("Action must be 100 characters or fewer.")
	}
	f.Entity = strings.TrimSpace(q.Entity)
	if utf8.RuneCountInString(f.Entity) > maxAuditEntityLen {
		return f, apierr.Validation("Entity must be 64 characters or fewer.")
	}
	f.EntityID = strings.TrimSpace(q.EntityID)
	if utf8.RuneCountInString(f.EntityID) > maxAuditEntityIDLen {
		return f, apierr.Validation("Entity id must be 320 characters or fewer.")
	}
	var err error
	if f.From, err = parseAuditTime("from", q.From); err != nil {
		return f, err
	}
	if f.To, err = parseAuditTime("to", q.To); err != nil {
		return f, err
	}
	if f.From != nil && f.To != nil && !f.From.Before(*f.To) {
		return f, apierr.Validation("from must be before to.")
	}
	if f.Cursor, err = parseAuditCursor(q.Cursor); err != nil {
		return f, err
	}
	f.Limit = q.Limit
	if f.Limit <= 0 || f.Limit > auditPageMax {
		f.Limit = auditPageMax
	}
	return f, nil
}

func parseAuditTime(name, value string) (*time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return nil, apierr.Validation(name + " must be a date and time.")
	}
	return &t, nil
}

func parseAuditCursor(value string) (int64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n <= 0 {
		return 0, apierr.Validation("cursor must be an audit entry id.")
	}
	return n, nil
}
