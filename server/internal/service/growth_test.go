package service

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/fx"
	"github.com/productexit/productexit/server/internal/guides"
	"github.com/productexit/productexit/server/internal/mailer"
	"github.com/productexit/productexit/server/internal/mailer/mailertest"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

func TestProfileFits(t *testing.T) {
	n := func(v int64) *int64 { return &v }
	rates, err := fx.New(time.Now(), map[string]string{"USD": "1.25"})
	if err != nil {
		t.Fatal(err)
	}
	usd := repos.MatchSubject{Currency: "USD", PriceCents: 1_000_000, MRRCents: n(50_000)}
	eur := repos.MatchSubject{Currency: "EUR", PriceCents: 1_000_000}
	hidden := repos.MatchSubject{Currency: "USD", PriceCents: 1_000_000, FinancialsHidden: true, MRRCents: n(50_000)}
	for name, c := range map[string]struct {
		p    repos.ProfileCriteria
		l    repos.MatchSubject
		want bool
	}{
		"within budget":         {repos.ProfileCriteria{BudgetMax: n(1_000_000)}, usd, true},
		"over budget":           {repos.ProfileCriteria{BudgetMax: n(999_999)}, usd, false},
		"under budget":          {repos.ProfileCriteria{BudgetMin: n(1_000_001)}, usd, false},
		"converted over":        {repos.ProfileCriteria{BudgetMax: n(1_200_000)}, eur, false},
		"converted within":      {repos.ProfileCriteria{BudgetMax: n(1_250_000)}, eur, true},
		"no rate":               {repos.ProfileCriteria{BudgetMax: n(9_000_000)}, repos.MatchSubject{Currency: "GBP", PriceCents: 1}, false},
		"mrr within":            {repos.ProfileCriteria{MinMRR: n(10_000), MaxMRR: n(60_000)}, usd, true},
		"mrr too low":           {repos.ProfileCriteria{MinMRR: n(60_000)}, usd, false},
		"no revenue":            {repos.ProfileCriteria{MinMRR: n(1)}, repos.MatchSubject{Currency: "USD"}, false},
		"hidden mrr alone":      {repos.ProfileCriteria{MinMRR: n(1)}, hidden, false},
		"hidden mrr is ignored": {repos.ProfileCriteria{MinMRR: n(9_000_000), BudgetMax: n(2_000_000)}, hidden, true},
		"hidden, wrong budget":  {repos.ProfileCriteria{MinMRR: n(1), BudgetMax: n(1)}, hidden, false},
	} {
		if got := profileFits(c.p, c.l, rates); got != c.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestNormalizeNewsletterEmail(t *testing.T) {
	if got, err := NormalizeNewsletterEmail("  Alex@Example.COM "); err != nil || got != "alex@example.com" {
		t.Fatalf("got %q %v", got, err)
	}
	for _, bad := range []string{"", "alex", "alex@localhost", "Alex <a@example.com>", "a@example.com, b@example.com"} {
		if _, err := NormalizeNewsletterEmail(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func buyerWithProfile(t *testing.T, pool *pgxpool.Pool, name string) uuid.UUID {
	t.Helper()
	id := newUser(t, pool, name)
	exec(t, pool, `INSERT INTO buyer_profiles (user_id, buyer_type, categories) VALUES ($1, 'individual', ARRAY['developer_tools'])`, id)
	return id
}

func TestMatchingAndInvitations(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	matching, watch := NewMatchingService(pool), newWatch(t)
	seller, stranger := newUser(t, pool, "Seller"), newUser(t, pool, "Stranger")
	profile := buyerWithProfile(t, pool, "Profile buyer")
	closed := buyerWithProfile(t, pool, "Closed buyer")
	busy := buyerWithProfile(t, pool, "Busy buyer")
	searcher := newUser(t, pool, "Searcher")
	cleanupUsers(t, pool, seller, stranger, profile, closed, busy, searcher)
	exec(t, pool, `UPDATE buyer_profiles SET open_to_invitations = false WHERE user_id = $1`, closed)

	listing := publishedListing(t, pool, seller, "published")
	var product uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT product_id FROM listings WHERE id = $1`, listing).Scan(&product); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `UPDATE products SET name = 'Hushmatch', nda_mode = 'builtin', nda_hidden = ARRAY['identity'] WHERE id = $1`, product)
	if _, err := watch.SaveSearch(ctx, searcher, SaveSearchInput{Name: "Mine", AlertFrequency: "off",
		Query: json.RawMessage(`{"category":["developer_tools"]}`)}); err != nil {
		t.Fatal(err)
	}
	// The busy buyer already has this week's five invitations.
	for range models.MaxInvitationsPerWeek {
		other := publishedListing(t, pool, stranger, "published")
		exec(t, pool, `INSERT INTO listing_invitations (listing_id, buyer_id) VALUES ($1, $2)`, other, busy)
	}

	_, err := matching.Matches(ctx, stranger, product)
	wantCode(t, err, "NOT_FOUND")
	m, err := matching.Matches(ctx, seller, product)
	if err != nil {
		t.Fatal(err)
	}
	// The shared database may hold other buyers who match, so look at ours.
	stored := func(buyer uuid.UUID) (found bool) {
		_ = pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM listing_buyer_matches WHERE listing_id = $1 AND buyer_id = $2)`, listing, buyer).Scan(&found)
		return found
	}
	for _, b := range []uuid.UUID{profile, closed, busy, searcher} {
		if !stored(b) {
			t.Fatalf("buyer %s should match", b)
		}
	}
	if stored(seller) || m.Matched < 4 || m.Invitable < 1 || m.Remaining != models.MaxInvitationsPerListing {
		t.Fatalf("summary: %+v", m)
	}
	// Leave only our buyers, so inviting never touches anyone else in the shared database.
	exec(t, pool, `DELETE FROM listing_buyer_matches WHERE listing_id = $1 AND buyer_id <> ALL($2)`, listing, []uuid.UUID{profile, closed, busy, searcher})

	_, err = matching.Invite(ctx, seller, product, 21)
	wantCode(t, err, "VALIDATION_FAILED")
	m, err = matching.Invite(ctx, seller, product, 20)
	if err != nil {
		t.Fatal(err)
	}
	if m.Invited != 1 || m.Remaining != 19 || m.Invitable != 0 {
		t.Fatalf("only the open buyer under the cap, with a profile, is invited: %+v", m)
	}
	_, err = matching.Invite(ctx, seller, product, 1)
	wantCode(t, err, "CONFLICT")

	invites, err := matching.Invitations(ctx, profile)
	if err != nil || len(invites) != 1 || invites[0].Listing.Name != models.ConfidentialName {
		t.Fatalf("invitations: %v %+v", err, invites)
	}
	raw, _ := json.Marshal(invites)
	if strings.Contains(strings.ToLower(string(raw)), "hushmatch") || strings.Contains(string(raw), seller.String()) {
		t.Fatalf("an invitation must not name the seller or a hidden listing: %s", raw)
	}
	var data string
	if err := pool.QueryRow(ctx, `SELECT data::text FROM email_outbox WHERE user_id = $1 AND template_key = $2`, profile, emailtpl.ListingInvitation).Scan(&data); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(data, "Hushmatch") || strings.Contains(data, "@") {
		t.Fatalf("email data leaks: %s", data)
	}

	wantCode(t, matching.Decline(ctx, stranger, invites[0].ID, models.DeclinePrice), "NOT_FOUND")
	wantCode(t, matching.Decline(ctx, profile, invites[0].ID, "because"), "VALIDATION_FAILED")
	if err := matching.Decline(ctx, profile, invites[0].ID, models.DeclinePrice); err != nil {
		t.Fatal(err)
	}
	m, err = matching.Matches(ctx, seller, product)
	if err != nil || m.Declined != 1 || len(m.DeclineReasons) != 1 || m.DeclineReasons[0] != (models.ReasonCount{Reason: "price", Count: 1}) {
		t.Fatalf("reasons: %v %+v", err, m)
	}

	// The one-click unsubscribe closes the buyer to invitations.
	if err := repos.DisablePreference(ctx, pool, profile, emailtpl.CategoryInvitations); err != nil {
		t.Fatal(err)
	}
	if want, err := repos.UserWantsEmail(ctx, pool, profile, emailtpl.CategoryInvitations); err != nil || want {
		t.Fatalf("should be closed: %v %v", want, err)
	}
}

func TestInvitationsWaitForEarlyAccess(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	matching := NewMatchingService(pool)
	seller, free, pro := newUser(t, pool, "Seller"), buyerWithProfile(t, pool, "Free"), buyerWithProfile(t, pool, "Pro")
	cleanupUsers(t, pool, seller, free, pro)
	makeMember(t, pool, pro)
	listing := publishedListing(t, pool, seller, "published")
	exec(t, pool, `UPDATE listings SET public_at = now() + interval '1 day' WHERE id = $1`, listing)
	var product uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT product_id FROM listings WHERE id = $1`, listing).Scan(&product); err != nil {
		t.Fatal(err)
	}
	if _, err := matching.Matches(ctx, seller, product); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `DELETE FROM listing_buyer_matches WHERE listing_id = $1 AND buyer_id <> ALL($2)`, listing, []uuid.UUID{free, pro})
	m, err := matching.Invite(ctx, seller, product, 5)
	if err != nil || !m.EarlyAccess || m.Invited != 1 {
		t.Fatalf("only the Pro buyer can be invited early: %v %+v", err, m)
	}
	if list, _ := matching.Invitations(ctx, free); len(list) != 0 {
		t.Fatal("the free buyer would get a 404 on the listing")
	}
}

func newsletterFixture(t *testing.T) (*NewsletterService, *mailertest.Server) {
	t.Helper()
	pool := newTestPool(t)
	smtp := mailertest.Start(t)
	env := mapSettings{"SMTP_HOST": smtp.Host, "SMTP_PORT": smtp.Port, "EMAIL_FROM": "no-reply@productexit.test"}
	m := mailer.New(env)
	return NewNewsletterService(pool, slog.New(slog.DiscardHandler), m, "https://productexit.test",
		[]guides.Guide{
			{Slug: "how-escrow-works", Title: "How escrow works", Description: "Escrow in short.", Tags: []string{"escrow"}},
			{Slug: "deleting-your-account", Title: "Deleting your account", Description: "How to leave.", Tags: []string{"help", "account"}},
		}), smtp
}

func TestNewsletterDoubleOptInAndDigest(t *testing.T) {
	news, smtp := newsletterFixture(t)
	pool, ctx := news.pool, context.Background()
	seller, buyer, off := newUser(t, pool, "Seller"), buyerWithProfile(t, pool, "Digest buyer"), buyerWithProfile(t, pool, "No digest")
	cleanupUsers(t, pool, seller, buyer, off)
	exec(t, pool, `UPDATE users SET notify_digest = false WHERE id = $1`, off)
	email := "reader-" + uuid.NewString() + "@example.com"
	// A date far from the real one, so the real week's issue is never claimed.
	monday := time.Date(2190, 3, 1, 10, 0, 0, 0, time.UTC)
	for monday.Weekday() != time.Monday {
		monday = monday.AddDate(0, 0, 1)
	}
	week := monday.Format("2006-01-02")
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM newsletter_subscribers WHERE email = $1`, email)
		_, _ = pool.Exec(ctx, `DELETE FROM email_outbox WHERE template_key = $1 AND dedupe_key LIKE $2`, emailtpl.WeeklyDigest, "%:"+week+":%")
		_, _ = pool.Exec(ctx, `DELETE FROM newsletter_issues WHERE week = $1::date`, week)
	})

	if err := news.Subscribe(ctx, strings.ToUpper(email), "footer"); err != nil {
		t.Fatal(err)
	}
	news.mailWG.Wait()
	msgs := smtp.Messages()
	if len(msgs) != 1 {
		t.Fatalf("one confirmation email, got %d", len(msgs))
	}
	body := strings.ReplaceAll(strings.ReplaceAll(msgs[0], "=\r\n", ""), "=3D", "=")
	match := regexp.MustCompile(`newsletter/confirm\?token=([A-Za-z0-9_%\-]+)`).FindStringSubmatch(body)
	if match == nil {
		t.Fatalf("no link in %q", body)
	}
	token, _ := url.QueryUnescape(match[1])
	sub, err := repos.GetSubscriber(ctx, pool, email)
	if err != nil || sub.Active() {
		t.Fatalf("unconfirmed: %v %+v", err, sub)
	}
	wantCode(t, news.Confirm(ctx, "nonsense"), CodeNewsletterTokenInvalid)
	if err := news.Confirm(ctx, token); err != nil {
		t.Fatal(err)
	}
	wantCode(t, news.Confirm(ctx, token), CodeNewsletterTokenInvalid) // single use
	if sub, _ = repos.GetSubscriber(ctx, pool, email); !sub.Active() {
		t.Fatal("should be active")
	}
	// Signing up again sends nothing and changes nothing.
	if err := news.Subscribe(ctx, email, ""); err != nil {
		t.Fatal(err)
	}
	news.mailWG.Wait()
	if len(smtp.Messages()) != 1 {
		t.Fatal("an active subscriber gets no second confirmation")
	}

	// A masked listing and an open one became public in the week before `monday`.
	masked, open := publishedListing(t, pool, seller, "published"), publishedListing(t, pool, seller, "published")
	exec(t, pool, `UPDATE listings SET published_at = $2, public_at = $2 WHERE id = ANY($1)`, []uuid.UUID{masked, open}, monday.Add(-24*time.Hour))
	exec(t, pool, `UPDATE products SET name = 'Hushdigest', tagline = 'Secret tagline', nda_mode = 'builtin', nda_hidden = ARRAY['identity']
		WHERE id = (SELECT product_id FROM listings WHERE id = $1)`, masked)
	exec(t, pool, `UPDATE products SET name = 'Openlydigest' WHERE id = (SELECT product_id FROM listings WHERE id = $1)`, open)

	if n, err := news.QueueWeeklyDigest(ctx, monday.Add(-2*time.Hour)); err != nil || n != 0 {
		t.Fatalf("before 09:00: %d %v", n, err)
	}
	if n, err := news.QueueWeeklyDigest(ctx, monday.AddDate(0, 0, 1)); err != nil || n != 0 {
		t.Fatalf("not Monday: %d %v", n, err)
	}
	n, err := news.QueueWeeklyDigest(ctx, monday)
	if err != nil || n < 2 {
		t.Fatalf("queued %d %v", n, err)
	}
	if again, err := news.QueueWeeklyDigest(ctx, monday.Add(time.Hour)); err != nil || again != 0 {
		t.Fatalf("once a week: %d %v", again, err)
	}
	var data string
	if err := pool.QueryRow(ctx, `SELECT data::text FROM email_outbox WHERE subscriber_id = $1`, sub.ID).Scan(&data); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(data, "Openlydigest") || !strings.Contains(data, "Confidential listing · Developer tools") ||
		strings.Contains(data, "Hushdigest") || strings.Contains(data, "hushdigest") || strings.Contains(data, "Secret tagline") ||
		!strings.Contains(data, "guides/how-escrow-works") {
		t.Fatalf("digest data: %s", data)
	}
	if got := len(outboxRows(t, pool, buyer, emailtpl.WeeklyDigest)); got != 1 {
		t.Fatalf("buyers get it by default: %d", got)
	}
	if got := len(outboxRows(t, pool, off, emailtpl.WeeklyDigest)) + len(outboxRows(t, pool, seller, emailtpl.WeeklyDigest)); got != 0 {
		t.Fatalf("opted out and sellers get none: %d", got)
	}

	// Deliver to the subscriber and use the one-click link.
	exec(t, pool, `UPDATE email_outbox SET send_after = now() WHERE subscriber_id = $1`, sub.ID)
	notes := NewNotificationService(pool, slog.New(slog.DiscardHandler), news.mailer, "https://productexit.test", "secret")
	if sent, err := notes.sendDueTo(ctx, []uuid.UUID{sub.ID}); err != nil || sent != 1 {
		t.Fatalf("sent %d %v", sent, err)
	}
	last := smtp.Messages()[len(smtp.Messages())-1]
	if !strings.Contains(last, "List-Unsubscribe-Post") {
		t.Fatalf("no one-click header: %s", last)
	}
	category, err := notes.Unsubscribe(ctx, notes.unsubscribeToken(sub.ID, emailtpl.CategoryNewsletter))
	if err != nil || category != emailtpl.CategoryNewsletter {
		t.Fatal(category, err)
	}
	if sub, _ = repos.GetSubscriber(ctx, pool, email); sub.Active() {
		t.Fatal("should be unsubscribed")
	}
}

func TestDigestNeverRecommendsHelpArticles(t *testing.T) {
	shipped := []guides.Guide{{Slug: "disputes", Tags: []string{"help"}}, {Slug: "how-escrow-works", Tags: []string{"escrow"}}}
	news := NewNewsletterService(nil, nil, nil, "https://productexit.test", shipped)
	if len(news.guides) != 1 || news.guides[0].Slug != "how-escrow-works" {
		t.Fatalf("guides: %+v", news.guides)
	}
	if shipped[0].Slug != "disputes" || shipped[1].Slug != "how-escrow-works" {
		t.Fatal("the caller's list is shared with /guides and must not change")
	}
}

func TestNewsletterOverview(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	news := NewNewsletterService(pool, nil, nil, "https://productexit.test", nil)
	source := "t-" + uuid.NewString()[:8]
	before, err := news.Overview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	reader := buyerWithProfile(t, pool, "Has an account too")
	cleanupUsers(t, pool, reader)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM newsletter_subscribers WHERE source = $1`, source) })
	exec(t, pool, `INSERT INTO newsletter_subscribers (email, source, confirmed_at, unsubscribed_at, suppressed_at, suppressed_reason)
		SELECT lower(email), $1, now(), NULL::timestamptz, NULL::timestamptz, NULL FROM users WHERE id = $2
		UNION ALL SELECT 'active-' || $1 || '@example.com', $1, now(), NULL, NULL, NULL
		UNION ALL SELECT 'waiting-' || $1 || '@example.com', $1, NULL, NULL, NULL, NULL
		UNION ALL SELECT 'left-' || $1 || '@example.com', $1, now(), now(), NULL, NULL
		UNION ALL SELECT 'bounced-' || $1 || '@example.com', $1, now(), NULL, now(), 'hard_bounce'`, source, reader)
	after, err := news.Overview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// The account holder who also signed up is one person.
	if got := after.NextIssueRecipients - before.NextIssueRecipients; got != 2 {
		t.Fatalf("reach grew by %d, want 2", got)
	}
	for _, s := range after.Sources {
		if s.Source == source {
			if s.Active != 2 || s.Waiting != 1 || s.Unsubscribed != 1 {
				t.Fatalf("counts: %+v", s)
			}
			return
		}
	}
	t.Fatal("source missing")
}

func TestDigestSettingDefault(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	user := newUser(t, pool, "Someone")
	cleanupUsers(t, pool, user)
	get := func() models.AccountSettings {
		s, err := repos.GetAccountSettings(ctx, pool, user)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := get()
	if s.NotifyDigest {
		t.Fatal("off for someone who hasn't acted as a buyer")
	}
	if _, err := repos.UpdateAccountSettings(ctx, pool, user, s); err != nil { // saving unchanged keeps the default
		t.Fatal(err)
	}
	exec(t, pool, `INSERT INTO buyer_profiles (user_id, buyer_type) VALUES ($1, 'individual')`, user)
	if !get().NotifyDigest {
		t.Fatal("on once they are a buyer")
	}
	s = get()
	s.NotifyDigest = false
	if out, err := repos.UpdateAccountSettings(ctx, pool, user, s); err != nil || out.NotifyDigest {
		t.Fatal("an explicit off sticks", err)
	}
}

func TestPublicAPI(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	api := NewPublicAPIService(pool, NewAdminService(pool), NewListingService(pool), "https://productexit.test")
	admin, user, seller := newStaff(t, pool, models.RoleAdmin), newUser(t, pool, "User"), newUser(t, pool, "Seller")
	cleanupUsers(t, pool, user, seller)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM api_keys WHERE created_by = $1`, admin) })

	_, err := api.CreateKey(ctx, user, CreateAPIKeyInput{Name: "n", Owner: "o"})
	wantCode(t, err, "FORBIDDEN")
	issued, err := api.CreateKey(ctx, admin, CreateAPIKeyInput{Name: "Aggregator", Owner: "partner@example.com"})
	if err != nil || !strings.HasPrefix(issued.Secret, "sk_") || issued.Key.RateLimit != 600 {
		t.Fatalf("issue: %v %+v", err, issued)
	}
	var stored int
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM api_keys WHERE key_hash = $1`, issued.Secret).Scan(&stored)
	if stored != 0 {
		t.Fatal("the secret must not be stored")
	}
	if _, err := api.Authenticate(ctx, issued.Secret, models.ScopeListingsRead); err != nil {
		t.Fatal(err)
	}
	_, err = api.Authenticate(ctx, "sk_wrong", models.ScopeListingsRead)
	wantCode(t, err, "UNAUTHORIZED")

	listing := publishedListing(t, pool, seller, "published")
	early := publishedListing(t, pool, seller, "published")
	draft := publishedListing(t, pool, seller, "draft")
	exec(t, pool, `UPDATE listings SET public_at = now() + interval '1 day' WHERE id = $1`, early)
	exec(t, pool, `UPDATE products SET name = 'Hushapi', nda_mode = 'builtin', nda_hidden = ARRAY['identity','financials']
		WHERE id = (SELECT product_id FROM listings WHERE id = $1)`, listing)

	got, err := api.Listing(ctx, listing.String())
	if err != nil || got.Name != models.ConfidentialName || !got.NDARequired || got.MRRCents != nil ||
		!strings.HasPrefix(got.URL, "https://productexit.test/listings/saas-business-") {
		t.Fatalf("masked summary: %v %+v", err, got)
	}
	for _, id := range []uuid.UUID{early, draft} {
		_, err := api.Listing(ctx, id.String())
		wantCode(t, err, "NOT_FOUND")
	}
	page, err := api.Listings(ctx, repos.ListingFilter{IDs: []uuid.UUID{listing, early, draft}, EarlyAccess: true})
	if err != nil || page.Total != 1 || page.Listings[0].ID != listing {
		t.Fatalf("anonymous visibility only: %v %+v", err, page)
	}

	if err := api.RevokeKey(ctx, admin, issued.Key.ID); err != nil {
		t.Fatal(err)
	}
	_, err = api.Authenticate(ctx, issued.Secret, models.ScopeListingsRead)
	wantCode(t, err, "UNAUTHORIZED")
}
