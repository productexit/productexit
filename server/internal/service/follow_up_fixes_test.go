package service

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// Opening the GitHub card must not unlink a repository a handover is waiting
// on, and an installation GitHub refuses for now (suspended, rate limited) is
// not an uninstalled one.
func TestGitHubSettingsKeepsWhatAHandoverNeeds(t *testing.T) {
	ctx := t.Context()
	inst, repo, ghUser := githubTestIDs()
	f := &fakeGitHub{installID: inst, repoID: repo, owner: "seller-co", login: "seller-gh", userID: ghUser, admins: map[string]bool{}}
	svc, _ := testGitHubService(t, f, "whsec")
	pool := svc.pool
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM github_installations WHERE id = $1`, inst) })
	dealID := dealAwaitingFunding(t, pool, seller, buyer, 4_500_000, "USD")
	productID, _ := repos.DealProductID(ctx, pool, dealID)
	exec(t, pool, `INSERT INTO github_installations (id, user_id, account_login) VALUES ($1, $2, 'seller-co')`, inst, seller)
	if err := repos.LinkProductRepo(ctx, pool, productID, inst, repo, "seller-co/app", true); err != nil {
		t.Fatal(err)
	}

	// Refused for now: nothing changes, handover or not.
	f.tokenStatus = http.StatusForbidden
	if _, err := svc.Settings(ctx, seller, productID); err != nil {
		t.Fatal(err)
	}
	if rows, _ := repos.ProductRepos(ctx, pool, productID); len(rows) != 1 || rows[0].LostAccessAt != nil {
		t.Fatalf("after a 403 = %+v", rows)
	}

	// Uninstalled while the handover waits: kept, and marked lost.
	exec(t, pool, `UPDATE deals SET status = 'handover_in_progress' WHERE id = $1`, dealID)
	f.tokenStatus = http.StatusNotFound
	if _, err := svc.Settings(ctx, seller, productID); err != nil {
		t.Fatal(err)
	}
	if rows, _ := repos.ProductRepos(ctx, pool, productID); len(rows) != 1 || rows[0].LostAccessAt == nil {
		t.Fatalf("during a handover = %+v", rows)
	}

	// With nothing waiting, an uninstalled app's repositories are unlinked.
	exec(t, pool, `UPDATE deals SET status = 'completed' WHERE id = $1`, dealID)
	if _, err := svc.Settings(ctx, seller, productID); err != nil {
		t.Fatal(err)
	}
	if rows, _ := repos.ProductRepos(ctx, pool, productID); len(rows) != 0 {
		t.Fatalf("after the handover = %+v", rows)
	}
}

// GitHub won't list contributors of a huge repository. The rest still syncs.
func TestGitHubSyncWithTooManyContributors(t *testing.T) {
	ctx := t.Context()
	inst, repo, ghUser := githubTestIDs()
	f := &fakeGitHub{installID: inst, repoID: repo, owner: "seller-co", login: "seller-gh", userID: ghUser, tooLarge: true}
	svc, _ := testGitHubService(t, f, "whsec")
	pool := svc.pool
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM github_installations WHERE id = $1`, inst) })
	id := readyDraft(t, pool, seller, "Hugerepo").ID
	exec(t, pool, `INSERT INTO github_installations (id, user_id, account_login) VALUES ($1, $2, 'seller-co')`, inst, seller)
	if err := repos.LinkProductRepo(ctx, pool, id, inst, repo, "seller-co/app", true); err != nil {
		t.Fatal(err)
	}
	row, err := repos.ProductRepo(ctx, pool, id, repo)
	if err != nil {
		t.Fatal(err)
	}
	svc.syncRepo(ctx, row)
	row, err = repos.ProductRepo(ctx, pool, id, repo)
	if err != nil || row.SyncError != "" || row.Contributors != nil || row.Commits90d == nil || *row.Commits90d != 88 {
		t.Fatalf("row = %+v, %v", row, err)
	}
}

// Rewards in different currencies are never added together, and the W-9
// threshold (US dollars) counts each at its exchange rate.
func TestReferralTotalsPerCurrency(t *testing.T) {
	pool := useTestRates(t)
	acc, authSvc := newTestAccount(t)
	ctx := t.Context()
	sign := func(name string) uuid.UUID {
		s, err := authSvc.Signup(ctx, name+"-"+uuid.NewString()+"@example.com", "a-long-password", name)
		if err != nil {
			t.Fatal(err)
		}
		exec(t, pool, `UPDATE users SET residence_country = 'US', kyc_status = 'verified' WHERE id = $1`, s.User.ID)
		return s.User.ID
	}
	referrer, seller, buyer, admin := sign("Referrer"), sign("Seller"), sign("Buyer"), sign("Admin")
	exec(t, pool, `INSERT INTO referrals (referrer_id, referred_user_id, status) VALUES ($1, $2, 'active')`, referrer, seller)
	reward := func(currency string, cents int64, status string) uuid.UUID {
		dealID, cleanup := insertTestDeal(t, acc, seller, buyer, 100_000, 1000)
		t.Cleanup(cleanup)
		if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return repos.CreateRewardForDeal(ctx, tx, dealID, time.Now()) }); err != nil {
			t.Fatal(err)
		}
		var id uuid.UUID
		if err := pool.QueryRow(ctx, `UPDATE referral_rewards SET currency = $2, amount_cents = $3, status = $4 WHERE deal_id = $1 RETURNING id`,
			dealID, currency, cents, status).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	usd := reward("USD", 30_000, "approved")
	eur := reward("EUR", 29_000, "approved") // $313.20
	reward("CAD", 5_000, "void")

	svc := NewReferralService(pool, "https://productexit.test")
	sum, err := svc.Summary(ctx, referrer)
	if err != nil {
		t.Fatal(err)
	}
	want := []ReferralTotal{{Currency: "EUR", ApprovedCents: 29_000}, {Currency: "USD", ApprovedCents: 30_000}}
	if sum.ApprovedCents != 30_000 || !slices.Equal(sum.Totals, want) {
		t.Fatalf("approved = %d, totals = %+v", sum.ApprovedCents, sum.Totals)
	}

	// $300 paid plus EUR 290 is $613.20: over $600, though 300 + 290 is not.
	setSetting(t, pool, "referral_w9_threshold_cents", "60000")
	if err := svc.PayReward(ctx, admin, usd, "WISE-1"); err != nil {
		t.Fatal(err)
	}
	wantCode(t, svc.PayReward(ctx, admin, eur, "WISE-2"), CodeTaxFormRequired)
	// With no rate for it, the reward counts as over.
	exec(t, pool, `UPDATE referral_rewards SET currency = 'GBP', amount_cents = 100 WHERE id = $1`, eur)
	wantCode(t, svc.PayReward(ctx, admin, eur, "WISE-2"), CodeTaxFormRequired)
}

// One bad row must not hold up the publishing or the reminders behind it.
func TestReviewTickGoesOnAfterAFailure(t *testing.T) {
	ctx := t.Context()
	bad, good := openReviewDeal(t, "Tickbad"), openReviewDeal(t, "Tickgood")
	for _, f := range []reviewFixture{bad, good} {
		f.complete(t, 20*24*time.Hour)
		if _, err := f.reviews.Submit(ctx, f.buyer, f.dealID, ReviewInput{Rating: 5, Accuracy: ptr(5), Communication: 5, Handover: ptr(5)}); err != nil {
			t.Fatal(err)
		}
		exec(t, f.pool, `UPDATE deal_reviews SET created_at = now() - interval '15 days' WHERE deal_id = $1`, f.dealID)
	}
	refuseEmailTo(t, bad.pool, bad.seller)
	if err := good.reviews.Tick(ctx, time.Now()); err == nil {
		t.Fatal("the failure must be reported")
	}
	if st, err := good.reviews.State(ctx, good.buyer, good.dealID); err != nil || st.Mine.PublishedAt == nil {
		t.Fatalf("the good review was not published: %+v %v", st, err)
	}
	if st, err := bad.reviews.State(ctx, bad.buyer, bad.dealID); err != nil || st.Mine.PublishedAt != nil {
		t.Fatalf("the bad review was published without its notice: %+v %v", st, err)
	}
	if n := outboxCount(t, good.pool, good.seller, emailtpl.DealReviewReminder); n != 1 {
		t.Fatalf("reminders = %d", n)
	}

	// Someone already reminded leaves the list, or 200 of them would hide the rest.
	targets, err := repos.ReviewReminderTargets(ctx, good.pool, reviewReminderAfter, reviewWindow(ctx, good.pool), 10_000)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range targets {
		if x.DealID == good.dealID {
			t.Fatalf("still a target after its reminder: %+v", x)
		}
	}
}

func TestPromotionTickGoesOnAfterAFailure(t *testing.T) {
	acc, _ := newTestAccount(t)
	pool, ctx := acc.pool, t.Context()
	users := []uuid.UUID{newUser(t, pool, "One"), newUser(t, pool, "Two")}
	cleanupUsers(t, pool, users...)
	key := "featured_tick_" + uuid.NewString()[:8]
	exec(t, pool, `INSERT INTO billing_products (key, name, kind, amount_cents, currency, active, metadata)
		VALUES ($1, 'Featured', 'one_time', 1000, 'usd', true, '{"grants": "featured", "subject": "listing"}')`, key)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM entitlements WHERE product_key = $1`, key)
		_, _ = pool.Exec(context.Background(), `DELETE FROM billing_products WHERE key = $1`, key)
	})
	for i, u := range users {
		_, productID := insertPublishedListing(t, acc, u)
		exec(t, pool, `INSERT INTO entitlements (user_id, product_key, subject_type, subject_id, starts_at, ends_at, source)
			VALUES ($1, $2, 'listing', $3, now() - interval '5 days', now() + make_interval(hours => $4), 'admin')`, u, key, productID, 10+i)
	}
	// The one the tick reaches first is the one that fails.
	ending, err := repos.FeaturesEnding(ctx, pool, featuredEndingNotice)
	if err != nil {
		t.Fatal(err)
	}
	var order []uuid.UUID
	for _, f := range ending {
		if slices.Contains(users, f.SellerID) {
			order = append(order, f.SellerID)
		}
	}
	if len(order) != 2 {
		t.Fatalf("ending = %+v", ending)
	}
	bad, good := order[0], order[1]
	refuseEmailTo(t, pool, bad)
	if err := NewPromotionService(pool, slog.New(slog.DiscardHandler)).Tick(ctx); err == nil {
		t.Fatal("the failure must be reported")
	}
	if n := outboxCount(t, pool, good, emailtpl.FeaturedEnding); n != 1 {
		t.Fatalf("notices = %d", n)
	}
}

func (h *metaHarness) rejected(name string) (productID, listingID uuid.UUID, b repos.BoostRow) {
	h.t.Helper()
	productID, listingID, b = h.launched(name)
	h.fake.SetEffective(extString(b, extAd), "DISAPPROVED")
	h.fake.Feedback[extString(b, extAd)] = map[string]any{"global": map[string]string{"Financial claims": "No."}}
	if err := h.sync(b.ID); err != nil {
		h.t.Fatal(err)
	}
	if b = h.row(b.ID); b.Status != models.BoostRejected {
		h.t.Fatalf("status = %s", b.Status)
	}
	return productID, listingID, b
}

// The seller bought another boost after Meta rejected the first.
func TestBoostRetryWhileAnotherIsActive(t *testing.T) {
	h := newMetaHarness(t)
	productID, _, b := h.rejected("Retrytaken")
	h.pay(productID)
	boostReason(t, h.boosts.RetryMeta(h.ctx, h.admin, b.ID), models.BoostReasonAlreadyBoosted)
	if r := h.row(b.ID); r.Status != models.BoostRejected {
		t.Fatalf("status = %s", r.Status)
	}
}

// A retry starts a new run: figures frozen and results sent for the rejected
// one must not end its syncing or its results email.
func TestBoostRetryStartsAFreshRun(t *testing.T) {
	h := newMetaHarness(t)
	_, _, b := h.rejected("Retryfrozen")
	exec(t, h.pool, `UPDATE boost_campaigns SET stats_frozen_at = now(), results_sent_at = now() WHERE id = $1`, b.ID)
	if err := h.boosts.RetryMeta(h.ctx, h.admin, b.ID); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.StatsFrozenAt != nil || r.ResultsSentAt != nil {
		t.Fatalf("frozen %v, results %v", r.StatsFrozenAt, r.ResultsSentAt)
	}
}

// An ad that waits days for its first delivery still gets its full run.
func TestBoostAdSetEndFollowsALateStart(t *testing.T) {
	h := newMetaHarness(t)
	_, _, b := h.launched("Latestart")
	adSet := extString(b, extAdSet)
	h.fake.SetEffective(extString(b, extAd), "PENDING_REVIEW")
	before := h.fake.Get(adSet).Params["end_time"]
	if err := h.sync(b.ID); err != nil {
		t.Fatal(err)
	}
	if got := h.fake.Get(adSet).Params["end_time"]; got != before {
		t.Fatalf("moved with no delay: %s → %s", before, got)
	}
	// Three days later it still hasn't delivered.
	later := time.Now().Add(72 * time.Hour)
	h.boosts.now = func() time.Time { return later }
	if err := h.sync(b.ID); err != nil {
		t.Fatal(err)
	}
	r := h.row(b.ID)
	end, err := time.Parse(time.RFC3339, extString(r, extEndTime))
	if want := later.AddDate(0, 0, b.DurationDays); err != nil || end.Sub(want).Abs() > time.Minute || r.EndsAt != nil {
		t.Fatalf("ad set ends %v, want %v (%v)", end, want, err)
	}
	if h.fake.Get(adSet).Params["end_time"] == before {
		t.Fatal("Meta was not told")
	}
}

// With the Marketing API gone (credentials removed), a boost past its end is
// still completed, a day later.
func TestBoostEndsWithoutTheSyncer(t *testing.T) {
	h := newMetaHarness(t)
	_, listingID, b := h.launched("Nosyncer")
	run := func(ago string) string {
		exec(t, h.pool, `UPDATE boost_campaigns SET status = 'running', starts_at = now() - interval '9 days', ends_at = now() - $2::interval WHERE id = $1`, b.ID, ago)
		if err := h.boosts.tick(h.ctx, []uuid.UUID{listingID}); err != nil {
			t.Fatal(err)
		}
		return h.row(b.ID).Status
	}
	if got := run("2 hours"); got != models.BoostRunning {
		t.Fatalf("two hours after the end = %s, want the syncer to finish it", got)
	}
	if got := run("25 hours"); got != models.BoostCompleted {
		t.Fatalf("a day after the end = %s", got)
	}
}

// A boost paused for a new ad for two weeks, approved while the listing is
// under offer, waits for the offer from now, and keeps its paused time.
func TestBoostApprovedUnderOfferStartsItsOwnWait(t *testing.T) {
	h := newBoostHarness(t)
	productID, listingID := h.publicListing("Approvedoffer")
	b := h.launched(productID)
	exec(t, h.pool, `UPDATE products SET nda_mode = 'builtin', nda_hidden = '{identity}', updated_at = now() + interval '1 second' WHERE id = $1`, productID)
	tick := func() {
		t.Helper()
		if err := h.boosts.tick(h.ctx, []uuid.UUID{listingID}); err != nil {
			t.Fatal(err)
		}
	}
	tick()
	exec(t, h.pool, `UPDATE boost_campaigns SET starts_at = now() - interval '16 days', paused_at = now() - interval '15 days',
		ends_at = now() - interval '9 days' WHERE id = $1`, b.ID)
	exec(t, h.pool, `UPDATE listings SET status = 'under_offer' WHERE id = $1`, listingID)
	if _, err := h.boosts.Approve(h.ctx, h.seller, productID, h.cvProduct(productID)); err != nil {
		t.Fatal(err)
	}
	if err := h.boosts.StaffApprove(h.ctx, h.admin, b.ID, h.cv(b.ID)); err != nil {
		t.Fatal(err)
	}
	tick()
	r := h.row(b.ID)
	if r.Status != models.BoostPaused || r.PauseReason != models.BoostPauseUnderOffer {
		t.Fatalf("status = %s %s", r.Status, r.PauseReason)
	}
	if time.Since(*r.PausedAt) > time.Hour || r.PausedSeconds < 15*24*3600-60 || time.Until(*r.EndsAt) < 6*24*time.Hour-time.Hour {
		t.Fatalf("paused at %v for %ds, ends %v", r.PausedAt, r.PausedSeconds, r.EndsAt)
	}
}

// After a sale the seller no longer has the listing's Studio page.
func TestBoostNoticeAfterASaleLinksToTheArchive(t *testing.T) {
	h := newBoostHarness(t)
	productID, _ := h.publicListing("Soldboost")
	b := h.row(h.launched(productID).ID)
	link := func(dedupe string) string {
		t.Helper()
		if err := pgx.BeginFunc(h.ctx, h.pool, func(tx pgx.Tx) error {
			return notifyBoost(h.ctx, tx, b, emailtpl.BoostResumed, dedupe, "Your boost", "Body.", map[string]string{"Ends": "soon"})
		}); err != nil {
			t.Fatal(err)
		}
		var path string
		if err := h.pool.QueryRow(h.ctx, `SELECT data->>'Path' FROM email_outbox WHERE dedupe_key = $1`,
			emailtpl.BoostResumed+":"+b.ID.String()+":"+dedupe).Scan(&path); err != nil {
			t.Fatal(err)
		}
		return path
	}
	if got := link("before"); got != studioListingPath(productID) {
		t.Fatalf("before the sale = %s", got)
	}
	buyer := newUser(t, h.pool, "Buyer")
	exec(t, h.pool, `UPDATE products SET owner_id = $2, former_owner_id = $3 WHERE id = $1`, productID, buyer, h.seller)
	t.Cleanup(func() {
		_, _ = h.pool.Exec(context.Background(), `UPDATE products SET owner_id = $2, former_owner_id = NULL WHERE id = $1`, productID, h.seller)
		_, _ = h.pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, buyer)
	})
	if got := link("after"); got != "/studio/archive" {
		t.Fatalf("after the sale = %s", got)
	}
}

// Suspending is what matters most, so it happens before the report is closed,
// and a sender who is already suspended doesn't leave the report stuck.
func TestSuspendSenderReportIsAllOrNothing(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	msgs, admin := NewMessageService(pool), NewAdminService(pool)
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	adminID := newStaff(t, pool, models.RoleAdmin)
	first, err := msgs.Inquire(ctx, buyer, publishedListing(t, pool, seller, "published"), "Hello.", nil)
	if err != nil {
		t.Fatal(err)
	}
	report := func(body string) uuid.UUID {
		t.Helper()
		m, err := msgs.Reply(ctx, seller, first.ConversationID, body, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := msgs.Report(ctx, buyer, m.MessageID, "scam", ""); err != nil {
			t.Fatal(err)
		}
		return m.MessageID
	}
	state := func(id uuid.UUID) (open int, removed bool) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT (SELECT count(*)::int FROM message_reports WHERE message_id = $1 AND status = 'open'), removed_at IS NOT NULL
			FROM conversation_messages WHERE id = $1`, id).Scan(&open, &removed); err != nil {
			t.Fatal(err)
		}
		return open, removed
	}
	one, two := report("One"), report("Two")

	// An admin can't be suspended: nothing is decided.
	exec(t, pool, `UPDATE users SET platform_role = 'admin' WHERE id = $1`, seller)
	wantCode(t, admin.ResolveMessageReport(ctx, adminID, one, models.ReportSuspendSender, "Scam."), "CONFLICT")
	if open, removed := state(one); open != 1 || removed {
		t.Fatalf("after the refusal: open %d, removed %v", open, removed)
	}
	exec(t, pool, `UPDATE users SET platform_role = 'user' WHERE id = $1`, seller)

	for _, id := range []uuid.UUID{one, two} { // the second finds them suspended already
		if err := admin.ResolveMessageReport(ctx, adminID, id, models.ReportSuspendSender, "Scam."); err != nil {
			t.Fatal(err)
		}
		if open, removed := state(id); open != 0 || !removed {
			t.Fatalf("open %d, removed %v", open, removed)
		}
	}
	// Nothing open: nobody is suspended over it.
	exec(t, pool, `UPDATE users SET suspended_at = NULL WHERE id = $1`, seller)
	wantCode(t, admin.ResolveMessageReport(ctx, adminID, two, models.ReportSuspendSender, "Scam."), "CONFLICT")
	var suspended bool
	if err := pool.QueryRow(ctx, `SELECT suspended_at IS NOT NULL FROM users WHERE id = $1`, seller).Scan(&suspended); err != nil || suspended {
		t.Fatalf("suspended over a closed report: %v %v", suspended, err)
	}
}

// While the web server is down each page must not wait for it in turn.
func TestSEOShellFailureIsRemembered(t *testing.T) {
	seo := newSEO(t, nil)
	calls, fail := 0, true
	seo.fetchHook = func(ctx context.Context) (string, error) {
		calls++
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if fail {
			return "", errors.New("down")
		}
		return testShell, nil
	}
	// A visitor who left says nothing about the web server.
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	_, _ = seo.getShell(gone)
	for range 3 {
		if _, err := seo.getShell(t.Context()); !errors.Is(err, ErrShellUnavailable) {
			t.Fatalf("err = %v", err)
		}
	}
	if calls != 2 {
		t.Fatalf("fetches = %d, want the visitor's own and one more", calls)
	}
	fail = false
	seo.shellFailedAt = time.Now().Add(-shellRetry)
	if _, err := seo.getShell(t.Context()); err != nil {
		t.Fatalf("after the wait: %v", err)
	}
}

func TestSEOLegalVersionsThatDontExist(t *testing.T) {
	pool := newTestPool(t)
	seo := newSEO(t, pool)
	last := lastPublished(t, pool, models.LegalAcceptableUse)
	for path, want := range map[string]int{
		"/legal/acceptable-use":       200,
		"/legal/acceptable-use/v/1":   200,
		"/legal/acceptable-use/v/999": 404,
		"/legal/acceptable-use/v/01":  404,
		"/legal/acceptable-use/v/x":   404,
		"/legal/acceptable-use/v":     404,
		"/legal/acceptable-use/more":  404,
		"/legal/nonsense":             404,
	} {
		page, err := seo.Render(t.Context(), path)
		if err != nil || page.Status != want {
			t.Errorf("%s = %d %v, want %d (last version %d)", path, page.Status, err, want, last)
		}
	}
}

// A sale in another currency has a different number for the same price.
func TestComparableSalesUseOneCurrency(t *testing.T) {
	acc, _ := newTestAccount(t)
	pool, ctx := acc.pool, t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	for _, currency := range []string{"USD", "CAD"} {
		id, cleanup := insertTestDeal(t, acc, seller, buyer, 7_654_321, 500)
		t.Cleanup(cleanup)
		exec(t, pool, `UPDATE deals SET currency = $2 WHERE id = $1`, id, currency)
		exec(t, pool, `UPDATE products SET category = 'finance' WHERE id = (SELECT l.product_id FROM listings l JOIN deals d ON d.listing_id = l.id WHERE d.id = $1)`, id)
	}
	comps, err := repos.ComparableSales(ctx, pool, "finance", "USD", 7_654_321, 7_654_321, 10)
	if err != nil || len(comps) != 1 || comps[0].Currency != "USD" {
		t.Fatalf("comparables = %+v %v", comps, err)
	}
}

// An admin who is leaving doesn't count as the admin who stays.
func TestLastAdminIgnoresOnesLeaving(t *testing.T) {
	acc, authSvc := newTestAccount(t)
	ctx := t.Context()
	const pw = "a-long-password"
	var ids []uuid.UUID
	for range 2 {
		s, err := authSvc.Signup(ctx, "leaving-"+uuid.NewString()+"@example.com", pw, "Admin")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, s.User.ID)
	}
	t.Cleanup(func() { _, _ = acc.pool.Exec(context.Background(), `DELETE FROM users WHERE id = ANY($1)`, ids) })
	withoutOtherAdmins(t, authSvc, uuid.Nil)
	exec(t, acc.pool, `UPDATE users SET platform_role = 'admin', email_verified_at = now() WHERE id = ANY($1)`, ids)
	if _, err := acc.RequestDeletion(ctx, ids[0], pw, "DELETE"); err != nil {
		t.Fatal(err)
	}
	_, err := acc.RequestDeletion(ctx, ids[1], pw, "DELETE")
	wantCode(t, err, "CONFLICT")
	_, err = NewAdminService(acc.pool).SetRole(ctx, ids[1], ids[1], models.RoleUser)
	wantCode(t, err, "CONFLICT")

	// The one leaving can still go: the other stays.
	exec(t, acc.pool, `UPDATE users SET deletion_scheduled_for = now() - interval '1 minute' WHERE id = $1`, ids[0])
	acc.purgeDue(ctx)
	var deleted bool
	if err := acc.pool.QueryRow(ctx, `SELECT deleted_at IS NOT NULL FROM users WHERE id = $1`, ids[0]).Scan(&deleted); err != nil || !deleted {
		t.Fatalf("deleted = %v %v", deleted, err)
	}

	// A deleted account isn't an active one.
	list, err := repos.ListAdminUsers(ctx, acc.pool, repos.AdminUserFilter{Query: ids[0].String(), Status: "active"}, 10, 0)
	if err != nil || list.Total != 0 {
		t.Fatalf("active accounts = %+v %v", list, err)
	}
}

// Two admins demoting each other's last colleague at once must leave one.
func TestTwoAdminsLeavingAtOnce(t *testing.T) {
	acc, authSvc := newTestAccount(t)
	ctx := t.Context()
	const pw = "a-long-password"
	var ids []uuid.UUID
	for range 2 {
		s, err := authSvc.Signup(ctx, "atonce-"+uuid.NewString()+"@example.com", pw, "Admin")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, s.User.ID)
	}
	t.Cleanup(func() { _, _ = acc.pool.Exec(context.Background(), `DELETE FROM users WHERE id = ANY($1)`, ids) })
	withoutOtherAdmins(t, authSvc, uuid.Nil)
	admin := NewAdminService(acc.pool)
	for range 10 {
		exec(t, acc.pool, `UPDATE users SET platform_role = 'admin' WHERE id = ANY($1)`, ids)
		done := make(chan error, 2)
		for _, id := range ids {
			go func() { _, err := admin.SetRole(ctx, id, id, models.RoleUser); done <- err }()
		}
		<-done
		<-done
		var n int
		if err := acc.pool.QueryRow(ctx, `SELECT count(*)::int FROM users WHERE id = ANY($1) AND platform_role = 'admin'`, ids).Scan(&n); err != nil || n != 1 {
			t.Fatalf("admins left = %d %v", n, err)
		}
	}
}

// Publishing checks the text it makes permanent, not the text before a save
// that lands at the same moment.
func TestLegalPublishChecksTheTextItPublishes(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	svc := NewLegalService(pool)
	actor := newStaff(t, pool, models.RoleAdmin)
	stashLegalDraft(t, pool, models.LegalCookies)
	dropLegalVersions(t, pool, models.LegalCookies, lastVersion(t, pool, models.LegalCookies))
	id, err := repos.SaveLegalDraft(ctx, pool, models.LegalCookies, "Clean text.", time.Now(), false, actor)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := repos.SaveLegalDraft(ctx, tx, models.LegalCookies, "Text with a [COMPANY LEGAL NAME].", time.Now(), false, actor); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := svc.Publish(ctx, actor, id); done <- err }()
	time.Sleep(300 * time.Millisecond) // Publish is now waiting for the save
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	wantCode(t, <-done, CodeLegalHasPlaceholders)
}

// Saving a letter someone else changed meanwhile must not undo their change.
func TestEditLOIFromAnOldCopy(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	deals := NewDealService(pool)
	dealID, draft := loiDeal(t, pool, seller, buyer, 900_000)
	opened, err := deals.Get(ctx, seller, dealID)
	if err != nil {
		t.Fatal(err)
	}
	theirs := draft
	theirs.ExclusivityDays = 45
	if _, err := deals.EditLOI(ctx, buyer, dealID, theirs); err != nil { // an installed client sends no hash
		t.Fatal(err)
	}
	mine := draft
	mine.DDDays, mine.DocumentHash = 30, loiHash(opened)
	_, err = deals.EditLOI(ctx, seller, dealID, mine)
	wantCode(t, err, CodeDocumentChanged)
	now, err := deals.Get(ctx, seller, dealID)
	if err != nil {
		t.Fatal(err)
	}
	mine.DocumentHash, mine.ExclusivityDays = loiHash(now), 45
	if _, err := deals.EditLOI(ctx, seller, dealID, mine); err != nil {
		t.Fatal(err)
	}
}

func TestPublicSettingsGiveTheMinimumInspection(t *testing.T) {
	pool := newTestPool(t)
	var want int
	if err := repos.GetSetting(context.Background(), pool, "min_inspection_days", &want); err != nil {
		t.Fatal(err)
	}
	got, err := NewSettingsService(pool).Public(context.Background())
	if err != nil || got.MinInspectionDays != want || want == 0 {
		t.Fatalf("minimum inspection = %d, want %d (%v)", got.MinInspectionDays, want, err)
	}
}
