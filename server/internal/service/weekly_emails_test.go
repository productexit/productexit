package service

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/mailer/mailertest"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

func TestWeeklyScheduleDue(t *testing.T) {
	denver, err := time.LoadLocation("America/Denver")
	if err != nil {
		t.Fatal(err)
	}
	nine := time.Date(2027, 1, 6, 9, 0, 0, 0, time.UTC) // a Wednesday
	w := weeklySchedule{Enabled: true, Weekday: time.Wednesday, Hour: 9}
	off, late, early := w, w, w
	off.Enabled = false
	late.ChangedAt, early.ChangedAt = nine.Add(time.Hour), nine.Add(-time.Hour)
	for name, c := range map[string]struct {
		w    weeklySchedule
		now  time.Time
		want bool
	}{
		"on time":                       {w, nine, true},
		"later that day":                {w, nine.Add(5 * time.Hour), true},
		"too early":                     {w, nine.Add(-time.Minute), false},
		"another day":                   {w, nine.AddDate(0, 0, 1), false},
		"off":                           {off, nine, false},
		"changed after the hour passed": {late, nine.Add(2 * time.Hour), false},
		"changed late, a week on":       {late, nine.AddDate(0, 0, 7), true},
		"changed before the hour":       {early, nine, true},
		"local time zone, too early":    {w, nine.In(denver), false},
		"local time zone":               {w, nine.Add(7 * time.Hour).In(denver), true},
	} {
		if got := c.w.due(c.now); got != c.want {
			t.Errorf("%s: due = %v", name, got)
		}
	}
}

func weeklyFixture(t *testing.T) (*WeeklyEmailService, *mailertest.Server, uuid.UUID) {
	t.Helper()
	news, smtp := newsletterFixture(t)
	pool, log := news.pool, slog.New(slog.DiscardHandler)
	admin := newUser(t, pool, "Admin")
	cleanupUsers(t, pool, admin)
	t.Cleanup(func() { exec(t, pool, `DELETE FROM scheduled_emails WHERE created_by = $1`, admin) })
	notes := NewNotificationService(pool, log, news.mailer, "https://productexit.test", "secret")
	return NewWeeklyEmailService(pool, log, news, NewAnalyticsService(pool, log, "secret", "https://productexit.test"), notes), smtp, admin
}

// keepSchedules puts the weekly times back after the test.
func keepSchedules(t *testing.T, s *WeeklyEmailService) {
	t.Helper()
	for _, kind := range []string{emailtpl.WeeklyDigest, emailtpl.ListingWeeklyReport} {
		w, err := loadWeeklySchedule(context.Background(), s.pool, kind)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = repos.SetSetting(context.Background(), s.pool, kind+"_schedule", w) })
	}
}

func TestWeeklyEmailScheduleAndCancel(t *testing.T) {
	s, _, admin := weeklyFixture(t)
	keepSchedules(t, s)
	ctx := context.Background()
	day := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 40)
	other := int(day.AddDate(0, 0, 3).Weekday())

	for _, bad := range [][2]int{{7, 9}, {-1, 9}, {1, 24}, {1, -1}} {
		if _, err := s.SetSchedule(ctx, admin, emailtpl.WeeklyDigest, true, bad[0], bad[1]); err == nil {
			t.Errorf("day %d hour %d was accepted", bad[0], bad[1])
		}
	}
	if _, err := s.SetSchedule(ctx, admin, "outbid", true, 1, 9); err == nil {
		t.Error("another template was accepted")
	}
	got, err := s.SetSchedule(ctx, admin, emailtpl.WeeklyDigest, true, other, 14)
	if err != nil || len(got.Emails) != 2 || got.Emails[0].Weekday != other || got.Emails[0].Hour != 14 {
		t.Fatalf("schedule = %+v %v", got, err)
	}

	for name, at := range map[string]time.Time{
		"past": time.Now().Add(-time.Hour), "too far": time.Now().AddDate(0, 0, 91), "none": {},
		"the weekly day": day.AddDate(0, 0, 3).Add(time.Hour),
	} {
		if _, err := s.Schedule(ctx, admin, emailtpl.WeeklyDigest, at); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	first, err := s.Schedule(ctx, admin, emailtpl.WeeklyDigest, day.Add(8*time.Hour))
	if err != nil || first.Status != "scheduled" {
		t.Fatalf("queue: %+v %v", first, err)
	}
	if _, err := s.Schedule(ctx, admin, emailtpl.WeeklyDigest, day.Add(20*time.Hour)); err == nil {
		t.Error("two on one day were accepted")
	}
	if err := s.Cancel(ctx, admin, first.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Cancel(ctx, admin, first.ID); err == nil {
		t.Error("cancelled twice")
	}
	if _, err := s.Schedule(ctx, admin, emailtpl.WeeklyDigest, day.Add(20*time.Hour)); err != nil {
		t.Errorf("the day is free again: %v", err)
	}
	if e := sendByID(t, s, first.ID); e.Status != "cancelled" {
		t.Errorf("a cancelled send = %+v", e)
	}
}

func sendByID(t *testing.T, s *WeeklyEmailService, id uuid.UUID) models.ScheduledEmail {
	t.Helper()
	all, err := repos.ScheduledEmails(context.Background(), s.pool, 1000)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range all {
		if e.ID == id {
			return e
		}
	}
	t.Fatalf("send %s is gone", id)
	return models.ScheduledEmail{}
}

// Both kinds go out once their time comes, once only, and a late one doesn't.
// It runs in a transaction that is rolled back, so nobody else's row is left.
func TestWeeklyEmailSendsWhenDue(t *testing.T) {
	s, _, admin := weeklyFixture(t)
	pool, ctx := s.pool, context.Background()
	seller, quiet, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Quiet"), buyerWithProfile(t, pool, "Reader")
	cleanupUsers(t, pool, seller, quiet, buyer)
	exec(t, pool, `UPDATE users SET notify_reports = false WHERE id = $1`, quiet)
	listing := publishedListing(t, pool, seller, "published")
	publishedListing(t, pool, quiet, "published")
	at := time.Date(2191, 3, 3, 10, 0, 0, 0, time.UTC)
	exec(t, pool, `UPDATE listings SET published_at = $2, public_at = $2 WHERE id = $1`, listing, at.Add(-24*time.Hour))

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	send := func(kind string, sendAt, now time.Time) (uuid.UUID, models.ScheduledEmail) {
		t.Helper()
		e, err := repos.InsertScheduledEmail(ctx, tx, admin, kind, sendAt)
		if err != nil {
			t.Fatal(err)
		}
		if failed, err := s.sendOne(ctx, tx, e.ID, now); failed != nil || err != nil {
			t.Fatal(failed, err)
		}
		if failed, err := s.sendOne(ctx, tx, e.ID, now); failed != nil || err != nil {
			t.Fatal("a second round:", failed, err)
		}
		all, err := repos.ScheduledEmails(ctx, tx, 1000)
		if err != nil {
			t.Fatal(err)
		}
		for _, got := range all {
			if got.ID == e.ID {
				return e.ID, got
			}
		}
		t.Fatal("the send is gone")
		return e.ID, e
	}
	pending := func(user uuid.UUID, key string) (n int) {
		t.Helper()
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM email_outbox WHERE user_id = $1 AND template_key = $2 AND status = 'pending'`, user, key).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	if _, e := send(emailtpl.ListingWeeklyReport, at, at); e.Status != "sent" || e.Recipients < 1 || e.Note != "" {
		t.Fatalf("report = %+v", e)
	}
	if pending(seller, emailtpl.ListingWeeklyReport) != 1 || pending(quiet, emailtpl.ListingWeeklyReport) != 0 {
		t.Error("only the seller who wants reports gets one")
	}
	if _, e := send(emailtpl.WeeklyDigest, at, at); e.Status != "sent" || e.Recipients < 1 || e.Note != "" {
		t.Fatalf("digest = %+v", e)
	}
	if pending(buyer, emailtpl.WeeklyDigest) != 1 {
		t.Error("the reader gets the digest")
	}
	if _, e := send(emailtpl.WeeklyDigest, at.Add(time.Hour), at.Add(time.Hour)); e.Recipients != 0 || !strings.Contains(e.Note, "already") {
		t.Errorf("a second digest that day = %+v", e)
	}
	if _, e := send(emailtpl.WeeklyDigest, at.AddDate(0, 0, 60), at.AddDate(0, 0, 60)); e.Recipients != 0 || !strings.Contains(e.Note, "no new listings") {
		t.Errorf("an empty digest = %+v", e)
	}
	if _, e := send(emailtpl.ListingWeeklyReport, at.AddDate(0, 0, 7), at.AddDate(0, 0, 9)); e.Status != "missed" || e.Recipients != 0 {
		t.Errorf("two days late = %+v", e)
	}
}

func TestSendScheduledLeavesLaterOnes(t *testing.T) {
	s, _, admin := weeklyFixture(t)
	ctx := context.Background()
	var id uuid.UUID
	if err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		e, err := repos.InsertScheduledEmail(ctx, tx, admin, emailtpl.WeeklyDigest, time.Now().AddDate(0, 0, 50))
		id = e.ID
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SendScheduled(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	if e := sendByID(t, s, id); e.Status != "scheduled" {
		t.Fatalf("not due yet: %+v", e)
	}
	// Long overdue: found by the scheduler, and dropped instead of sent late.
	if err := s.SendScheduled(ctx, time.Now().AddDate(0, 0, 55)); err != nil {
		t.Fatal(err)
	}
	if e := sendByID(t, s, id); e.Status != "missed" {
		t.Fatalf("overdue: %+v", e)
	}
}

func TestWeeklyEmailTestGoesToTheAdmin(t *testing.T) {
	s, smtp, admin := weeklyFixture(t)
	ctx := context.Background()
	listing := publishedListing(t, s.pool, admin, "published")
	exec(t, s.pool, `UPDATE products SET name = 'Weeklytestproduct' WHERE id = (SELECT product_id FROM listings WHERE id = $1)`, listing)
	for i, kind := range []string{emailtpl.ListingWeeklyReport, emailtpl.WeeklyDigest} {
		got, err := s.SendTest(ctx, admin, kind)
		if err != nil {
			t.Fatal(err)
		}
		msgs := smtp.Messages()
		if len(msgs) != i+1 || !strings.Contains(msgs[i], "[Test]") || !strings.Contains(msgs[i], got.SentTo) || !strings.Contains(msgs[i], "List-Unsubscribe") {
			t.Fatalf("%s: %d messages, %+v", kind, len(msgs), got)
		}
		if kind == emailtpl.ListingWeeklyReport && (got.Sample || !strings.Contains(msgs[i], "Weeklytestproduct")) {
			t.Errorf("the admin's own listing is used: %+v", got)
		}
	}
	if rows := outboxRows(t, s.pool, admin, emailtpl.ListingWeeklyReport); len(rows) != 0 {
		t.Errorf("a test leaves nothing in the outbox: %+v", rows)
	}
	if _, err := s.SendTest(ctx, admin, "outbid"); err == nil {
		t.Error("another template was accepted")
	}
}
