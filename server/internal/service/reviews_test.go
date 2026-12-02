package service

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/models"
)

type reviewFixture struct {
	pool          *pgxpool.Pool
	reviews       *ReviewService
	seller, buyer uuid.UUID
	dealID        uuid.UUID
}

// openReviewDeal builds a deal that is still awaiting signatures.
func openReviewDeal(t *testing.T, name string) reviewFixture {
	t.Helper()
	pool := newTestPool(t)
	ctx := context.Background()
	f := reviewFixture{pool: pool, reviews: NewReviewService(pool, slog.New(slog.DiscardHandler))}
	f.seller, f.buyer = newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, f.seller, f.buyer)
	exec(t, pool, `UPDATE users SET kyc_status = 'verified' WHERE id = $1`, f.buyer) // offers of $10,000+ need it
	p, err := NewStudioService(pool).Publish(ctx, f.seller, readyDraft(t, pool, f.seller, name).ID)
	if err != nil {
		t.Fatal(err)
	}
	offers := NewOfferService(pool)
	ref, err := offers.MakeOffer(ctx, f.buyer, p.Listing.ID, MakeOfferInput{AmountCents: 4_000_000})
	if err != nil {
		t.Fatal(err)
	}
	if f.dealID, err = offers.Accept(ctx, f.seller, ref.ID, AcceptOfferInput{Signing: esigned("Seller")}); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f reviewFixture) complete(t *testing.T, ago time.Duration) {
	t.Helper()
	exec(t, f.pool, `UPDATE deals SET status = 'completed', completed_at = now() - make_interval(secs => $2) WHERE id = $1`,
		f.dealID, ago.Seconds())
}

func TestDoubleBlindReviewsAndModeration(t *testing.T) {
	f := openReviewDeal(t, "Reviewone")
	ctx := context.Background()
	buyerReview := ReviewInput{Rating: 5, Accuracy: ptr(4), Communication: 5, Handover: ptr(5), Body: "Smooth sale."}

	_, err := f.reviews.Submit(ctx, f.buyer, f.dealID, buyerReview)
	wantCode(t, err, "CONFLICT") // not completed yet
	f.complete(t, 0)
	_, err = f.reviews.State(ctx, newUser(t, f.pool, "Stranger"), f.dealID)
	wantCode(t, err, "NOT_FOUND")

	bad := buyerReview
	bad.Handover = nil
	_, err = f.reviews.Submit(ctx, f.buyer, f.dealID, bad)
	wantCode(t, err, "VALIDATION_FAILED") // a seller is also rated on accuracy and handover
	bad = buyerReview
	bad.Rating = 6
	_, err = f.reviews.Submit(ctx, f.buyer, f.dealID, bad)
	wantCode(t, err, "VALIDATION_FAILED")

	st, err := f.reviews.Submit(ctx, f.buyer, f.dealID, buyerReview)
	if err != nil || st.Mine == nil || st.Mine.PublishedAt != nil || st.PublishesAt == nil || st.CanReview {
		t.Fatalf("buyer submit: %v %+v", err, st)
	}
	_, err = f.reviews.Submit(ctx, f.buyer, f.dealID, buyerReview)
	wantCode(t, err, "CONFLICT") // no second review, no edits

	// Sealed: the seller can't see it, and neither does the profile.
	st, err = f.reviews.State(ctx, f.seller, f.dealID)
	if err != nil || st.Theirs != nil || !st.CanReview || st.RevieweeRole != "buyer" {
		t.Fatalf("seller state: %v %+v", err, st)
	}
	profile := func() models.PublicProfile {
		p := models.PublicProfile{ID: f.seller}
		if err := AttachTrackRecord(ctx, f.pool, &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if p := profile(); len(p.Reviews) != 0 || p.Track.RatingCount != 0 {
		t.Fatalf("unpublished review leaked: %+v", p.Track)
	}

	// Reviewing a buyer takes no accuracy or handover.
	_, err = f.reviews.Submit(ctx, f.seller, f.dealID, ReviewInput{Rating: 4, Accuracy: ptr(3), Communication: 4})
	wantCode(t, err, "VALIDATION_FAILED")
	st, err = f.reviews.Submit(ctx, f.seller, f.dealID, ReviewInput{Rating: 4, Communication: 4})
	if err != nil || st.Mine.PublishedAt == nil || st.Theirs == nil || st.Theirs.Rating != 5 {
		t.Fatalf("seller submit: %v %+v", err, st)
	}

	p := profile()
	if len(p.Reviews) != 1 || p.Track.RatingCount != 1 || *p.Track.RatingAverage != 5 || p.Track.DealsAsSeller != 1 ||
		p.Track.VolumeBand != "$10k–$50k" || len(p.Track.RecentDeals) != 1 {
		t.Fatalf("seller profile: %+v %+v", p.Track, p.Reviews)
	}
	if p.Reviews[0].ListingName != "Reviewone" {
		t.Fatalf("listing name = %q", p.Reviews[0].ListingName)
	}

	// One public reply, by the reviewee only.
	reviewID := p.Reviews[0].ID
	_, err = f.reviews.Reply(ctx, f.buyer, reviewID, "Thanks!")
	wantCode(t, err, "NOT_FOUND")
	r, err := f.reviews.Reply(ctx, f.seller, reviewID, "Thank you.")
	if err != nil || r.Reply == nil || r.Reply.Body != "Thank you." {
		t.Fatalf("reply: %v %+v", err, r)
	}
	_, err = f.reviews.Reply(ctx, f.seller, reviewID, "Again")
	wantCode(t, err, "CONFLICT")

	// Reports: only the reviewee, once. Staff hide it with a reason.
	wantCode(t, f.reviews.Report(ctx, f.buyer, reviewID, "Unfair"), "NOT_FOUND")
	wantCode(t, f.reviews.Report(ctx, f.seller, reviewID, " "), "VALIDATION_FAILED")
	if err := f.reviews.Report(ctx, f.seller, reviewID, "This is untrue."); err != nil {
		t.Fatal(err)
	}
	wantCode(t, f.reviews.Report(ctx, f.seller, reviewID, "Again"), "CONFLICT")

	admin := NewAdminService(f.pool)
	adminID, supportID := newStaff(t, f.pool, models.RoleAdmin), newStaff(t, f.pool, models.RoleSupport)
	queue, err := admin.ReviewReports(ctx, supportID, "open")
	found := false
	for _, q := range queue {
		found = found || (q.ID == reviewID && len(q.Reports) == 1)
	}
	if err != nil || !found {
		t.Fatalf("queue: %v %+v", err, queue)
	}
	wantCode(t, admin.HideReview(ctx, supportID, reviewID, "no"), "FORBIDDEN")
	wantCode(t, admin.HideReview(ctx, adminID, reviewID, ""), "VALIDATION_FAILED")
	if err := admin.HideReview(ctx, adminID, reviewID, "Not about the deal."); err != nil {
		t.Fatal(err)
	}
	var audited int
	_ = f.pool.QueryRow(ctx, `SELECT count(*)::int FROM audit_log WHERE action = 'review.hide' AND entity_id = $1`, reviewID.String()).Scan(&audited)
	if audited != 1 {
		t.Fatalf("audit rows = %d", audited)
	}
	// Hidden reviews leave the rating but not the deal count.
	p = profile()
	if len(p.Reviews) != 0 || p.Track.RatingCount != 0 || p.Track.RatingAverage != nil || p.Track.DealsAsSeller != 1 {
		t.Fatalf("after hide: %+v", p.Track)
	}
	if err := admin.UnhideReview(ctx, adminID, reviewID); err != nil {
		t.Fatal(err)
	}
	if p = profile(); len(p.Reviews) != 1 {
		t.Fatal("unhide did not restore the review")
	}

	// A listing whose NDA hides its identity is described by category only.
	exec(t, f.pool, `UPDATE products SET nda_mode = 'builtin', nda_hidden = ARRAY['identity'] WHERE owner_id = $1`, f.seller)
	p = profile()
	want := "a SaaS business in " + models.CategoryLabel("developer_tools")
	if p.Reviews[0].ListingName != want || p.Track.RecentDeals[0].ListingName != want {
		t.Fatalf("masked names = %q, %q", p.Reviews[0].ListingName, p.Track.RecentDeals[0].ListingName)
	}
}

func TestReviewWindowAndAutoPublish(t *testing.T) {
	f := openReviewDeal(t, "Reviewtwo")
	ctx := context.Background()
	f.complete(t, 61*24*time.Hour)
	_, err := f.reviews.Submit(ctx, f.buyer, f.dealID, ReviewInput{Rating: 5, Accuracy: ptr(5), Communication: 5, Handover: ptr(5)})
	wantCode(t, err, "CONFLICT") // window closed

	f.complete(t, 10*24*time.Hour)
	if _, err := f.reviews.Submit(ctx, f.buyer, f.dealID, ReviewInput{Rating: 3, Accuracy: ptr(3), Communication: 3, Handover: ptr(3)}); err != nil {
		t.Fatal(err)
	}
	// Not yet 14 days: still sealed.
	if err := f.reviews.Tick(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	st, _ := f.reviews.State(ctx, f.buyer, f.dealID)
	if st.Mine.PublishedAt != nil {
		t.Fatal("published too early")
	}
	// 14 days after the first submission it goes public without the other side.
	exec(t, f.pool, `UPDATE deal_reviews SET created_at = now() - interval '15 days' WHERE deal_id = $1`, f.dealID)
	if err := f.reviews.Tick(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	st, _ = f.reviews.State(ctx, f.buyer, f.dealID)
	if st.Mine.PublishedAt == nil {
		t.Fatal("not published after 14 days")
	}
}

func TestReviewRequestAndReminderEmails(t *testing.T) {
	f := openReviewDeal(t, "Reviewthree")
	ctx := context.Background()
	f.complete(t, 8*24*time.Hour)
	for i := 0; i < 2; i++ { // idempotent
		if err := f.reviews.Tick(ctx, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	_ = f.pool.QueryRow(ctx, `SELECT count(*)::int FROM email_outbox WHERE template_key = 'deal_review_reminder' AND user_id = ANY($1)`,
		[]uuid.UUID{f.buyer, f.seller}).Scan(&n)
	if n != 2 {
		t.Fatalf("reminders = %d, want one per party", n)
	}
	// Someone who already reviewed isn't reminded again once the other side's request is dealt with.
	exec(t, f.pool, `DELETE FROM email_outbox WHERE user_id = ANY($1)`, []uuid.UUID{f.buyer, f.seller})
	if _, err := f.reviews.Submit(ctx, f.buyer, f.dealID, ReviewInput{Rating: 5, Accuracy: ptr(5), Communication: 5, Handover: ptr(5)}); err != nil {
		t.Fatal(err)
	}
	if err := f.reviews.Tick(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	_ = f.pool.QueryRow(ctx, `SELECT count(*)::int FROM email_outbox WHERE template_key = 'deal_review_reminder' AND user_id = $1`, f.buyer).Scan(&n)
	if n != 0 {
		t.Fatalf("reviewer was reminded: %d", n)
	}
}

func TestVolumeBand(t *testing.T) {
	for cents, want := range map[int64]string{0: "", 500_000: "Under $10k", 4_000_000: "$10k–$50k", 20_000_000: "$100k–$500k", 200_000_000: "$1M+"} {
		if got := models.VolumeBand(cents); got != want {
			t.Errorf("VolumeBand(%d) = %q, want %q", cents, got, want)
		}
	}
}

func TestProfileReviewsPaging(t *testing.T) {
	f := openReviewDeal(t, "Reviewpage")
	ctx := context.Background()
	f.complete(t, 0)
	profiles := NewProfileService(f.pool, nil, ProfileOptions{})

	// Seven published reviews, two sharing a timestamp, one hidden, one unpublished.
	base := time.Now().UTC().Truncate(time.Microsecond).Add(-time.Hour)
	ids := map[uuid.UUID]bool{}
	for i := 0; i < 9; i++ {
		reviewer := newUser(t, f.pool, "Reviewer")
		cleanupUsers(t, f.pool, reviewer)
		at := base.Add(time.Duration(i/2) * time.Minute) // pairs share a published_at
		var id uuid.UUID
		if err := f.pool.QueryRow(ctx, `
			INSERT INTO deal_reviews (deal_id, reviewer_id, reviewee_id, rating, accuracy, communication, handover, published_at, hidden_at)
			VALUES ($1, $2, $3, 5, 5, 5, 5,
			        CASE WHEN $5 THEN NULL ELSE $4::timestamptz END,
			        CASE WHEN $6 THEN now() ELSE NULL END)
			RETURNING id`, f.dealID, reviewer, f.seller, at, i == 7, i == 3).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if i != 7 && i != 3 {
			ids[id] = true
		}
	}

	seen := map[uuid.UUID]bool{}
	var order []models.Review
	cursor, pages := "", 0
	for {
		page, err := profiles.Reviews(ctx, f.seller, 3, cursor)
		if err != nil {
			t.Fatal(err)
		}
		pages++
		for _, r := range page.Reviews {
			if seen[r.ID] {
				t.Fatalf("duplicate review %s across pages", r.ID)
			}
			if !ids[r.ID] {
				t.Fatalf("hidden or unpublished review %s returned", r.ID)
			}
			seen[r.ID] = true
			order = append(order, r)
		}
		if page.NextCursor == nil {
			break
		}
		cursor = *page.NextCursor
		if pages > 10 {
			t.Fatal("cursor never ends")
		}
	}
	if len(seen) != len(ids) || pages != 3 {
		t.Fatalf("saw %d of %d reviews in %d pages", len(seen), len(ids), pages)
	}
	for i := 1; i < len(order); i++ {
		a, b := order[i-1], order[i]
		if a.PublishedAt.Before(*b.PublishedAt) || (a.PublishedAt.Equal(*b.PublishedAt) && a.ID.String() < b.ID.String()) {
			t.Fatalf("order broken at %d", i)
		}
	}

	// The limit is capped, a bad cursor is rejected, an unknown profile is 404.
	if p, err := profiles.Reviews(ctx, f.seller, 500, ""); err != nil || len(p.Reviews) != len(ids) || p.NextCursor != nil {
		t.Fatalf("capped page: %v %+v", err, p)
	}
	_, err := profiles.Reviews(ctx, f.seller, 3, "not-a-cursor")
	wantCode(t, err, "VALIDATION_FAILED")
	_, err = profiles.Reviews(ctx, uuid.New(), 3, "")
	wantCode(t, err, "NOT_FOUND")

	// Listing names are masked the same way as on the profile.
	exec(t, f.pool, `UPDATE products SET nda_mode = 'builtin', nda_hidden = ARRAY['identity'] WHERE owner_id = $1`, f.seller)
	p, err := profiles.Reviews(ctx, f.seller, 3, "")
	if err != nil || p.Reviews[0].ListingName != "a SaaS business in "+models.CategoryLabel("developer_tools") {
		t.Fatalf("mask: %v %+v", err, p.Reviews)
	}
}
