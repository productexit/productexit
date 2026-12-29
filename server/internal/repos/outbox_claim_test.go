package repos_test

import (
	"context"
	"log/slog"
	"os"
	"testing"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/db"
	"github.com/productexit/productexit/server/internal/migrate"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/migrations"
)

// The sender passes no recipients in production (nil, which pgx sends as SQL
// NULL), and that must mean everyone. Other tests name recipients so they
// never send someone else's mail, so only this one covers it.
// Integration test: requires TEST_DATABASE_URL.
func TestClaimDueEmailWithoutRecipientsTakesAnyone(t *testing.T) {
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
	// In a transaction that is rolled back, so nothing is left for a sender.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Due long before any other row, so it is the first one claimed.
	var id uuid.UUID
	if err := tx.QueryRow(ctx, `
		WITH u AS (
			INSERT INTO users (email, password_hash, display_name)
			VALUES ('outbox-claim@productexit.invalid', 'x', 'Outbox') RETURNING id
		)
		INSERT INTO email_outbox (user_id, template_key, dedupe_key, send_after)
		SELECT u.id, 'test', 'outbox-claim:due', '2000-01-01' FROM u RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for name, only := range map[string][]uuid.UUID{"nil": nil, "empty": {}} {
		got, err := repos.ClaimDueEmail(ctx, tx, only)
		if err != nil {
			t.Errorf("%s recipients: %v", name, err)
		} else if got.ID != id {
			t.Errorf("%s recipients: claimed %s, want %s", name, got.ID, id)
		}
	}
}
