package ratelimit

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/metrics"
)

func TestJanitorCountsItsErrors(t *testing.T) {
	pool, err := pgxpool.New(context.Background(), "postgres://nobody:nothing@127.0.0.1:1/none?connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		NewPostgres(pool).RunJanitor(ctx, 10*time.Millisecond)
		close(done)
	}()
	defer func() { cancel(); <-done }()

	deadline := time.Now().Add(10 * time.Second)
	for {
		rec := httptest.NewRecorder()
		metrics.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
		body := rec.Body.String()
		if strings.Contains(body, `productexit_loop_errors_total{loop="rate_limit_janitor"}`) &&
			!strings.Contains(body, `productexit_loop_errors_total{loop="rate_limit_janitor"} 0`+"\n") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the janitor's errors were not counted")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
