package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/models"
)

// forgottenDraft is a draft started and last edited the given days ago.
func forgottenDraft(t *testing.T, s *AnalyticsService, seller uuid.UUID, name string, startedDays, editedDays int) uuid.UUID {
	t.Helper()
	l := publishedListing(t, s.pool, seller, "draft")
	exec(t, s.pool, `UPDATE listings SET published_at = NULL, created_at = now() - make_interval(days => $2),
		updated_at = now() - make_interval(days => $3) WHERE id = $1`, l, startedDays, editedDays)
	exec(t, s.pool, `UPDATE products SET name = $2, updated_at = now() - make_interval(days => $3)
		WHERE id = (SELECT product_id FROM listings WHERE id = $1)`, l, name, editedDays)
	return l
}

// daytimeZone makes it the middle of the day for a user, whenever the test runs.
func daytimeZone(t *testing.T, s *AnalyticsService, now time.Time, users ...uuid.UUID) {
	t.Helper()
	for _, zone := range []string{"UTC", "Asia/Tokyo", "America/Los_Angeles"} {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		if h := now.In(loc).Hour(); h >= draftReminderFromHour && h < draftReminderToHour {
			exec(t, s.pool, `UPDATE users SET timezone = $2 WHERE id = ANY($1)`, users, zone)
			return
		}
	}
	t.Fatal("no zone is in daytime")
}

func TestDraftReminderIsSentOncePerDraft(t *testing.T) {
	s := newAnalytics(t)
	ctx, now := context.Background(), time.Now()
	one, several, quiet := newUser(t, s.pool, "One"), newUser(t, s.pool, "Several"), newUser(t, s.pool, "Quiet")
	cleanupUsers(t, s.pool, one, several, quiet)
	daytimeZone(t, s, now, one, several, quiet)
	exec(t, s.pool, `UPDATE users SET notify_reports = false WHERE id = $1`, quiet)
	single := forgottenDraft(t, s, one, "Acme", 6, 6)
	forgottenDraft(t, s, quiet, "Hush", 6, 6)
	forgottenDraft(t, s, several, "First", 9, 9)
	forgottenDraft(t, s, several, "Second", 3, 3) // joins the first one's email
	forgottenDraft(t, s, several, "Fresh", 1, 1)  // still being worked on

	for range 2 {
		if err := s.queueDraftReminders(ctx, now); err != nil {
			t.Fatal(err)
		}
	}
	data := func(user uuid.UUID) (listing, drafts, path string) {
		t.Helper()
		if err := s.pool.QueryRow(ctx, `SELECT data->>'Listing', data->>'Drafts', data->>'Path' FROM email_outbox
			WHERE user_id = $1 AND template_key = $2`, user, emailtpl.DraftReminder).Scan(&listing, &drafts, &path); err != nil {
			t.Fatal(err)
		}
		return
	}
	if rows := outboxRows(t, s.pool, one, emailtpl.DraftReminder); len(rows) != 1 || rows[0].Status != "pending" {
		t.Fatalf("one draft: %+v", rows)
	}
	listing, drafts, path := data(one)
	if listing != "Acme" || !strings.Contains(drafts, "- Confirm price and format") || strings.Contains(drafts, "optional") ||
		path != studioListingPath(productOf(t, s, single)) {
		t.Fatalf("one draft: %q %q %q", listing, drafts, path)
	}
	if rows := outboxRows(t, s.pool, several, emailtpl.DraftReminder); len(rows) != 1 {
		t.Fatalf("several drafts share one email: %+v", rows)
	}
	listing, drafts, path = data(several)
	if listing != "your 2 drafts" || path != "/studio" || !strings.Contains(drafts, "First\n") ||
		!strings.Contains(drafts, "Second\n") || strings.Contains(drafts, "Fresh") {
		t.Fatalf("several drafts: %q %q %q", listing, drafts, path)
	}
	if rows := outboxRows(t, s.pool, quiet, emailtpl.DraftReminder); len(rows) != 1 || rows[0].Status != "skipped" {
		t.Fatalf("opted out: %+v", rows)
	}
}

func TestDraftReminderLeavesOthersAlone(t *testing.T) {
	s := newAnalytics(t)
	ctx, now := context.Background(), time.Now()
	draft := func(l uuid.UUID, set string) { exec(t, s.pool, `UPDATE listings SET `+set+` WHERE id = $1`, l) }
	cases := map[string]func(seller uuid.UUID){
		"too new":       func(u uuid.UUID) { forgottenDraft(t, s, u, "A", 4, 4) },
		"edited lately": func(u uuid.UUID) { forgottenDraft(t, s, u, "A", 20, 1) },
		"in review":     func(u uuid.UUID) { draft(forgottenDraft(t, s, u, "A", 9, 9), "status = 'pending_review'") },
		"was submitted": func(u uuid.UUID) { draft(forgottenDraft(t, s, u, "A", 9, 9), "submitted_at = now()") },
		"was published": func(u uuid.UUID) { draft(forgottenDraft(t, s, u, "A", 9, 9), "published_at = now()") },
		"was reminded":  func(u uuid.UUID) { draft(forgottenDraft(t, s, u, "A", 9, 9), "draft_reminded_at = now()") },
		"suspended": func(u uuid.UUID) {
			forgottenDraft(t, s, u, "A", 9, 9)
			exec(t, s.pool, `UPDATE users SET suspended_at = now() WHERE id = $1`, u)
		},
		"being deleted": func(u uuid.UUID) {
			forgottenDraft(t, s, u, "A", 9, 9)
			exec(t, s.pool, `UPDATE users SET deletion_scheduled_for = now() + interval '9 days' WHERE id = $1`, u)
		},
		"unconfirmed": func(u uuid.UUID) {
			forgottenDraft(t, s, u, "A", 9, 9)
			exec(t, s.pool, `UPDATE users SET email_verified_at = NULL WHERE id = $1`, u)
		},
		"restored": func(u uuid.UUID) {
			exec(t, s.pool, `INSERT INTO audit_log (actor_id, action, entity, entity_id) VALUES ($1, 'listing.restored', 'listing', $2::uuid::text)`,
				u, forgottenDraft(t, s, u, "A", 9, 9))
		},
	}
	users := map[string]uuid.UUID{}
	for name, setUp := range cases {
		u := newUser(t, s.pool, "Seller")
		cleanupUsers(t, s.pool, u)
		daytimeZone(t, s, now, u)
		setUp(u)
		users[name] = u
	}
	night := newUser(t, s.pool, "Night")
	cleanupUsers(t, s.pool, night)
	forgottenDraft(t, s, night, "A", 9, 9)
	for _, zone := range []string{"UTC", "Asia/Tokyo", "America/Los_Angeles"} {
		loc, _ := time.LoadLocation(zone)
		if h := now.In(loc).Hour(); h < draftReminderFromHour || h >= draftReminderToHour {
			exec(t, s.pool, `UPDATE users SET timezone = $2 WHERE id = $1`, night, zone)
			break
		}
	}
	users["at night"] = night
	if err := s.queueDraftReminders(ctx, now); err != nil {
		t.Fatal(err)
	}
	for name, u := range users {
		if rows := outboxRows(t, s.pool, u, emailtpl.DraftReminder); len(rows) != 0 {
			t.Errorf("%s: %+v", name, rows)
		}
	}
}

func TestDraftStepsLeft(t *testing.T) {
	done := []models.ReadinessItem{{Key: models.ReadyPrice, Done: true}, {Key: models.ReadyRevenue, Optional: true}}
	if got := draftStepsLeft(done); !strings.Contains(got, "publish") {
		t.Errorf("finished draft: %q", got)
	}
	left := append(done, models.ReadinessItem{Key: models.ReadyHandoverTerms})
	if got := draftStepsLeft(left); got != "Still to do:\n- Sign handover terms" {
		t.Errorf("unfinished draft: %q", got)
	}
}
