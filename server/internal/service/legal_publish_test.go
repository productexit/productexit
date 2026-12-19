package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// These tests rehearse publishing the counsel versions (launch item L-9, see
// docs/runbooks/legal-publish.md): the notice window, who is emailed, what
// happens at the moment a version comes into force, and the pre-launch path
// that publishes without re-acceptance.

// stashLegalDraft moves the kind's unpublished draft (the counsel drafts the
// migrations leave) out of the way, because there is one draft per kind and
// saving a new one would overwrite it. It is put back after the test. Call it
// before dropLegalVersions, so the versions the test published are removed
// first and the draft's version number is free again.
func stashLegalDraft(t *testing.T, pool *pgxpool.Pool, kind string) {
	t.Helper()
	ctx := context.Background()
	var (
		id          uuid.UUID
		version     int
		body        string
		effectiveAt time.Time
		reaccept    bool
		createdBy   *uuid.UUID
		createdAt   time.Time
	)
	err := pool.QueryRow(ctx, `SELECT id, version, body_markdown, effective_at, requires_reacceptance, created_by, created_at
		FROM legal_documents WHERE kind = $1 AND published_at IS NULL`, kind).
		Scan(&id, &version, &body, &effectiveAt, &reaccept, &createdBy, &createdAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return
		}
		t.Fatal(err)
	}
	exec(t, pool, `DELETE FROM legal_documents WHERE id = $1`, id)
	t.Cleanup(func() {
		ctx := context.Background()
		if _, err := pool.Exec(ctx, `DELETE FROM legal_documents WHERE kind = $1 AND published_at IS NULL`, kind); err != nil {
			t.Errorf("restore draft: %v", err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO legal_documents (id, kind, version, body_markdown, effective_at, requires_reacceptance, created_by, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, id, kind, version, body, effectiveAt, reaccept, createdBy, createdAt); err != nil {
			t.Errorf("restore draft: %v", err)
		}
	})
}

// lastPublished is the highest published version of a kind (in force or not).
func lastPublished(t *testing.T, pool *pgxpool.Pool, kind string) int {
	t.Helper()
	var v int
	if err := pool.QueryRow(context.Background(),
		`SELECT COALESCE(max(version), 0) FROM legal_documents WHERE kind = $1 AND published_at IS NOT NULL`, kind).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// lastVersion is the highest version of a kind, drafts included.
func lastVersion(t *testing.T, pool *pgxpool.Pool, kind string) int {
	t.Helper()
	var v int
	if err := pool.QueryRow(context.Background(),
		`SELECT COALESCE(max(version), 0) FROM legal_documents WHERE kind = $1`, kind).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// clearTermsNotices removes the terms_updated rows a publish queued for every
// user since the test started (publishing notifies everyone in the database).
func clearTermsNotices(t *testing.T, pool *pgxpool.Pool) {
	started := time.Now().Add(-time.Minute)
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `DELETE FROM email_outbox WHERE template_key = 'terms_updated' AND created_at >= $1`, started)
		_, _ = pool.Exec(ctx, `DELETE FROM notifications WHERE kind = 'terms_updated' AND created_at >= $1`, started)
	})
}

func signupWith(t *testing.T, svc *AuthService, terms, privacy int) (uuid.UUID, error) {
	t.Helper()
	email := "l9-" + uuid.NewString() + "@example.com"
	t.Cleanup(func() { _, _ = svc.pool.Exec(context.Background(), `DELETE FROM users WHERE email = $1`, email) })
	sess, err := svc.SignupWith(context.Background(), SignupInput{Email: email, Password: "a-long-password", DisplayName: "L9",
		AcceptedTerms: terms, AcceptedPrivacy: privacy, Country: "US", EligibilityAttested: true})
	return sess.User.ID, err
}

// The switchover: before the effective date signup accepts the old version and
// nobody is gated; after it, signup needs the new version, people who signed
// up in the notice window are asked to accept, and later signups are not.
func TestLegalSwitchoverAtEffectiveDate(t *testing.T) {
	authSvc := newTestAuthService(t)
	pool := authSvc.pool
	ctx := context.Background()
	svc := NewLegalService(pool)

	oldTerms := currentVersion(t, authSvc, models.LegalTerms)
	privacy := currentVersion(t, authSvc, models.LegalPrivacy)
	last := lastVersion(t, pool, models.LegalTerms)
	next := last + 1
	dropLegalVersions(t, pool, models.LegalTerms, last)

	// Published with notice, taking effect a few seconds from now (the database
	// clock decides, as it does for CurrentLegal).
	var newID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO legal_documents (kind, version, body_markdown, effective_at, published_at, requires_reacceptance)
		VALUES ('terms', $1, 'Counsel terms', now() + interval '3 seconds', now(), true) RETURNING id`, next).Scan(&newID); err != nil {
		t.Fatal(err)
	}

	// Notice window: the old version is in force and the new one is upcoming.
	doc, err := svc.Get(ctx, "terms", 0)
	if err != nil || doc.Version != oldTerms || doc.Upcoming == nil || doc.Upcoming.Version != next {
		t.Fatalf("notice window: %v %+v", err, doc.LegalVersionRef)
	}
	if _, err := svc.Get(ctx, "terms", next); err != nil {
		t.Fatalf("the upcoming version must be readable by number: %v", err)
	}
	_, err = signupWith(t, authSvc, next, privacy)
	wantCode(t, err, CodeTermsNotAccepted) // not in force yet
	early, err := signupWith(t, authSvc, oldTerms, privacy)
	if err != nil {
		t.Fatalf("signup in the notice window accepts the version in force: %v", err)
	}
	if pending, _ := svc.Pending(ctx, early); len(pending) != 0 {
		t.Fatalf("nothing is pending before the effective date: %+v", pending)
	}
	if err := requireCurrentTerms(ctx, pool, early); err != nil {
		t.Fatalf("no gate before the effective date: %v", err)
	}

	waitUntilInForce(t, pool, newID)

	// In force: a signup form loaded before the switch is refused, not recorded
	// against the old version.
	_, err = signupWith(t, authSvc, oldTerms, privacy)
	wantCode(t, err, CodeTermsNotAccepted)
	late, err := signupWith(t, authSvc, next, privacy)
	if err != nil {
		t.Fatal(err)
	}
	if pending, _ := svc.Pending(ctx, late); len(pending) != 0 {
		t.Fatalf("a signup after the effective date has nothing to re-accept: %+v", pending)
	}
	// Someone who signed up during the notice window accepted the old version,
	// so they are asked again (they got no notice email: it went out at publish).
	pending, err := svc.Pending(ctx, early)
	if err != nil || len(pending) != 1 || pending[0].ID != newID {
		t.Fatalf("pending for a notice-window signup: %v %+v", err, pending)
	}
	wantCode(t, requireCurrentTerms(ctx, pool, early), CodeTermsReacceptanceRequired)
	if err := svc.Accept(ctx, early, []uuid.UUID{newID}, "203.0.113.1", "test"); err != nil {
		t.Fatal(err)
	}
	if err := requireCurrentTerms(ctx, pool, early); err != nil {
		t.Fatalf("after accepting: %v", err)
	}
}

func waitUntilInForce(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		var in bool
		if err := pool.QueryRow(context.Background(), `SELECT effective_at <= now() FROM legal_documents WHERE id = $1`, id).Scan(&in); err != nil {
			t.Fatal(err)
		}
		if in {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("version never came into force")
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// Publishing Terms with re-acceptance: the 14-day rule, the notice email and
// bell entry for every active user (not suspended ones), queued once.
func TestPublishTermsWithReacceptance(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	svc := NewLegalService(pool)
	adminID := newStaff(t, pool, models.RoleAdmin)
	active, suspended := newUser(t, pool, "Active"), newUser(t, pool, "Suspended")
	cleanupUsers(t, pool, active, suspended)
	exec(t, pool, `UPDATE users SET suspended_at = now(), suspension_reason = 'test' WHERE id = $1`, suspended)
	stashLegalDraft(t, pool, models.LegalTerms)
	dropLegalVersions(t, pool, models.LegalTerms, lastPublished(t, pool, models.LegalTerms))
	clearTermsNotices(t, pool)
	before, err := svc.Get(ctx, "terms", 0)
	if err != nil {
		t.Fatal(err)
	}

	// 13 days of notice is refused, and nothing is queued.
	draft, err := svc.SaveDraft(ctx, adminID, SaveDraftInput{Kind: models.LegalTerms, Body: "# Terms\n\nCounsel text.",
		EffectiveAt: time.Now().Add(13 * 24 * time.Hour), RequiresReacceptance: true})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Publish(ctx, adminID, draft.ID)
	wantCode(t, err, "VALIDATION_FAILED")
	if rows := outboxRows(t, pool, active, "terms_updated"); len(rows) != 0 {
		t.Fatalf("a refused publish must not email: %+v", rows)
	}

	// 14 days (plus the few minutes it takes to click publish) is accepted.
	effective := time.Now().Add(14*24*time.Hour + 5*time.Minute)
	if _, err := svc.SaveDraft(ctx, adminID, SaveDraftInput{Kind: models.LegalTerms, Body: "# Terms\n\nCounsel text.",
		EffectiveAt: effective, RequiresReacceptance: true}); err != nil {
		t.Fatal(err)
	}
	pub, err := svc.Publish(ctx, adminID, draft.ID)
	if err != nil || pub.Draft || !pub.RequiresReacceptance {
		t.Fatalf("publish: %v %+v", err, pub.LegalVersionRef)
	}
	if rows := outboxRows(t, pool, active, "terms_updated"); len(rows) != 1 || rows[0].Status != "pending" {
		t.Fatalf("active user notice = %+v", rows)
	}
	if rows := outboxRows(t, pool, suspended, "terms_updated"); len(rows) != 0 {
		t.Fatalf("a suspended user is not emailed: %+v", rows)
	}
	var data struct{ Document, Effective, Path string }
	if err := pool.QueryRow(ctx, `SELECT data->>'Document', data->>'Effective', data->>'Path' FROM email_outbox
		WHERE user_id = $1 AND template_key = 'terms_updated'`, active).Scan(&data.Document, &data.Effective, &data.Path); err != nil {
		t.Fatal(err)
	}
	if data.Document != "Terms of Service" || data.Path != "/legal/terms" || data.Effective != effective.UTC().Format("January 2, 2006") {
		t.Fatalf("notice data = %+v", data)
	}
	var bell int
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM notifications WHERE user_id = $1 AND kind = 'terms_updated'`, active).Scan(&bell)
	if bell != 1 {
		t.Fatalf("bell notifications = %d", bell)
	}
	var audits int
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM audit_log WHERE actor_id = $1 AND entity_id = $2::text
		AND action IN ('legal.published', 'legal.notice_queued')`, adminID, pub.ID.String()).Scan(&audits)
	if audits != 2 {
		t.Fatalf("audit rows = %d", audits)
	}

	// Queuing again (a retry) adds nobody.
	r, err := repos.LegalByID(ctx, pool, pub.ID)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := repos.QueueTermsUpdated(ctx, pool, r, "Terms of Service", "x"); err != nil || n != 0 {
		t.Fatalf("requeue: %v %d", err, n)
	}

	// Until the effective date the old version stays in force and nobody is gated.
	cur, err := svc.Get(ctx, "terms", 0)
	if err != nil || cur.Version != before.Version || cur.Upcoming == nil || cur.Upcoming.ID != pub.ID {
		t.Fatalf("current vs upcoming: %v %+v", err, cur.LegalVersionRef)
	}
	if pending, _ := svc.Pending(ctx, active); len(pending) != 0 {
		t.Fatalf("not in force yet: %+v", pending)
	}
}

// The pre-launch path: a version without re-acceptance can take effect at
// once, emails nobody and gates nobody, but new signups must accept it.
func TestPublishTermsWithoutReacceptance(t *testing.T) {
	authSvc := newTestAuthService(t)
	pool := authSvc.pool
	ctx := context.Background()
	svc := NewLegalService(pool)
	adminID := newStaff(t, pool, models.RoleAdmin)
	existing := newUser(t, pool, "Existing")
	cleanupUsers(t, pool, existing)
	stashLegalDraft(t, pool, models.LegalTerms)
	dropLegalVersions(t, pool, models.LegalTerms, lastPublished(t, pool, models.LegalTerms))
	clearTermsNotices(t, pool)
	oldTerms := currentVersion(t, authSvc, models.LegalTerms)
	privacy := currentVersion(t, authSvc, models.LegalPrivacy)

	draft, err := svc.SaveDraft(ctx, adminID, SaveDraftInput{Kind: models.LegalTerms, Body: "# Terms\n\nCounsel text.",
		EffectiveAt: time.Now().Add(-time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	pub, err := svc.Publish(ctx, adminID, draft.ID)
	if err != nil {
		t.Fatalf("no notice period without re-acceptance: %v", err)
	}
	if rows := outboxRows(t, pool, existing, "terms_updated"); len(rows) != 0 {
		t.Fatalf("no notice email without re-acceptance: %+v", rows)
	}
	if cur := currentVersion(t, authSvc, models.LegalTerms); cur != pub.Version {
		t.Fatalf("in force = %d, want %d", cur, pub.Version)
	}
	if pending, _ := svc.Pending(ctx, existing); len(pending) != 0 {
		t.Fatalf("existing accounts are not gated: %+v", pending)
	}
	if err := requireCurrentTerms(ctx, pool, existing); err != nil {
		t.Fatal(err)
	}
	_, err = signupWith(t, authSvc, oldTerms, privacy)
	wantCode(t, err, CodeTermsNotAccepted)
	if _, err := signupWith(t, authSvc, pub.Version, privacy); err != nil {
		t.Fatal(err)
	}
}

// Re-acceptance is a Terms and Privacy mechanism only. The flag on another kind
// still sends notice (and needs 14 days) but never gates anyone, so the
// runbook publishes the Acceptable Use, Cookie and Fees pages without it.
func TestReacceptanceOnlyGatesTermsAndPrivacy(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	svc := NewLegalService(pool)
	user := newUser(t, pool, "Reader")
	cleanupUsers(t, pool, user)
	for _, kind := range []string{models.LegalAcceptableUse, models.LegalCookies, models.LegalFees} {
		last := lastVersion(t, pool, kind)
		dropLegalVersions(t, pool, kind, last)
		exec(t, pool, `INSERT INTO legal_documents (kind, version, body_markdown, effective_at, published_at, requires_reacceptance)
			VALUES ($1, $2, 'Changed', now() - interval '1 hour', now() - interval '15 days', true)`, kind, last+1)
	}
	pending, err := svc.Pending(ctx, user)
	if err != nil || len(pending) != 0 {
		t.Fatalf("only terms and privacy are re-accepted: %v %+v", err, pending)
	}
	if err := requireCurrentTerms(ctx, pool, user); err != nil {
		t.Fatal(err)
	}
}

// A scheduled version that a higher one already in force has overtaken never
// takes effect, so the page must not announce it.
func TestSupersededLegalVersionIsNotUpcoming(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	svc := NewLegalService(pool)
	last := lastVersion(t, pool, models.LegalAcceptableUse)
	dropLegalVersions(t, pool, models.LegalAcceptableUse, last)

	publish := func(version int, offset string) {
		t.Helper()
		exec(t, pool, `INSERT INTO legal_documents (kind, version, body_markdown, effective_at, published_at)
			VALUES ('acceptable_use', $1, 'Text', now() + $2::interval, now())`, version, offset)
	}
	get := func() models.LegalDocument {
		t.Helper()
		doc, err := svc.Get(ctx, models.LegalSlug(models.LegalAcceptableUse), 0)
		if err != nil {
			t.Fatal(err)
		}
		return doc
	}

	publish(last+1, "30 days")
	if doc := get(); doc.Upcoming == nil || doc.Upcoming.Version != last+1 {
		t.Fatalf("the scheduled version should be upcoming: %+v", doc.Upcoming)
	}
	publish(last+2, "-1 minute")
	if doc := get(); doc.Version != last+2 || doc.Upcoming != nil {
		t.Fatalf("version %d, upcoming %+v; want %d and nothing upcoming", doc.Version, doc.Upcoming, last+2)
	}
	publish(last+3, "40 days")
	if doc := get(); doc.Upcoming == nil || doc.Upcoming.Version != last+3 {
		t.Fatalf("a later version is still upcoming: %+v", doc.Upcoming)
	}
}
