package service

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/models"
)

// dropLegalVersions removes versions a test published. They are immutable, so
// the trigger is switched off for the cleanup only.
func dropLegalVersions(t *testing.T, pool *pgxpool.Pool, kind string, above int) {
	t.Helper()
	t.Cleanup(func() {
		ctx := context.Background()
		for _, q := range []string{
			`ALTER TABLE legal_documents DISABLE TRIGGER legal_documents_immutable`,
			`DELETE FROM legal_acceptances WHERE document_id IN (SELECT id FROM legal_documents WHERE kind = '` + kind + `' AND version > ` + strconv.Itoa(above) + `)`,
			`DELETE FROM legal_documents WHERE kind = '` + kind + `' AND version > ` + strconv.Itoa(above),
			`ALTER TABLE legal_documents ENABLE TRIGGER legal_documents_immutable`,
		} {
			if _, err := pool.Exec(ctx, q); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	})
}

func TestLegalDocumentsAndFees(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	svc := NewLegalService(pool)

	current, err := svc.Current(ctx)
	if err != nil || len(current) != 5 {
		t.Fatalf("current: %v %+v", err, current)
	}
	doc, err := svc.Get(ctx, "acceptable-use", 0)
	if err != nil || doc.Kind != models.LegalAcceptableUse || doc.Version != 2 || !doc.Current || len(doc.Versions) != 2 {
		t.Fatalf("acceptable use: %v %+v", err, doc.LegalVersionRef)
	}
	if _, err := svc.Get(ctx, "nonsense", 0); err == nil {
		t.Fatal("unknown kind")
	}
	if _, err := svc.Get(ctx, "terms", 99); err == nil {
		t.Fatal("unknown version")
	}

	// The fee page is generated from platform_settings, so it can't drift.
	setSetting(t, pool, "success_fee_bps", "750")
	setSetting(t, pool, "escrow_fee_payer", `"split"`)
	fees, err := svc.Get(ctx, "fees", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fees.Body, "7.5% of the sale price") || !strings.Contains(fees.Body, "split equally") || strings.Contains(fees.Body, "{{") {
		t.Fatalf("fees page:\n%s", fees.Body)
	}
}

func TestSignupNeedsCurrentTerms(t *testing.T) {
	authSvc := newTestAuthService(t)
	ctx := context.Background()
	terms := currentVersion(t, authSvc, models.LegalTerms)
	privacy := currentVersion(t, authSvc, models.LegalPrivacy)
	email := "legal-" + uuid.NewString() + "@example.com"
	t.Cleanup(func() { _, _ = authSvc.pool.Exec(ctx, `DELETE FROM users WHERE email = $1`, email) })

	for name, in := range map[string]SignupInput{
		"none":           {},
		"old terms":      {AcceptedTerms: terms - 1, AcceptedPrivacy: privacy},
		"only terms":     {AcceptedTerms: terms},
		"future privacy": {AcceptedTerms: terms, AcceptedPrivacy: privacy + 1},
	} {
		in.Email, in.Password, in.DisplayName = email, "a-long-password", "Legal"
		in.Country, in.EligibilityAttested = "US", true
		_, err := authSvc.SignupWith(ctx, in)
		if err == nil {
			t.Fatalf("%s: signup without current acceptance should fail", name)
		}
		wantCode(t, err, "TERMS_NOT_ACCEPTED")
	}
	var n int
	_ = authSvc.pool.QueryRow(ctx, `SELECT count(*)::int FROM users WHERE email = $1`, email).Scan(&n)
	if n != 0 {
		t.Fatal("a refused signup must not create the account")
	}

	sess, err := authSvc.SignupWith(ctx, SignupInput{Email: email, Password: "a-long-password", DisplayName: "Legal",
		AcceptedTerms: terms, AcceptedPrivacy: privacy, Country: "US", EligibilityAttested: true,
		IP: "203.0.113.9", UserAgent: "test-agent"})
	if err != nil {
		t.Fatal(err)
	}
	var rows int
	_ = authSvc.pool.QueryRow(ctx, `SELECT count(*)::int FROM legal_acceptances WHERE user_id = $1 AND ip = '203.0.113.9' AND user_agent = 'test-agent'`, sess.User.ID).Scan(&rows)
	if rows != 2 {
		t.Fatalf("acceptances recorded = %d", rows)
	}
}

func currentVersion(t *testing.T, svc *AuthService, kind string) int {
	t.Helper()
	var v int
	if err := svc.pool.QueryRow(context.Background(), `SELECT version FROM legal_documents WHERE kind = $1 AND published_at IS NOT NULL AND effective_at <= now() ORDER BY version DESC LIMIT 1`, kind).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestPublishLegalNoticeAndImmutability(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	svc := NewLegalService(pool)
	adminID := newStaff(t, pool, models.RoleAdmin)
	user, gone := newUser(t, pool, "Notified"), newUser(t, pool, "Deleted")
	cleanupUsers(t, pool, user, gone)
	exec(t, pool, `UPDATE users SET deleted_at = now() WHERE id = $1`, gone)
	// Re-acceptance is only for Terms and Privacy, so this runs on Privacy. The
	// migration's draft is put back afterwards.
	kind := models.LegalPrivacy
	stashLegalDraft(t, pool, kind)
	base := lastPublished(t, pool, kind)
	dropLegalVersions(t, pool, kind, base)
	inForce, err := svc.Get(ctx, models.LegalSlug(kind), 0)
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now().Add(-time.Minute)
	t.Cleanup(func() {
		// Publishing notifies every active user, not just the test user, so
		// clear what this run queued for everyone in the shared dev database.
		_, _ = pool.Exec(ctx, `DELETE FROM email_outbox WHERE template_key = 'terms_updated' AND created_at >= $1`, started)
		_, _ = pool.Exec(ctx, `DELETE FROM notifications WHERE kind = 'terms_updated' AND created_at >= $1`, started)
	})

	wantCode2 := func(err error, code string) { t.Helper(); wantCode(t, err, code) }
	_, err = svc.SaveDraft(ctx, adminID, SaveDraftInput{Kind: "bogus", Body: "x", EffectiveAt: time.Now()})
	wantCode2(err, "VALIDATION_FAILED")
	_, err = svc.SaveDraft(ctx, adminID, SaveDraftInput{Kind: kind, Body: " ", EffectiveAt: time.Now()})
	wantCode2(err, "VALIDATION_FAILED")
	// Re-acceptance only gates Terms and Privacy, so other kinds can't ask for it
	// (it would email everyone and impose 14 days without gating anyone).
	for _, other := range []string{models.LegalCookies, models.LegalAcceptableUse, models.LegalFees} {
		_, err = svc.SaveDraft(ctx, adminID, SaveDraftInput{Kind: other, Body: "x", EffectiveAt: time.Now().Add(15 * 24 * time.Hour), RequiresReacceptance: true})
		wantCode2(err, "VALIDATION_FAILED")
	}

	// A second save replaces the draft instead of adding a version.
	d1, err := svc.SaveDraft(ctx, adminID, SaveDraftInput{Kind: kind, Body: "First draft", EffectiveAt: time.Now().Add(24 * time.Hour), RequiresReacceptance: true})
	if err != nil || !d1.Draft || d1.Version != base+1 {
		t.Fatalf("draft: %v %+v", err, d1)
	}
	d2, err := svc.SaveDraft(ctx, adminID, SaveDraftInput{Kind: kind, Body: "Second draft", EffectiveAt: time.Now().Add(24 * time.Hour), RequiresReacceptance: true})
	if err != nil || d2.ID != d1.ID || d2.Body != "Second draft" {
		t.Fatalf("draft replace: %v %+v", err, d2)
	}
	// A draft with a blank for counsel can't be published, and the error names it.
	_, err = svc.SaveDraft(ctx, adminID, SaveDraftInput{Kind: kind, Body: "Governed by [GOVERNING LAW].", EffectiveAt: time.Now().Add(15 * 24 * time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Publish(ctx, adminID, d2.ID)
	wantCode2(err, CodeLegalHasPlaceholders)
	if !strings.Contains(err.Error(), "[GOVERNING LAW]") {
		t.Fatalf("error should list the blank: %v", err)
	}
	if _, err = svc.SaveDraft(ctx, adminID, SaveDraftInput{Kind: kind, Body: "Second draft", EffectiveAt: time.Now().Add(24 * time.Hour), RequiresReacceptance: true}); err != nil {
		t.Fatal(err)
	}
	// Re-acceptance needs 14 days of notice.
	_, err = svc.Publish(ctx, adminID, d2.ID)
	wantCode2(err, "VALIDATION_FAILED")

	d3, err := svc.SaveDraft(ctx, adminID, SaveDraftInput{Kind: kind, Body: "Final text", EffectiveAt: time.Now().Add(15 * 24 * time.Hour), RequiresReacceptance: true})
	if err != nil {
		t.Fatal(err)
	}
	pub, err := svc.Publish(ctx, adminID, d3.ID)
	if err != nil || pub.Draft || pub.PublishedAt == nil {
		t.Fatalf("publish: %v %+v", err, pub)
	}
	// Notice: the outbox has a terms_updated email for the active user, once.
	if rows := outboxRows(t, pool, user, "terms_updated"); len(rows) != 1 || rows[0].Status != "pending" {
		t.Fatalf("notice emails = %+v", rows)
	}
	if rows := outboxRows(t, pool, gone, "terms_updated"); len(rows) != 0 {
		t.Fatalf("a deleted account is not emailed: %+v", rows)
	}
	// Not yet in force, so readers still see the old version and the new one is "upcoming".
	cur, err := svc.Get(ctx, models.LegalSlug(kind), 0)
	if err != nil || cur.Version != inForce.Version || cur.Upcoming == nil || cur.Upcoming.Version != base+1 {
		t.Fatalf("current vs upcoming: %v %+v", err, cur)
	}
	// Published versions never change, and can't be deleted.
	if _, err := pool.Exec(ctx, `UPDATE legal_documents SET body_markdown = 'tampered' WHERE id = $1`, pub.ID); err == nil {
		t.Fatal("a published version must be immutable")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM legal_documents WHERE id = $1`, pub.ID); err == nil {
		t.Fatal("a published version must not be deletable")
	}
	_, err = svc.Publish(ctx, adminID, pub.ID)
	wantCode2(err, "CONFLICT")
	wantCode2(svc.DeleteDraft(ctx, pub.ID), "NOT_FOUND")

	// A draft can be discarded.
	d4, _ := svc.SaveDraft(ctx, adminID, SaveDraftInput{Kind: kind, Body: "Scrap me", EffectiveAt: time.Now().Add(24 * time.Hour)})
	if err := svc.DeleteDraft(ctx, d4.ID); err != nil {
		t.Fatal(err)
	}
}

func TestReacceptanceBlocksMarketActions(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	svc := NewLegalService(pool)
	studio, offers := NewStudioService(pool), NewOfferService(pool)
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	exec(t, pool, `UPDATE users SET kyc_status = 'verified' WHERE id = $1`, buyer) // offers of $10,000+ need it
	cleanupUsers(t, pool, seller, buyer)
	// Migration 056 leaves an unpublished terms draft, so number past it.
	var last int
	if err := pool.QueryRow(ctx, `SELECT max(version) FROM legal_documents WHERE kind = 'terms'`).Scan(&last); err != nil {
		t.Fatal(err)
	}
	next := last + 1
	dropLegalVersions(t, pool, "terms", last)

	p := readyDraft(t, pool, seller, "Gated")
	p, err := studio.Publish(ctx, seller, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	endEarlyAccess(t, pool, p.Listing.ID)
	// Everyone accepted v1 when it was backfilled; give the buyer that too.
	var v1 uuid.UUID
	_ = pool.QueryRow(ctx, `SELECT id FROM legal_documents WHERE kind = 'terms' AND version = 1`).Scan(&v1)
	exec(t, pool, `INSERT INTO legal_acceptances (user_id, document_id) VALUES ($1, $2), ($3, $2) ON CONFLICT DO NOTHING`, buyer, v1, seller)
	if pending, _ := svc.Pending(ctx, buyer); len(pending) != 0 {
		t.Fatalf("nothing pending yet: %+v", pending)
	}

	// A later terms version comes into force and asks everyone to accept again.
	var v2 uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO legal_documents (kind, version, body_markdown, effective_at, published_at, requires_reacceptance)
		VALUES ('terms', $1, 'New terms', now() - interval '1 hour', now() - interval '2 days', true) RETURNING id`, next).Scan(&v2); err != nil {
		t.Fatal(err)
	}
	_, err = offers.MakeOffer(ctx, buyer, p.Listing.ID, MakeOfferInput{AmountCents: 4_000_000})
	wantCode(t, err, "TERMS_REACCEPTANCE_REQUIRED")
	pending, err := svc.Pending(ctx, buyer)
	if err != nil || len(pending) != 1 || pending[0].Version != next || pending[0].Kind != "terms" {
		t.Fatalf("pending: %v %+v", err, pending)
	}
	// Browsing and drafts stay open; accepting is the way out.
	if _, err := NewListingService(pool).Detail(ctx, p.Listing.ID, &buyer); err != nil {
		t.Fatalf("browsing must stay open: %v", err)
	}
	wantCode(t, svc.Accept(ctx, buyer, nil, "", ""), "VALIDATION_FAILED")
	wantCode(t, svc.Accept(ctx, buyer, []uuid.UUID{uuid.New()}, "", ""), "NOT_FOUND")
	if err := svc.Accept(ctx, buyer, []uuid.UUID{v2}, "198.51.100.4", "agent"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Accept(ctx, buyer, []uuid.UUID{v2}, "198.51.100.4", "agent"); err != nil {
		t.Fatalf("accepting twice is harmless: %v", err)
	}
	if _, err := offers.MakeOffer(ctx, buyer, p.Listing.ID, MakeOfferInput{AmountCents: 4_000_000}); err != nil {
		t.Fatalf("after accepting: %v", err)
	}
}

func TestLegalPlaceholders(t *testing.T) {
	body := "Between [COMPANY LEGAL NAME] and you. See [Fees](/legal/fees), [1] and [Beta]. " +
		"[COUNTRY, SANCTIONS AND EXPORT-CONTROL ELIGIBILITY] [COMPANY LEGAL NAME] [WARRANTY DISCLAIMER, INCLUDING THAT THE SERVICE IS PROVIDED AS IS]"
	got := legalBlanks(body)
	want := []string{"[COMPANY LEGAL NAME]", "[COUNTRY, SANCTIONS AND EXPORT-CONTROL ELIGIBILITY]", "[WARRANTY DISCLAIMER, INCLUDING THAT THE SERVICE IS PROVIDED AS IS]"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %v", got)
	}
	for _, clean := range []string{"Plain text.", "[1] and [a] and [Acceptable Use Policy](/legal/acceptable-use) and [A]", "[Beta]"} {
		if g := legalBlanks(clean); len(g) != 0 {
			t.Fatalf("%q matched %v", clean, g)
		}
	}
}

func TestLegalPublishCheck(t *testing.T) {
	// A finished document: links, citations and live fee placeholders are fine.
	clean := "# Terms\n\nThe fee is {{success_fee_percent}}, paid by {{escrow_fee_payer}}. See [Fees](/legal/fees) and [1]."
	if err := legalPublishCheck(clean); err != nil {
		t.Fatalf("clean document refused: %v", err)
	}
	// A note mid-text that quotes the word is not the draft note.
	if err := legalPublishCheck("Text.\n\nThis is not a > **DRAFT note."); err != nil {
		t.Fatalf("only a leading blockquote note counts: %v", err)
	}

	body := "> **DRAFT FOR LEGAL REVIEW. NOT IN FORCE.** Delete me.\n\n" +
		"Between [COMPANY LEGAL NAME] of [REGISTERED ADDRESS] and you. Fee {{success_fee_percent}}, " +
		"law {{governing_law}} and {{governing_law}} again, [COMPANY LEGAL NAME]."
	err := legalPublishCheck(body)
	if err == nil {
		t.Fatal("an unfinished document must be refused")
		return // for staticcheck, which can miss that Fatal ends the test
	}
	if err.Code != CodeLegalHasPlaceholders || err.Status != 409 {
		t.Fatalf("code = %s %d", err.Code, err.Status)
	}
	want := []string{"[COMPANY LEGAL NAME]", "[REGISTERED ADDRESS]", "{{governing_law}}", "the DRAFT FOR LEGAL REVIEW note"}
	if strings.Join(err.Missing, "|") != strings.Join(want, "|") {
		t.Fatalf("missing = %v", err.Missing)
	}
	for _, s := range []string{"[COMPANY LEGAL NAME]", "{{governing_law}}", "draft note"} {
		if !strings.Contains(err.Message, s) {
			t.Errorf("message should mention %q: %s", s, err.Message)
		}
	}
	if strings.Contains(err.Message, "success_fee_percent") {
		t.Errorf("a known placeholder is not a problem: %s", err.Message)
	}
}
