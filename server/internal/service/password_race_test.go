package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/repos"
)

// Someone who knows the old password starts a change just before the owner's
// reset commits. The change must not replace the password the owner just set.
func TestChangePasswordNeverOverwritesAPasswordResetMeanwhile(t *testing.T) {
	svc := newTestAuthService(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	const old, owners, intruders = "the-old-password", "the-owners-new-password", "the-intruders-password"
	email := "race-" + uuid.NewString() + "@example.com"
	sess, err := svc.Signup(ctx, email, old, "Owner")
	if err != nil {
		t.Fatal(err)
	}
	cleanupUsers(t, svc.pool, sess.User.ID)
	hash, err := auth.HashPassword(owners)
	if err != nil {
		t.Fatal(err)
	}

	// The reset has written the new password but not committed.
	reset, err := svc.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reset.Rollback(context.Background()) }()
	var resetPID int
	if err := reset.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&resetPID); err != nil {
		t.Fatal(err)
	}
	if err := repos.UpdatePasswordHash(ctx, reset, sess.User.ID, hash); err != nil {
		t.Fatal(err)
	}

	changed := make(chan error, 1)
	go func() { changed <- svc.ChangePassword(ctx, sess.User.ID, old, intruders, "") }()
	// Commit once the change has checked the old password and waits for the row.
	for waiting := false; !waiting; {
		select {
		case err := <-changed:
			t.Fatalf("the change finished before the reset: %v", err)
		case <-time.After(10 * time.Millisecond):
		}
		if err := svc.pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE $1 = ANY (pg_blocking_pids(pid)))`, resetPID).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
	}
	if err := reset.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	err = <-changed
	if err == nil {
		t.Error("the change must be refused")
	} else {
		wantCode(t, err, "CONFLICT")
	}
	if _, err := svc.Login(ctx, email, intruders); err == nil {
		t.Error("the intruder's password must not work")
	}
	if _, err := svc.Login(ctx, email, owners); err != nil {
		t.Errorf("the owner's new password must work: %v", err)
	}
}
