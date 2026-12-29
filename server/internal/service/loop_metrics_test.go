package service

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/escrowcom"
	"github.com/productexit/productexit/server/internal/githubapp"
	"github.com/productexit/productexit/server/internal/metrics"
)

func metricValue(t *testing.T, series string) float64 {
	t.Helper()
	rec := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	for _, line := range strings.Split(rec.Body.String(), "\n") {
		if v, ok := strings.CutPrefix(line, series+" "); ok {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				t.Fatalf("%s: %v", line, err)
			}
			return f
		}
	}
	return -1
}

// Every loop logs its errors and carries on. With the database unreachable,
// each one must still count them, and must not claim success.
func TestEveryLoopCountsItsErrors(t *testing.T) {
	pool, err := pgxpool.New(context.Background(), "postgres://nobody:nothing@127.0.0.1:1/none?connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	previous := slog.Default()
	slog.SetDefault(logger)
	t.Cleanup(func() { slog.SetDefault(previous) })

	const every = 20 * time.Millisecond
	deals := NewDealService(pool)
	offers := NewOfferService(pool)
	auth := &AuthService{pool: pool}
	accounts := NewAccountService(pool, auth, nil, t.TempDir(), "http://localhost")
	github := NewGitHubService(pool, deals, nil, GitHubOptions{})
	github.override = &githubapp.Client{}
	escrow := NewEscrowService(pool, &escrowcom.Client{}, deals, EscrowOptions{})

	loops := map[string]func(context.Context){
		"auction_closer": func(ctx context.Context) { NewAuctionService(pool, logger).RunCloser(ctx, every) },
		"email_sender":   func(ctx context.Context) { NewNotificationService(pool, logger, nil, "", "").RunSender(ctx, every) },
		"push_sender":    func(ctx context.Context) { NewPushService(pool, logger, mapSettings{}).RunSender(ctx, every) },
		"fx_refresher": func(ctx context.Context) {
			NewFXService(pool, logger).WithFeedURL("http://127.0.0.1:1").RunRefresher(ctx, every)
		},
		"newsletter_scheduler": func(ctx context.Context) {
			NewNewsletterService(pool, logger, nil, "", nil).RunScheduler(ctx, every)
		},
		"scheduled_emails": func(ctx context.Context) {
			NewWeeklyEmailService(pool, logger, nil, nil, nil).RunScheduler(ctx, every)
		},
		"escrow_syncer":         func(ctx context.Context) { escrow.RunSyncer(ctx, every) },
		"watch_scheduler":       func(ctx context.Context) { NewWatchService(pool, logger, "").RunScheduler(ctx, every) },
		"offer_expirer":         func(ctx context.Context) { offers.RunExpirer(ctx, logger, every) },
		"exclusivity_reminders": func(ctx context.Context) { deals.RunExclusivityReminders(ctx, logger, every) },
		"review_scheduler":      func(ctx context.Context) { NewReviewService(pool, logger).RunScheduler(ctx, every) },
		"github_syncer":         func(ctx context.Context) { github.RunSyncer(ctx, every) },
		"social_poster": func(ctx context.Context) {
			NewSocialService(pool, logger, nil, NewListingService(pool), nil, "").RunPoster(ctx, every)
		},
		"indexnow_announcer": func(ctx context.Context) {
			NewIndexNowService(pool, logger, nil, "http://127.0.0.1:1").RunAnnouncer(ctx, every)
		},
		"promotion_scheduler": func(ctx context.Context) { NewPromotionService(pool, logger).RunScheduler(ctx, every) },
		"boost_scheduler": func(ctx context.Context) {
			NewBoostService(pool, logger, NewListingService(pool), nil, "", nil).RunScheduler(ctx, every)
		},
		"boost_launcher": func(ctx context.Context) {
			NewBoostService(pool, logger, NewListingService(pool), nil, "", nil).WithMeta(metaTestSettings).RunLauncher(ctx, every)
		},
		"boost_syncer": func(ctx context.Context) {
			NewBoostService(pool, logger, NewListingService(pool), nil, "", nil).WithMeta(metaTestSettings).RunSyncer(ctx, every)
		},
		"proof_of_funds_maintainer": func(ctx context.Context) { NewBuyerService(pool, logger).RunMaintainer(ctx, every) },
		"analytics_scheduler": func(ctx context.Context) {
			NewAnalyticsService(pool, logger, "secret", "http://localhost").RunScheduler(ctx, every)
		},
		"revenue_importer": func(ctx context.Context) {
			NewRevenueService(pool, nil, nil, logger, RevenueOptions{}).Run(ctx, every)
		},
		"traffic_importer": func(ctx context.Context) {
			NewTrafficService(pool, nil, nil, logger).RunImporter(ctx, every)
		},
		"account_deleter":   func(ctx context.Context) { accounts.RunDeleter(ctx, every) },
		"data_exporter":     func(ctx context.Context) { accounts.RunExporter(ctx, every) },
		"referral_approver": func(ctx context.Context) { NewReferralService(pool, "").RunApprover(ctx, every) },
		"deal_schedules":    func(ctx context.Context) { NewDealStructuresService(pool, auth).RunSchedules(ctx, every) },
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{}, len(loops))
	for _, run := range loops {
		go func() {
			run(ctx)
			done <- struct{}{}
		}()
	}
	defer func() {
		cancel()
		for range loops {
			<-done
		}
	}()

	deadline := time.Now().Add(30 * time.Second)
	for name := range loops {
		label := `{loop="` + name + `"}`
		for metricValue(t, "productexit_loop_errors_total"+label) < 1 ||
			metricValue(t, "productexit_loop_runs_total"+label) < 1 {
			if time.Now().After(deadline) {
				t.Errorf("%s: errors = %v, runs = %v", name,
					metricValue(t, "productexit_loop_errors_total"+label), metricValue(t, "productexit_loop_runs_total"+label))
				break
			}
			time.Sleep(every)
		}
		if got := metricValue(t, "productexit_loop_last_success_timestamp_seconds"+label); got != 0 {
			t.Errorf("%s: last success = %v with the database down", name, got)
		}
		if got := metricValue(t, "productexit_loop_last_run_timestamp_seconds"+label); got <= 0 {
			t.Errorf("%s: last run = %v", name, got)
		}
	}
	if metricValue(t, "productexit_escrow_sync_failures_total") < 1 {
		t.Error("escrow sync failures were not counted")
	}
}
