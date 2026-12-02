package leader

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func testURL(t *testing.T) string {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" || testing.Short() {
		t.Skip("TEST_DATABASE_URL not set")
	}
	return url
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestLockKeyIsPositive(t *testing.T) {
	if lockKey("a") == lockKey("b") {
		t.Fatal("names share a key")
	}
	for _, n := range []string{"", "auction_closer", "email_sender", "zzzzzzzz"} {
		if lockKey(n) < 0 {
			t.Fatalf("negative key for %q", n)
		}
	}
}

func TestNoDatabaseMeansNotLeading(t *testing.T) {
	e := New("postgres://nobody:x@127.0.0.1:1/none?sslmode=disable&connect_timeout=1", quiet())
	defer e.Close(context.Background())
	if e.Lead(context.Background(), "loop") {
		t.Fatal("led without a database")
	}
	// Backing off: the second call doesn't dial again.
	if e.Lead(context.Background(), "loop") || e.backoff != minBackoff {
		t.Fatalf("backoff = %v", e.backoff)
	}
}

func TestTwoLeadersContend(t *testing.T) {
	url := testURL(t)
	ctx := context.Background()
	a, b := New(url, quiet()), New(url, quiet())
	defer a.Close(ctx)
	defer b.Close(ctx)

	if !a.Lead(ctx, "test_loop_one") {
		t.Fatal("a should lead a free loop")
	}
	if b.Lead(ctx, "test_loop_one") {
		t.Fatal("b led a loop a holds")
	}
	// Re-checking doesn't stack the lock: one Close releases it.
	for range 3 {
		if !a.Lead(ctx, "test_loop_one") {
			t.Fatal("a lost its lock on re-check")
		}
	}
	// Locks are per loop, so b can lead another one.
	if !b.Lead(ctx, "test_loop_two") || a.Lead(ctx, "test_loop_two") {
		t.Fatal("second loop should belong to b")
	}

	// a shuts down: Watch hands its loop to b without b's loop ticking.
	a.Close(ctx)
	if a.Lead(ctx, "test_loop_one") {
		t.Fatal("closed elector still leads")
	}
	b.refresh(ctx)
	if !b.held["test_loop_one"] {
		t.Fatal("b did not take over after a released")
	}
	if !b.Lead(ctx, "test_loop_one") {
		t.Fatal("b should lead after taking over")
	}
}

func TestLockLostWhenConnectionDrops(t *testing.T) {
	url := testURL(t)
	ctx := context.Background()
	a, b := New(url, quiet()), New(url, quiet())
	defer a.Close(ctx)
	defer b.Close(ctx)

	if !a.Lead(ctx, "test_loop_drop") || b.Lead(ctx, "test_loop_drop") {
		t.Fatal("a should lead")
	}
	pid := a.conn.PgConn().PID()

	// Kill a's session from outside, as a failover or network cut would.
	admin, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = admin.Close(ctx) }()
	if _, err := admin.Exec(ctx, "SELECT pg_terminate_backend($1)", pid); err != nil {
		t.Fatal(err)
	}
	// The server releases the lock once the backend has gone.
	deadline := time.Now().Add(5 * time.Second)
	for !b.Lead(ctx, "test_loop_drop") {
		if time.Now().After(deadline) {
			t.Fatal("b never took over")
		}
		time.Sleep(50 * time.Millisecond)
	}

	// a notices on its next check, stops leading and reconnects as a follower.
	if a.Lead(ctx, "test_loop_drop") {
		t.Fatal("a still leads after its connection died")
	}
	if a.held["test_loop_drop"] {
		t.Fatal("a's state still says leading")
	}
	if a.Lead(ctx, "test_loop_drop") {
		t.Fatal("a took the lock b holds")
	}
	if a.conn == nil || a.conn.PgConn().PID() == pid {
		t.Fatal("a did not reconnect")
	}

	// And takes it back when b goes away.
	b.Close(ctx)
	if !a.Lead(ctx, "test_loop_drop") {
		t.Fatal("a did not take back the loop")
	}
}
