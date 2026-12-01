package repos_test

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/productexit/productexit/server/internal/db"
	"github.com/productexit/productexit/server/internal/migrate"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/migrations"
)

// Integration test: requires TEST_DATABASE_URL.
func TestEmailOutboxCounts(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" || testing.Short() {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := db.NewPool(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := migrate.Run(ctx, pool, migrations.FS, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	// In a transaction that is rolled back: nothing is left for a sender, and
	// other tests' rows only raise the counts.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	before, err := repos.EmailOutboxCounts(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `
		WITH u AS (
			INSERT INTO users (email, password_hash, display_name)
			VALUES ('outbox-counts@productexit.invalid', 'x', 'Outbox') RETURNING id
		)
		INSERT INTO email_outbox (user_id, template_key, dedupe_key, status, send_after)
		SELECT u.id, 'test', 'outbox-counts:' || v.key, v.status, now() + v.after
		FROM u, (VALUES ('due', 'pending', interval '-2 hours'), ('later', 'pending', interval '1 day'),
		                ('failed', 'failed', interval '-3 hours'), ('sent', 'sent', interval '-4 hours')) AS v(key, status, after)`); err != nil {
		t.Fatal(err)
	}
	got, err := repos.EmailOutboxCounts(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	if got.Pending-before.Pending != 2 || got.Due-before.Due != 1 || got.Failed-before.Failed != 1 {
		t.Errorf("counts = %+v, before = %+v", got, before)
	}
	if got.OldestDueAge < 2*time.Hour-time.Minute {
		t.Errorf("oldest due age = %s", got.OldestDueAge)
	}
}
