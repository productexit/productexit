package service

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

func TestRequeueFailedEmails(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	admin := NewAdminService(pool)
	user, support := newUser(t, pool, "Recipient"), newStaff(t, pool, models.RoleSupport)
	cleanupUsers(t, pool, user)
	adminID := newStaff(t, pool, models.RoleAdmin)

	insert := func(template, status, age string) uuid.UUID {
		var id uuid.UUID
		if err := pool.QueryRow(ctx, `INSERT INTO email_outbox (user_id, template_key, dedupe_key, status, attempts, last_error, created_at)
			VALUES ($1, $2, $3, $4, 6, 'smtp refused', now() - $5::interval) RETURNING id`,
			user, template, template+":"+uuid.NewString(), status, age).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	one := insert("offer_received", "failed", "1 hour")
	bulkA := insert("offer_declined", "failed", "1 hour")
	bulkB := insert("offer_declined", "failed", "2 days")
	stale := insert("offer_declined", "failed", "8 days")
	sent := insert("offer_declined", "sent", "1 hour")

	_, err := admin.RequeueFailedEmails(ctx, support, RequeueEmailsInput{IDs: []uuid.UUID{one}})
	wantCode(t, err, "FORBIDDEN")
	_, err = admin.RequeueFailedEmails(ctx, adminID, RequeueEmailsInput{})
	wantCode(t, err, "VALIDATION_FAILED")
	_, err = admin.RequeueFailedEmails(ctx, adminID, RequeueEmailsInput{IDs: []uuid.UUID{one}, Template: "offer_received"})
	wantCode(t, err, "VALIDATION_FAILED")
	_, err = admin.RequeueFailedEmails(ctx, adminID, RequeueEmailsInput{Template: "not_a_template"})
	wantCode(t, err, "VALIDATION_FAILED")

	// One row, by id; a sent row named alongside it is left alone.
	res, err := admin.RequeueFailedEmails(ctx, adminID, RequeueEmailsInput{IDs: []uuid.UUID{one, sent}})
	if err != nil || res.Requeued != 1 {
		t.Fatalf("single requeue = %+v %v", res, err)
	}
	// Bulk by template: only the last seven days' failed rows.
	if res, err = admin.RequeueFailedEmails(ctx, adminID, RequeueEmailsInput{Template: "offer_declined"}); err != nil || res.Requeued != 2 {
		t.Fatalf("bulk requeue = %+v %v", res, err)
	}
	for id, want := range map[uuid.UUID]string{one: "pending", bulkA: "pending", bulkB: "pending", stale: "failed", sent: "sent"} {
		var status, lastError string
		var attempts int
		_ = pool.QueryRow(ctx, `SELECT status, attempts, last_error FROM email_outbox WHERE id = $1`, id).Scan(&status, &attempts, &lastError)
		if status != want || (want == "pending" && (attempts != 0 || lastError != "")) {
			t.Fatalf("%s: status=%s attempts=%d err=%q, want %s", id, status, attempts, lastError, want)
		}
	}
	var audits int
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM audit_log WHERE action = 'email.requeued' AND actor_id = $1`, adminID).Scan(&audits)
	if audits != 3 {
		t.Fatalf("audit rows = %d", audits)
	}
	// Nothing left to requeue is not an error.
	if res, err = admin.RequeueFailedEmails(ctx, adminID, RequeueEmailsInput{Template: "offer_declined"}); err != nil || res.Requeued != 0 {
		t.Fatalf("second bulk = %+v %v", res, err)
	}
}
