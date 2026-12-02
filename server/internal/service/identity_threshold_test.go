package service

import (
	"context"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// setIdentityThresholdForTest overwrites the shared platform setting and restores it on cleanup.
func setIdentityThresholdForTest(t *testing.T, pool *pgxpool.Pool, cents int64) {
	t.Helper()
	ctx := context.Background()
	var prev []byte
	hadPrev := true
	if err := pool.QueryRow(ctx, `SELECT value FROM platform_settings WHERE key = 'identity_required_amount_cents'`).Scan(&prev); err != nil {
		hadPrev = false
	}
	t.Cleanup(func() {
		if hadPrev {
			_, _ = pool.Exec(context.Background(), `UPDATE platform_settings SET value = $1 WHERE key = 'identity_required_amount_cents'`, prev)
		} else {
			_, _ = pool.Exec(context.Background(), `DELETE FROM platform_settings WHERE key = 'identity_required_amount_cents'`)
		}
	})
	if _, err := pool.Exec(ctx, `INSERT INTO platform_settings (key, value) VALUES ('identity_required_amount_cents', to_jsonb($1::bigint))
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, cents); err != nil {
		t.Fatal(err)
	}
}

func TestIdentityThresholdGatesBidsAndOffers(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()

	// Offers on a fixed-price listing.
	n := newNegotiation(t, "Identity gate")
	unverified, verified := n.buyer, n.other
	exec(t, pool, `UPDATE users SET kyc_status = 'unverified' WHERE id = $1`, unverified) // newNegotiation verifies both
	if _, err := pool.Exec(ctx, `UPDATE users SET kyc_status = 'verified' WHERE id = $1`, verified); err != nil {
		t.Fatal(err)
	}

	const amount = 4_000_000
	setIdentityThresholdForTest(t, pool, amount)

	// At the threshold: refused for the unverified buyer, allowed for the verified one.
	_, err := n.offers.MakeOffer(ctx, unverified, n.listing, MakeOfferInput{AmountCents: amount})
	wantAPICode(t, err, "IDENTITY_REQUIRED")
	if _, err := n.offers.MakeOffer(ctx, verified, n.listing, MakeOfferInput{AmountCents: amount}); err != nil {
		t.Fatalf("verified buyer at the threshold: %v", err)
	}

	// Just below the threshold the unverified buyer is fine.
	setIdentityThresholdForTest(t, pool, amount+1)
	if _, err := n.offers.MakeOffer(ctx, unverified, n.listing, MakeOfferInput{AmountCents: amount}); err != nil {
		t.Fatalf("unverified buyer below the threshold: %v", err)
	}
}

func TestIdentityThresholdZeroDisablesAndGatesBids(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	auctions := NewAuctionService(pool, slog.New(slog.DiscardHandler))
	seller, alice, bob := newUser(t, pool, "Seller"), newUser(t, pool, "Alice"), newUser(t, pool, "Bob")
	cleanupUsers(t, pool, seller, alice, bob)
	if _, err := pool.Exec(ctx, `UPDATE users SET kyc_status = 'verified' WHERE id = $1`, bob); err != nil {
		t.Fatal(err)
	}
	p := publishAuction(t, pool, seller, 100_000, 500_000)
	listingID := p.Listing.ID

	setIdentityThresholdForTest(t, pool, 100_000)
	wantAPICode(t, auctions.PlaceBid(ctx, alice, listingID, 100_000), "IDENTITY_REQUIRED")
	if err := auctions.PlaceBid(ctx, bob, listingID, 100_000); err != nil {
		t.Fatalf("verified bidder: %v", err)
	}

	// 0 turns the check off.
	setIdentityThresholdForTest(t, pool, 0)
	if err := auctions.PlaceBid(ctx, alice, listingID, 110_000); err != nil {
		t.Fatalf("threshold 0 must disable the check: %v", err)
	}
}

func TestAdminSetIdentityThreshold(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	admin, user := newUser(t, pool, "Admin"), newUser(t, pool, "User")
	cleanupUsers(t, pool, admin, user)
	if _, err := pool.Exec(ctx, `UPDATE users SET platform_role = 'admin' WHERE id = $1`, admin); err != nil {
		t.Fatal(err)
	}
	setIdentityThresholdForTest(t, pool, DefaultIdentityRequiredAmountCents)
	svc := NewAdminService(pool)

	_, err := svc.SetIdentityThreshold(ctx, user, 5)
	wantAPICode(t, err, "FORBIDDEN")
	_, err = svc.SetIdentityThreshold(ctx, admin, -1)
	wantAPICode(t, err, "VALIDATION_FAILED")
	_, err = svc.SetIdentityThreshold(ctx, admin, MaxIdentityRequiredAmountCents+1)
	wantAPICode(t, err, "VALIDATION_FAILED")

	out, err := svc.SetIdentityThreshold(ctx, admin, 2_500_000)
	if err != nil || out.AmountCents != 2_500_000 {
		t.Fatalf("set: %+v %v", out, err)
	}
	got, err := svc.IdentityThreshold(ctx, admin)
	if err != nil || got.AmountCents != 2_500_000 {
		t.Fatalf("get: %+v %v", got, err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE actor_id = $1 AND action = 'settings.identity_threshold_changed'`, admin).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit rows = %d, %v", n, err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM audit_log WHERE actor_id = $1`, admin) })
}
