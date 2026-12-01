package metrics_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/safego"
)

func scrape(h http.Handler) string {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	return rec.Body.String()
}

func value(t *testing.T, body, series string) float64 {
	t.Helper()
	for _, line := range strings.Split(body, "\n") {
		if v, ok := strings.CutPrefix(line, series+" "); ok {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				t.Fatal(err)
			}
			return f
		}
	}
	t.Fatalf("no series %s", series)
	return 0
}

func TestLoopInstrumentation(t *testing.T) {
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	loop := metrics.NewLoop("test_loop", 30*time.Second)
	check := func(step string, runs, errs float64, succeeded bool) {
		t.Helper()
		body := scrape(metrics.Handler())
		get := func(name string) float64 { return value(t, body, "productexit_"+name+`{loop="test_loop"}`) }
		if get("loop_runs_total") != runs || get("loop_errors_total") != errs {
			t.Errorf("%s: runs = %v, errors = %v; want %v, %v", step, get("loop_runs_total"), get("loop_errors_total"), runs, errs)
		}
		run, ok := get("loop_last_run_timestamp_seconds"), get("loop_last_success_timestamp_seconds")
		if runs > 0 && run == 0 {
			t.Errorf("%s: no last run time", step)
		}
		if succeeded != (runs > 0 && ok == run) {
			t.Errorf("%s: last run = %v, last success = %v, want success %v", step, run, ok, succeeded)
		}
		if get("loop_interval_seconds") != 30 || get("loop_registered_timestamp_seconds") == 0 {
			t.Errorf("%s: interval or registration time missing", step)
		}
	}
	check("registered", 0, 0, false)

	ctx := context.Background()
	loop.Run(ctx, func(context.Context) {})
	check("success", 1, 0, true)

	time.Sleep(time.Millisecond)
	loop.Run(ctx, func(ctx context.Context) {
		// Logged and swallowed, twice, then the iteration carries on.
		metrics.Fail(ctx, errors.New("one"))
		metrics.Fail(context.WithoutCancel(ctx), errors.New("two"))
		metrics.Fail(ctx, nil)
	})
	check("swallowed errors", 2, 2, false)

	loop.Run(ctx, func(ctx context.Context) {
		safego.Run(ctx, "task", func() { panic("bad row") })
	})
	check("recovered panic", 3, 3, false)

	loop.Run(ctx, func(context.Context) {})
	check("recovery", 4, 3, true)

	cancelled, cancel := context.WithCancel(ctx)
	time.Sleep(time.Millisecond)
	loop.Run(cancelled, func(ctx context.Context) {
		cancel()
		metrics.Fail(ctx, ctx.Err())
	})
	check("shutdown", 5, 3, false)
}

func TestHTTPMethodsAreBounded(t *testing.T) {
	metrics.ObserveHTTP("BREW", "unmatched", 405, time.Millisecond)
	body := scrape(metrics.Handler())
	if strings.Contains(body, "BREW") || !strings.Contains(body, `method="other",route="unmatched",status="405"`) {
		t.Error("an unknown method should be counted as other")
	}
}

func TestOutboxCollector(t *testing.T) {
	body := scrape(metrics.Handler(metrics.NewOutboxCollector(func(context.Context) (metrics.OutboxStats, error) {
		return metrics.OutboxStats{Pending: 4, Due: 2, Failed: 3, OldestDueAge: 90 * time.Second}, nil
	})))
	for series, want := range map[string]float64{
		"productexit_email_outbox_up":                     1,
		`productexit_email_outbox_rows{status="pending"}`: 4,
		`productexit_email_outbox_rows{status="failed"}`:  3,
		"productexit_email_outbox_due_rows":               2,
		"productexit_email_outbox_oldest_due_age_seconds": 90,
	} {
		if got := value(t, body, series); got != want {
			t.Errorf("%s = %v, want %v", series, got, want)
		}
	}

	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	body = scrape(metrics.Handler(metrics.NewOutboxCollector(func(context.Context) (metrics.OutboxStats, error) {
		return metrics.OutboxStats{}, errors.New("database down")
	})))
	if value(t, body, "productexit_email_outbox_up") != 0 || strings.Contains(body, "productexit_email_outbox_rows{") {
		t.Error("a failed read must report down and no counts")
	}
}

// A renamed metric would silently disarm its alert.
func TestAlertRulesUseExistingMetrics(t *testing.T) {
	rules, err := os.ReadFile("../../../deploy/monitoring/alerts.yml")
	if err != nil {
		t.Skipf("alert rules not found: %v", err)
	}
	metrics.ObserveHTTP("GET", "unmatched", 200, time.Millisecond)
	metrics.NewLoop("alert_test_loop", time.Second)
	body := scrape(metrics.Handler(metrics.NewOutboxCollector(func(context.Context) (metrics.OutboxStats, error) {
		return metrics.OutboxStats{}, nil
	})))
	used := regexp.MustCompile(`\bproductexit_[a-z_]+`).FindAllString(string(rules), -1)
	if len(used) == 0 {
		t.Fatal("no metrics found in the alert rules")
	}
	for _, name := range used {
		if !regexp.MustCompile(`(?m)^# TYPE ` + name + ` `).MatchString(body) {
			t.Errorf("alerts.yml uses %s, which the API doesn't export", name)
		}
	}
}
