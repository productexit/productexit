package repos

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// AuditListFilter narrows the admin audit log. Action and entity are exact.
// A positive Cursor is an entry id: the page is rows with a smaller id.
type AuditListFilter struct {
	ActorID  *uuid.UUID
	Action   string
	Entity   string
	EntityID string
	From     *time.Time // inclusive
	To       *time.Time // exclusive
	Cursor   int64
	Limit    int
}

// ListAuditLog returns one page of the audit log, newest id first.
// An actor filter uses audit_log_actor_idx, an action filter uses
// audit_log_action_idx, and entity plus entity id uses audit_log_entity_idx.
// An unfiltered page reads the primary key.
func ListAuditLog(ctx context.Context, db DBTX, f AuditListFilter) (models.AuditLogPage, error) {
	if f.Limit <= 0 || f.Limit > 50 {
		f.Limit = 50
	}
	var conds []string
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		conds = append(conds, strings.ReplaceAll(cond, "?", fmt.Sprintf("$%d", len(args))))
	}
	if f.ActorID != nil {
		add("a.actor_id = ?", *f.ActorID)
	}
	if f.Action != "" {
		add("a.action = ?", f.Action)
	}
	if f.Entity != "" {
		add("a.entity = ?", f.Entity)
	}
	if f.EntityID != "" {
		add("a.entity_id = ?", f.EntityID)
	}
	if f.From != nil {
		add("a.created_at >= ?", *f.From)
	}
	if f.To != nil {
		add("a.created_at < ?", *f.To)
	}
	if f.Cursor > 0 {
		add("a.id < ?", f.Cursor)
	}
	sql := `
		SELECT a.id, a.actor_id, COALESCE(u.display_name, 'System'), a.action, a.entity, a.entity_id, a.data, a.created_at
		FROM audit_log a
		LEFT JOIN users u ON u.id = a.actor_id`
	if len(conds) > 0 {
		sql += " WHERE " + strings.Join(conds, " AND ")
	}
	args = append(args, f.Limit+1)
	sql += fmt.Sprintf(" ORDER BY a.id DESC LIMIT $%d", len(args))

	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		return models.AuditLogPage{}, err
	}
	defer rows.Close()
	page := models.AuditLogPage{Entries: []models.AuditLogEntry{}}
	for rows.Next() {
		var e models.AuditLogEntry
		var raw []byte
		if err := rows.Scan(&e.ID, &e.ActorID, &e.ActorName, &e.Action, &e.Entity, &e.EntityID, &raw, &e.CreatedAt); err != nil {
			return models.AuditLogPage{}, err
		}
		e.Data = map[string]any{}
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &e.Data)
		}
		if e.Data == nil {
			e.Data = map[string]any{}
		}
		page.Entries = append(page.Entries, e)
	}
	if err := rows.Err(); err != nil {
		return models.AuditLogPage{}, err
	}
	if len(page.Entries) > f.Limit {
		page.Entries = page.Entries[:f.Limit]
		page.NextCursor = strconv.FormatInt(page.Entries[len(page.Entries)-1].ID, 10)
	}
	return page, nil
}
