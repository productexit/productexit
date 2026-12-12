package ratelimit

import (
	"context"
	"io"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/db"
	"github.com/productexit/productexit/server/internal/migrate"
	"github.com/productexit/productexit/server/migrations"
)

func TestPostgresLimiter(t *testing.T) {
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
	if err := migrate.Run(ctx, pool, migrations.FS, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	l := NewPostgres(pool)
	key := "test:" + uuid.NewString()
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM rate_limits WHERE key LIKE 'test:%'`) })

	for i := 1; i <= 3; i++ {
		if ok, _ := l.Allow(ctx, key, 3, time.Hour); !ok {
			t.Fatalf("hit %d should be allowed", i)
		}
	}
	ok, retry := l.Allow(ctx, key, 3, time.Hour)
	if ok || retry <= 0 || retry > time.Hour {
		t.Fatalf("4th hit: ok=%v retry=%v", ok, retry)
	}
	if ok, _ := l.Allow(ctx, "test:"+uuid.NewString(), 3, time.Hour); !ok {
		t.Fatal("another key is unaffected")
	}

	// An expired window is removed by the janitor.
	old := "test:" + uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO rate_limits (key, window_start, expires_at, count) VALUES ($1, now() - interval '2 hours', now() - interval '1 hour', 9)`, old); err != nil {
		t.Fatal(err)
	}
	if err := l.DeleteExpired(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM rate_limits WHERE key = $1`, old).Scan(&n); err != nil || n != 0 {
		t.Fatalf("expired row still there: n=%d err=%v", n, err)
	}
}

// A refunded hit leaves room for another, in the window it was counted in, and
// concurrent reservations can't slip past the limit together.
func TestReserveCountsOnlyWhatIsNotRefunded(t *testing.T) {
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
	if err := migrate.Run(ctx, pool, migrations.FS, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	user := uuid.NewString()
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM rate_limits WHERE key LIKE '%' || $1`, user) })
	p := NewPolicy(NewPostgres(pool), nil)
	limit := Defaults["password_check_user"].Limit

	for i := range limit * 2 {
		// The refund must land even when the request that asked is over.
		reqCtx, cancel := context.WithCancel(ctx)
		ok, _, refund := p.Reserve(reqCtx, user, "password_check_user")
		cancel()
		if !ok {
			t.Fatalf("attempt %d refused although every earlier one was refunded", i+1)
		}
		refund()
	}

	var allowed atomic.Int32
	var wg sync.WaitGroup
	for range limit * 3 {
		wg.Go(func() {
			if ok, _, _ := p.Reserve(ctx, user, "password_check_user"); ok {
				allowed.Add(1)
			}
		})
	}
	wg.Wait()
	if int(allowed.Load()) != limit {
		t.Fatalf("%d concurrent attempts allowed, want %d", allowed.Load(), limit)
	}
	if ok, retry, _ := p.Reserve(ctx, user, "password_check_user"); ok || retry <= 0 {
		t.Fatalf("over the limit: ok=%v retry=%v", ok, retry)
	}
}

func TestNilPolicyReserves(t *testing.T) {
	var p *Policy
	ok, _, refund := p.Reserve(context.Background(), "x", "password_check_user")
	refund()
	if !ok {
		t.Fatal("a nil policy must allow")
	}
}
