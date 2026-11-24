package ratelimit

import (
	"context"
	"io"
	"log/slog"
	"os"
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
