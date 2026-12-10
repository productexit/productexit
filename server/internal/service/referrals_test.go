package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

func TestReferralFlagsRules(t *testing.T) {
	now := time.Now()
	ref := repos.SignupFingerprint{Email: "a@acme-corp.example", IPHash: "ip1", CreatedAt: now.Add(-time.Hour)}
	newcomer := repos.SignupFingerprint{Email: "b@acme-corp.example"}
	if got := referralFlags(ref, newcomer, "other-ip"); len(got) != 1 || got[0] != "same_email_domain" {
		t.Fatalf("same company domain: flags = %v", got)
	}
	// Public mail providers don't count as a shared company.
	ref.Email, newcomer.Email = "a@gmail.com", "b@gmail.com"
	if got := referralFlags(ref, newcomer, "other-ip"); len(got) != 0 {
		t.Fatalf("shared public provider flagged: %v", got)
	}
	if got := referralFlags(ref, newcomer, "ip1"); len(got) != 1 || got[0] != "same_ip_24h" {
		t.Fatalf("same ip within a day: flags = %v", got)
	}
	// An IP match alone doesn't count once the referrer's account is older than a day.
	ref.CreatedAt = now.Add(-72 * time.Hour)
	if got := referralFlags(ref, newcomer, "ip1"); len(got) != 0 {
		t.Fatalf("old account on same ip flagged: %v", got)
	}
	// Blank signals never match each other.
	ref.IPHash = ""
	ref.CreatedAt = now.Add(-time.Hour)
	if got := referralFlags(ref, newcomer, ""); len(got) != 0 {
		t.Fatalf("blank signals matched: %v", got)
	}
}

func TestReferralRateExample(t *testing.T) {
	// 1.5% of $100,000 is $1,500; a 20% share of it is $300.
	r := referralRate(models.PlanBasic, 150, 2000)
	if r.ExampleFeeCents != 150_000 || r.ExampleRewardCents != 30_000 || r.ExampleKeptCents != 120_000 {
		t.Fatalf("rate = %+v", r)
	}
	// Shares that don't divide evenly round as CreateRewardForDeal does, and
	// the two parts always add up to the fee.
	r = referralRate(models.PlanPlus, 333, 3333)
	if r.ExampleFeeCents != 333_000 || r.ExampleRewardCents != 110_989 || r.ExampleRewardCents+r.ExampleKeptCents != r.ExampleFeeCents {
		t.Fatalf("rate = %+v", r)
	}
}

func TestReferralCodeShape(t *testing.T) {
	for _, ok := range []string{"AbCd1234", "zzzzzzzz"} {
		if !ValidReferralCode(ok) {
			t.Errorf("%q should be valid", ok)
		}
	}
	for _, bad := range []string{"", "short", "toolongcode1", "has-dash", "../etc/pa"} {
		if ValidReferralCode(bad) {
			t.Errorf("%q should be invalid", bad)
		}
	}
}

func TestSignupIPHashIsKeyed(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	const ip = "203.0.113.7"
	got := signupIPHash(key, ip)
	if got == "" || got == ip {
		t.Fatalf("hash = %q", got)
	}
	if got != signupIPHash(key, " "+ip+" ") {
		t.Fatal("hash must be deterministic for one key and ignore surrounding space")
	}
	// Not a plain (or the old prefixed) SHA-256 anyone could recompute over IPv4.
	for _, unkeyed := range []string{ip, "referral/ip/v1:" + ip, "referral/ip/v2:" + ip} {
		sum := sha256.Sum256([]byte(unkeyed))
		if got == hex.EncodeToString(sum[:]) {
			t.Fatalf("hash equals unkeyed SHA-256 of %q", unkeyed)
		}
	}
	if got == signupIPHash([]byte("another-key-another-key-another-k"), ip) {
		t.Fatal("hash must depend on the key")
	}
	if signupIPHash(key, "198.51.100.1") == got {
		t.Fatal("different addresses share a hash")
	}
	if signupIPHash(key, "") != "" || signupIPHash(nil, ip) != "" {
		t.Fatal("blank address or missing key must store nothing")
	}
}

func TestReferralRewardLifecycle(t *testing.T) {
	acc, authSvc := newTestAccount(t)
	ctx := context.Background()
	const pw = "a-long-password"
	referrer, err := authSvc.Signup(ctx, "ref-"+uuid.NewString()+"@alpha.example", pw, "Referrer")
	if err != nil {
		t.Fatal(err)
	}
	code, err := repos.EnsureReferralCode(ctx, acc.pool, referrer.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	// A different company domain, so nothing is flagged.
	seller, err := authSvc.SignupWith(ctx, SignupInput{
		Email: "seller-" + uuid.NewString() + "@beta.example", Password: pw, DisplayName: "Seller",
		AcceptCurrent: true, Referral: code,
	})
	if err != nil {
		t.Fatal(err)
	}
	var status string
	if err := acc.pool.QueryRow(ctx, `SELECT status FROM referrals WHERE referred_user_id = $1`, seller.User.ID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "active" {
		t.Fatalf("referral status = %s, want active", status)
	}
	// The buyer is a separate account. The seller has to be KYC-verified to earn a reward.
	buyer, err := authSvc.Signup(ctx, "buyer-"+uuid.NewString()+"@gamma.example", pw, "Buyer")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := acc.pool.Exec(ctx, `UPDATE users SET kyc_status = 'verified' WHERE id = $1`, seller.User.ID); err != nil {
		t.Fatal(err)
	}
	dealID, cleanup := insertTestDeal(t, acc, seller.User.ID, buyer.User.ID, 100_000, 1000)
	t.Cleanup(cleanup)

	// Completing the deal earns 20% of the 10% success fee: $10,000 fee, $2,000 reward.
	now := time.Now()
	if err := pgx.BeginFunc(ctx, acc.pool, func(tx pgx.Tx) error {
		return repos.CreateRewardForDeal(ctx, tx, dealID, now)
	}); err != nil {
		t.Fatal(err)
	}
	var amount int64
	var rstatus string
	var availableAt time.Time
	if err := acc.pool.QueryRow(ctx, `SELECT amount_cents, status, available_at FROM referral_rewards WHERE deal_id = $1`, dealID).
		Scan(&amount, &rstatus, &availableAt); err != nil {
		t.Fatal(err)
	}
	if amount != 2000 || rstatus != "pending" {
		t.Fatalf("reward = %d %s, want 2000 pending", amount, rstatus)
	}
	if d := availableAt.Sub(now); d < 13*24*time.Hour || d > 15*24*time.Hour {
		t.Fatalf("hold = %v, want about 14 days", d)
	}

	// Not approved during the hold.
	if err := acc.pool.QueryRow(ctx, `SELECT status FROM referral_rewards WHERE deal_id = $1`, dealID).Scan(&rstatus); err != nil || rstatus != "pending" {
		t.Fatalf("reward approved during the hold: %s, %v", rstatus, err)
	}
	// Approved once the window has passed.
	if _, err := repos.ApproveDueRewards(ctx, acc.pool, now.Add(15*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	var rewardID uuid.UUID
	if err := acc.pool.QueryRow(ctx, `SELECT id FROM referral_rewards WHERE deal_id = $1 AND status = 'approved'`, dealID).Scan(&rewardID); err != nil {
		t.Fatalf("reward not approved after hold: %v", err)
	}

	// Paying needs a reference and an approved reward.
	svc := NewReferralService(acc.pool, "https://productexit.test")
	if err := svc.PayReward(ctx, buyer.User.ID, rewardID, "  "); err == nil {
		t.Fatal("paid without a reference")
	}
	// No payout to a referrer with no country on file, or a sanctioned one.
	exec(t, acc.pool, `UPDATE users SET residence_country = NULL WHERE id = $1`, referrer.User.ID)
	err = svc.PayReward(ctx, buyer.User.ID, rewardID, "WISE-123")
	wantCode(t, err, CodeSanctionsCheckFailed)
	exec(t, acc.pool, `UPDATE users SET residence_country = 'IR' WHERE id = $1`, referrer.User.ID)
	err = svc.PayReward(ctx, buyer.User.ID, rewardID, "WISE-123")
	wantCode(t, err, CodeSanctionsCheckFailed)
	var refusals int
	if err := acc.pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE action = 'sanctions.refused' AND entity_id = $1`,
		rewardID.String()).Scan(&refusals); err != nil || refusals != 2 {
		t.Fatalf("payout refusals audited = %d, %v", refusals, err)
	}
	t.Cleanup(func() {
		_, _ = acc.pool.Exec(context.Background(), `DELETE FROM audit_log WHERE action = 'sanctions.refused' AND entity_id = $1`, rewardID.String())
	})
	exec(t, acc.pool, `UPDATE users SET residence_country = 'US' WHERE id = $1`, referrer.User.ID)
	if err := svc.PayReward(ctx, buyer.User.ID, rewardID, "WISE-123"); err != nil {
		t.Fatal(err)
	}
	if err := svc.PayReward(ctx, buyer.User.ID, rewardID, "WISE-123"); err == nil {
		t.Fatal("paid twice")
	}
	sum, err := svc.Summary(ctx, referrer.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	if sum.PaidCents != 2000 || sum.Signups != 1 || sum.ClosedDeals != 1 || sum.Code != code {
		t.Fatalf("summary = %+v", sum)
	}
	if len(sum.Terms.Rates) == 0 || sum.Terms.Rates[0].Plan != models.PlanBasic || sum.Terms.ExampleSaleCents != referralExampleSaleCents {
		t.Fatalf("terms = %+v", sum.Terms)
	}
}

func TestReferralRefundVoidsAndFlaggedEarnsNothing(t *testing.T) {
	acc, authSvc := newTestAccount(t)
	ctx := context.Background()
	const pw = "a-long-password"
	referrer, err := authSvc.Signup(ctx, "vref-"+uuid.NewString()+"@alpha.example", pw, "Referrer")
	if err != nil {
		t.Fatal(err)
	}
	code, _ := repos.EnsureReferralCode(ctx, acc.pool, referrer.User.ID)
	// Same company domain as the referrer: flagged.
	seller, err := authSvc.SignupWith(ctx, SignupInput{
		Email: "flag-" + uuid.NewString() + "@alpha.example", Password: pw, DisplayName: "Flagged",
		AcceptCurrent: true, Referral: code,
	})
	if err != nil {
		t.Fatal(err)
	}
	var status string
	if err := acc.pool.QueryRow(ctx, `SELECT status FROM referrals WHERE referred_user_id = $1`, seller.User.ID).Scan(&status); err != nil || status != "flagged" {
		t.Fatalf("referral = %s, %v, want flagged", status, err)
	}
	buyer, _ := authSvc.Signup(ctx, "fbuyer-"+uuid.NewString()+"@gamma.example", pw, "Buyer")
	_, _ = acc.pool.Exec(ctx, `UPDATE users SET kyc_status = 'verified' WHERE id = $1`, seller.User.ID)
	dealID, cleanup := insertTestDeal(t, acc, seller.User.ID, buyer.User.ID, 100_000, 1000)
	t.Cleanup(cleanup)
	if err := pgx.BeginFunc(ctx, acc.pool, func(tx pgx.Tx) error {
		return repos.CreateRewardForDeal(ctx, tx, dealID, time.Now())
	}); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = acc.pool.QueryRow(ctx, `SELECT count(*) FROM referral_rewards WHERE deal_id = $1`, dealID).Scan(&n)
	if n != 0 {
		t.Fatal("a flagged referral earned a reward")
	}

	// An admin clears the flag: the completed deal is now rewarded.
	svc := NewReferralService(acc.pool, "https://productexit.test")
	var referralID uuid.UUID
	if err := acc.pool.QueryRow(ctx, `SELECT id FROM referrals WHERE referred_user_id = $1`, seller.User.ID).Scan(&referralID); err != nil {
		t.Fatal(err)
	}
	if err := svc.ClearFlag(ctx, buyer.User.ID, referralID); err != nil {
		t.Fatal(err)
	}
	_ = acc.pool.QueryRow(ctx, `SELECT count(*) FROM referral_rewards WHERE deal_id = $1`, dealID).Scan(&n)
	if n != 1 {
		t.Fatalf("clearing the flag should earn the reward, got %d rows", n)
	}

	// A refund voids the reward.
	if err := pgx.BeginFunc(ctx, acc.pool, func(tx pgx.Tx) error {
		return repos.VoidRewardsForDeal(ctx, tx, dealID, "deal refunded")
	}); err != nil {
		t.Fatal(err)
	}
	var rstatus string
	_ = acc.pool.QueryRow(ctx, `SELECT status FROM referral_rewards WHERE deal_id = $1`, dealID).Scan(&rstatus)
	if rstatus != "void" {
		t.Fatalf("reward after refund = %s, want void", rstatus)
	}
}

func TestReferralPerkOnFirstLiveListing(t *testing.T) {
	acc, authSvc := newTestAccount(t)
	ctx := context.Background()
	const pw = "a-long-password"
	referrer, err := authSvc.Signup(ctx, "perk-ref-"+uuid.NewString()+"@alpha.example", pw, "Referrer")
	if err != nil {
		t.Fatal(err)
	}
	code, _ := repos.EnsureReferralCode(ctx, acc.pool, referrer.User.ID)
	seller, err := authSvc.SignupWith(ctx, SignupInput{
		Email: "perk-seller-" + uuid.NewString() + "@beta.example", Password: pw, DisplayName: "Perk",
		AcceptCurrent: true, Referral: code,
	})
	if err != nil {
		t.Fatal(err)
	}
	listingID, productID := insertPublishedListing(t, acc, seller.User.ID)
	// The featured product is seeded in dev only, so make sure this database has it.
	if _, err := acc.pool.Exec(ctx, `INSERT INTO billing_products (key, name, kind, amount_cents, currency, metadata)
		VALUES ('featured_7d', 'Featured for 7 days', 'one_time', 3900, 'usd', '{"subject": "listing", "duration_days": 7}')
		ON CONFLICT (key) DO NOTHING`); err != nil {
		t.Fatal(err)
	}

	if err := pgx.BeginFunc(ctx, acc.pool, func(tx pgx.Tx) error {
		return grantReferralPerk(ctx, tx, listingID, time.Now())
	}); err != nil {
		t.Fatal(err)
	}
	var kind, source string
	var ends *time.Time
	if err := acc.pool.QueryRow(ctx, `SELECT product_key, source, ends_at FROM entitlements
		WHERE user_id = $1 AND subject_id = $2 AND source = 'referral'`, seller.User.ID, productID).Scan(&kind, &source, &ends); err != nil {
		t.Fatalf("no referral entitlement: %v", err)
	}
	if kind != "featured_7d" || ends == nil {
		t.Fatalf("perk = %s ends %v, want a featured_7d with an end", kind, ends)
	}
	// Only the first listing gets it.
	if err := pgx.BeginFunc(ctx, acc.pool, func(tx pgx.Tx) error {
		return grantReferralPerk(ctx, tx, listingID, time.Now())
	}); err != nil {
		t.Fatal(err)
	}
	var count int
	_ = acc.pool.QueryRow(ctx, `SELECT count(*) FROM entitlements WHERE user_id = $1 AND source = 'referral'`, seller.User.ID).Scan(&count)
	if count != 1 {
		t.Fatalf("perk granted %d times", count)
	}
}

// insertTestDeal creates a completed deal (listing, offer, deal) and returns its
// id with a cleanup function. Used where the real escrow path isn't needed.
func insertTestDeal(t *testing.T, acc *AccountService, seller, buyer uuid.UUID, amount int64, feeBps int) (uuid.UUID, func()) {
	t.Helper()
	ctx := context.Background()
	listingID, productID := insertPublishedListing(t, acc, seller)
	offerID, dealID := uuid.New(), uuid.New()
	if _, err := acc.pool.Exec(ctx, `INSERT INTO offers (id, listing_id, buyer_id, amount_cents, currency, status)
		VALUES ($1, $2, $3, $4, 'USD', 'accepted')`, offerID, listingID, buyer, amount); err != nil {
		t.Fatal(err)
	}
	if _, err := acc.pool.Exec(ctx, `INSERT INTO deals (id, listing_id, offer_id, buyer_id, seller_id, amount_cents,
		asking_price_cents, currency, fee_bps, inspection_days, status, completed_at)
		VALUES ($1, $2, $3, $4, $5, $6, $6, 'USD', $7, 3, 'completed', now())`,
		dealID, listingID, offerID, buyer, seller, amount, feeBps); err != nil {
		t.Fatal(err)
	}
	return dealID, func() {
		bg := context.Background()
		_, _ = acc.pool.Exec(bg, `DELETE FROM referral_rewards WHERE deal_id = $1`, dealID)
		_, _ = acc.pool.Exec(bg, `DELETE FROM deal_events WHERE deal_id = $1`, dealID)
		_, _ = acc.pool.Exec(bg, `DELETE FROM deals WHERE id = $1`, dealID)
		_, _ = acc.pool.Exec(bg, `DELETE FROM offers WHERE id = $1`, offerID)
		_ = productID
	}
}

// An admin can give one referrer a negotiated share; rewards earned after the
// change use it, the referral page shows it, and clearing it restores the default.
func TestReferralRewardOverride(t *testing.T) {
	acc, authSvc := newTestAccount(t)
	ctx := context.Background()
	const pw = "a-long-password"
	referrer, err := authSvc.Signup(ctx, "oref-"+uuid.NewString()+"@alpha.example", pw, "Referrer")
	if err != nil {
		t.Fatal(err)
	}
	admin, err := authSvc.Signup(ctx, "oadmin-"+uuid.NewString()+"@delta.example", pw, "Admin")
	if err != nil {
		t.Fatal(err)
	}
	code, err := repos.EnsureReferralCode(ctx, acc.pool, referrer.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	seller, err := authSvc.SignupWith(ctx, SignupInput{
		Email: "oseller-" + uuid.NewString() + "@beta.example", Password: pw, DisplayName: "Seller",
		AcceptCurrent: true, Referral: code,
	})
	if err != nil {
		t.Fatal(err)
	}
	buyer, err := authSvc.Signup(ctx, "obuyer-"+uuid.NewString()+"@gamma.example", pw, "Buyer")
	if err != nil {
		t.Fatal(err)
	}
	exec(t, acc.pool, `UPDATE users SET kyc_status = 'verified' WHERE id = $1`, seller.User.ID)

	adminSvc := NewAdminService(acc.pool)
	rate := 3500
	// Only admins may set it, and only within 0-100%.
	if _, err := adminSvc.SetReferralReward(ctx, buyer.User.ID, referrer.User.ID, &rate); err == nil {
		t.Fatal("a non-admin set a referral rate")
	}
	exec(t, acc.pool, `UPDATE users SET platform_role = 'admin' WHERE id = $1`, admin.User.ID)
	tooHigh := 10_001
	if _, err := adminSvc.SetReferralReward(ctx, admin.User.ID, referrer.User.ID, &tooHigh); err == nil {
		t.Fatal("accepted a share over 100%")
	}
	detail, err := adminSvc.SetReferralReward(ctx, admin.User.ID, referrer.User.ID, &rate)
	if err != nil {
		t.Fatal(err)
	}
	if detail.ReferralRewardBps == nil || *detail.ReferralRewardBps != rate || detail.ReferralDefaultBps != 2000 {
		t.Fatalf("detail = %v / %d", detail.ReferralRewardBps, detail.ReferralDefaultBps)
	}
	var audited int
	if err := acc.pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE action = 'referral.reward_rate_set' AND entity_id = $1`,
		referrer.User.ID.String()).Scan(&audited); err != nil || audited != 1 {
		t.Fatalf("audited = %d, %v", audited, err)
	}

	// 35% of a $10,000 fee on a $100,000 sale.
	dealID, cleanup := insertTestDeal(t, acc, seller.User.ID, buyer.User.ID, 100_000, 1000)
	t.Cleanup(cleanup)
	if err := pgx.BeginFunc(ctx, acc.pool, func(tx pgx.Tx) error {
		return repos.CreateRewardForDeal(ctx, tx, dealID, time.Now())
	}); err != nil {
		t.Fatal(err)
	}
	var amount int64
	if err := acc.pool.QueryRow(ctx, `SELECT amount_cents FROM referral_rewards WHERE deal_id = $1`, dealID).Scan(&amount); err != nil {
		t.Fatal(err)
	}
	if amount != 3500 {
		t.Fatalf("reward = %d, want 3500", amount)
	}
	svc := NewReferralService(acc.pool, "https://productexit.test")
	sum, err := svc.Summary(ctx, referrer.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Terms.RewardBps != rate || sum.Terms.Rates[0].ExampleRewardCents != referralRate(models.PlanBasic, sum.Terms.Rates[0].FeeBps, rate).ExampleRewardCents {
		t.Fatalf("terms = %+v", sum.Terms)
	}

	// Clearing it puts them back on the platform rate; the earned reward stays.
	detail, err = adminSvc.SetReferralReward(ctx, admin.User.ID, referrer.User.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if detail.ReferralRewardBps != nil {
		t.Fatalf("override still set: %d", *detail.ReferralRewardBps)
	}
	if sum, err = svc.Summary(ctx, referrer.User.ID); err != nil || sum.Terms.RewardBps != 2000 {
		t.Fatalf("terms after clearing = %d, %v", sum.Terms.RewardBps, err)
	}
	if err := acc.pool.QueryRow(ctx, `SELECT amount_cents FROM referral_rewards WHERE deal_id = $1`, dealID).Scan(&amount); err != nil || amount != 3500 {
		t.Fatalf("earned reward changed: %d, %v", amount, err)
	}
}
