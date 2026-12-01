package service

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestWaitlistJoinDuplicateInvalidAndToggle(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	svc := NewWaitlistService(pool)
	email := "wl-" + time.Now().Format("150405.000000") + "@example.com"
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM waitlist_signups WHERE email = lower($1)`, email) })

	for _, bad := range []string{"", "nope", "a@b"} {
		if err := svc.Join(ctx, bad, "buyer", ""); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
	if err := svc.Join(ctx, email, "astronaut", ""); err == nil {
		t.Fatal("bad role accepted")
	}
	before, err := svc.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// A repeat, in any case, succeeds and adds nothing.
	for _, e := range []string{strings.ToUpper(email), email} {
		if err := svc.Join(ctx, e, "seller", ""); err != nil {
			t.Fatal(err)
		}
	}
	after, _ := svc.Status(ctx)
	if after.Count != before.Count+1 {
		t.Fatalf("count %d -> %d", before.Count, after.Count)
	}
	var buf bytes.Buffer
	if err := svc.ExportCSV(ctx, &buf); err != nil || !strings.Contains(buf.String(), email+",seller,waitlist_panel,") {
		t.Fatalf("csv err=%v body=%q", err, buf.String())
	}

	// Public settings follow the toggle.
	settings := NewSettingsService(pool)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `UPDATE platform_settings SET value = 'false' WHERE key = 'waitlist_mode'`)
	})
	var actor uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&actor); err != nil {
		t.Skip("no user to attribute the audit row to")
	}
	if err := svc.SetEnabled(ctx, actor, true); err != nil {
		t.Fatal(err)
	}
	if got, err := settings.Public(ctx); err != nil || !got.WaitlistMode {
		t.Fatalf("waitlist mode = %v, %v", got.WaitlistMode, err)
	}
	if err := svc.SetEnabled(ctx, actor, false); err != nil {
		t.Fatal(err)
	}
	if got, _ := settings.Public(ctx); got.WaitlistMode {
		t.Fatal("still on")
	}
}
