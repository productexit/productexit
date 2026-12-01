package service

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAuditLogFiltersAndPagination(t *testing.T) {
	authSvc := newTestAuthService(t)
	adminSvc := NewAdminService(authSvc.pool)
	ctx := context.Background()
	pool := authSvc.pool

	adminSess, err := authSvc.Signup(ctx, "audit-admin-"+uuid.NewString()+"@example.com", "a-long-password", "Ada Admin")
	if err != nil {
		t.Fatalf("signup admin: %v", err)
	}
	memberSess, err := authSvc.Signup(ctx, "audit-member-"+uuid.NewString()+"@example.com", "a-long-password", "Mia Member")
	if err != nil {
		t.Fatalf("signup member: %v", err)
	}
	supportSess, err := authSvc.Signup(ctx, "audit-support-"+uuid.NewString()+"@example.com", "a-long-password", "Sam Support")
	if err != nil {
		t.Fatalf("signup support: %v", err)
	}
	adminID, memberID, supportID := adminSess.User.ID, memberSess.User.ID, supportSess.User.ID
	dealEntity := uuid.NewString()
	pageEntity := uuid.NewString()
	owners := []uuid.UUID{adminID, memberID, supportID}
	entityIDs := []string{adminID.String(), memberID.String(), supportID.String(), dealEntity, pageEntity}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_log WHERE actor_id = ANY($1) OR entity_id = ANY($2)`, owners, entityIDs)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = ANY($1)`, owners)
	})
	if _, err := pool.Exec(ctx, `UPDATE users SET platform_role = 'admin' WHERE id = $1`, adminID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET platform_role = 'support' WHERE id = $1`, supportID); err != nil {
		t.Fatal(err)
	}
	// Signup writes its own rows. Drop them so the counts below are exact.
	if _, err := pool.Exec(ctx, `DELETE FROM audit_log WHERE actor_id = ANY($1) OR entity_id = ANY($2)`, owners, entityIDs); err != nil {
		t.Fatal(err)
	}

	t1 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	t2 := t1.Add(time.Hour)
	t3 := t1.Add(2 * time.Hour)
	roleID := insertAudit(t, pool, &adminID, "user.role_changed", "user", memberID.String(),
		`{"from":"user","to":"support","ip":"203.0.113.4"}`, t2)
	insertAudit(t, pool, &adminID, "user.suspended", "user", memberID.String(), `{"reason":"spam"}`, t3)
	insertAudit(t, pool, nil, "deal.escrow_funded", "deal", dealEntity, `{"amountCents":5000}`, t1)
	var pageIDs []int64
	for i := 0; i < 3; i++ {
		pageIDs = append(pageIDs, insertAudit(t, pool, &adminID, "listing.removed", "listing", pageEntity, `{}`, t1.Add(time.Duration(i)*time.Minute)))
	}

	_, err = adminSvc.AuditLog(ctx, memberID, AuditQuery{})
	wantCode(t, err, "FORBIDDEN")
	_, err = adminSvc.AuditLog(ctx, supportID, AuditQuery{})
	wantCode(t, err, "FORBIDDEN")

	byActor, err := adminSvc.AuditLog(ctx, adminID, AuditQuery{ActorID: adminID.String()})
	if err != nil {
		t.Fatalf("actor: %v", err)
	}
	if len(byActor.Entries) != 5 {
		t.Fatalf("actor rows = %d, want 5", len(byActor.Entries))
	}
	role, err := adminSvc.AuditLog(ctx, adminID, AuditQuery{ActorID: adminID.String(), Action: "user.role_changed"})
	if err != nil {
		t.Fatalf("action: %v", err)
	}
	if len(role.Entries) != 1 || role.Entries[0].ID != roleID || role.Entries[0].ActorName != "Ada Admin" {
		t.Fatalf("role rows = %+v", role.Entries)
	}
	if role.Entries[0].Data["ip"] != "203.0.113.4" || role.Entries[0].Data["to"] != "support" {
		t.Fatalf("role data = %+v, want the recorded ip and roles", role.Entries[0].Data)
	}
	// A prefix is not a match: money and role searches name the action.
	prefix, err := adminSvc.AuditLog(ctx, adminID, AuditQuery{ActorID: adminID.String(), Action: "user.role"})
	if err != nil {
		t.Fatalf("prefix: %v", err)
	}
	if len(prefix.Entries) != 0 {
		t.Fatalf("prefix rows = %d, want 0", len(prefix.Entries))
	}

	funded, err := adminSvc.AuditLog(ctx, adminID, AuditQuery{Entity: "deal", EntityID: dealEntity})
	if err != nil {
		t.Fatalf("entity: %v", err)
	}
	if len(funded.Entries) != 1 || funded.Entries[0].ActorID != nil || funded.Entries[0].ActorName != "System" || funded.Entries[0].Action != "deal.escrow_funded" {
		t.Fatalf("funded = %+v", funded.Entries)
	}

	window, err := adminSvc.AuditLog(ctx, adminID, AuditQuery{
		ActorID: adminID.String(),
		From:    "2026-01-01T01:00:00.000Z",
		To:      t3.Format(time.RFC3339Nano),
	})
	if err != nil {
		t.Fatalf("window: %v", err)
	}
	if len(window.Entries) != 1 || window.Entries[0].ID != roleID {
		t.Fatalf("window = %+v, want only the role change", window.Entries)
	}

	first, err := adminSvc.AuditLog(ctx, adminID, AuditQuery{Entity: "listing", EntityID: pageEntity, Limit: 2})
	if err != nil {
		t.Fatalf("page 1: %v", err)
	}
	if len(first.Entries) != 2 || first.Entries[0].ID != pageIDs[2] || first.Entries[1].ID != pageIDs[1] || first.NextCursor != strconv.FormatInt(pageIDs[1], 10) {
		t.Fatalf("page 1 = %+v cursor %q, ids %v", first.Entries, first.NextCursor, pageIDs)
	}
	second, err := adminSvc.AuditLog(ctx, adminID, AuditQuery{Entity: "listing", EntityID: pageEntity, Cursor: first.NextCursor, Limit: 2})
	if err != nil {
		t.Fatalf("page 2: %v", err)
	}
	if len(second.Entries) != 1 || second.Entries[0].ID != pageIDs[0] || second.NextCursor != "" {
		t.Fatalf("page 2 = %+v cursor %q", second.Entries, second.NextCursor)
	}

	_, err = adminSvc.AuditLog(ctx, adminID, AuditQuery{ActorID: "not-a-uuid"})
	wantCode(t, err, "VALIDATION_FAILED")
	_, err = adminSvc.AuditLog(ctx, adminID, AuditQuery{Cursor: "0"})
	wantCode(t, err, "VALIDATION_FAILED")
	_, err = adminSvc.AuditLog(ctx, adminID, AuditQuery{From: "yesterday"})
	wantCode(t, err, "VALIDATION_FAILED")
	_, err = adminSvc.AuditLog(ctx, adminID, AuditQuery{From: t3.Format(time.RFC3339), To: t2.Format(time.RFC3339)})
	wantCode(t, err, "VALIDATION_FAILED")
}

func insertAudit(t *testing.T, pool *pgxpool.Pool, actor *uuid.UUID, action, entity, entityID, data string, at time.Time) int64 {
	t.Helper()
	var id int64
	err := pool.QueryRow(context.Background(), `
		INSERT INTO audit_log (actor_id, action, entity, entity_id, data, created_at)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6)
		RETURNING id`, actor, action, entity, entityID, data, at).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}
