package service

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

func (s *AccountService) testUserState(t *testing.T, id uuid.UUID) (deleted, scheduled bool) {
	t.Helper()
	if err := s.pool.QueryRow(context.Background(), `SELECT deleted_at IS NOT NULL, deletion_scheduled_for IS NOT NULL FROM users WHERE id = $1`, id).
		Scan(&deleted, &scheduled); err != nil {
		t.Fatal(err)
	}
	return deleted, scheduled
}

func listingStatus(t *testing.T, s *AccountService, id uuid.UUID) string {
	t.Helper()
	var st string
	if err := s.pool.QueryRow(context.Background(), `SELECT COALESCE((SELECT status FROM listings WHERE id = $1), 'gone')`, id).Scan(&st); err != nil {
		t.Fatal(err)
	}
	return st
}

// Asking to delete the account pulls its listing out of review, so staff can't
// publish it during the grace period and the purge isn't blocked by it.
func TestDeletionWithdrawsListingInReview(t *testing.T) {
	acc, authSvc := newTestAccount(t)
	ctx := context.Background()
	const pw = "a-long-password"
	setSetting(t, acc.pool, "listing_review_mode", `"all"`)
	sess, err := authSvc.Signup(ctx, "del-review-"+uuid.NewString()+"@example.com", pw, "Seller")
	if err != nil {
		t.Fatal(err)
	}
	seller := sess.User.ID
	cleanupUsers(t, acc.pool, seller)
	exec(t, acc.pool, `UPDATE users SET email_verified_at = now() WHERE id = $1`, seller)
	p, err := NewStudioService(acc.pool).Publish(ctx, seller, readyDraft(t, acc.pool, seller, "Delreview").ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.Listing.Status != models.ListingPendingReview {
		t.Fatalf("listing = %s", p.Listing.Status)
	}
	if _, err := acc.RequestDeletion(ctx, seller, pw, "DELETE"); err != nil {
		t.Fatal(err)
	}
	if st := listingStatus(t, acc, p.Listing.ID); st != models.ListingDraft {
		t.Fatalf("listing after the request = %s, want draft", st)
	}
	admin := newStaff(t, acc.pool, models.RoleAdmin)
	wantCode(t, NewAdminService(acc.pool).ApproveListing(ctx, admin, p.Listing.ID), "CONFLICT")

	exec(t, acc.pool, `UPDATE users SET deletion_scheduled_for = now() - interval '1 minute' WHERE id = $1`, seller)
	acc.purgeDue(ctx)
	if deleted, _ := acc.testUserState(t, seller); !deleted {
		t.Fatal("the account was not deleted")
	}
	if st := listingStatus(t, acc, p.Listing.ID); st != "gone" {
		t.Fatalf("listing after the purge = %s, want gone", st)
	}
}

// A listing that reached the review queue during the grace period (a payment
// that arrived late) is withdrawn by the purge too.
func TestPurgeWithdrawsListingInReview(t *testing.T) {
	acc, _ := newTestAccount(t)
	ctx := context.Background()
	seller := newUser(t, acc.pool, "Seller")
	cleanupUsers(t, acc.pool, seller)
	listingID := publishedListing(t, acc.pool, seller, models.ListingPendingReview)
	exec(t, acc.pool, `UPDATE users SET deletion_scheduled_for = now() - interval '1 minute' WHERE id = $1`, seller)
	acc.purgeDue(ctx)
	if deleted, _ := acc.testUserState(t, seller); !deleted {
		t.Fatal("the account was not deleted")
	}
	if st := listingStatus(t, acc, listingID); st != "gone" {
		t.Fatalf("listing after the purge = %s, want gone", st)
	}
}

// Staff can't publish a listing whose owner is deleted, leaving or suspended.
func TestApproveListingRefusedWithoutActiveSeller(t *testing.T) {
	acc, _ := newTestAccount(t)
	ctx := context.Background()
	admin := newStaff(t, acc.pool, models.RoleAdmin)
	svc := NewAdminService(acc.pool)
	for _, c := range []struct{ set, want string }{
		{`deleted_at = now()`, "deleted"},
		{`deletion_scheduled_for = now() + interval '10 days'`, "scheduled for deletion"},
		{`suspended_at = now()`, "suspended"},
	} {
		seller := newUser(t, acc.pool, "Seller")
		cleanupUsers(t, acc.pool, seller)
		listingID := publishedListing(t, acc.pool, seller, models.ListingPendingReview)
		exec(t, acc.pool, `UPDATE users SET `+c.set+` WHERE id = $1`, seller)
		err := svc.ApproveListing(ctx, admin, listingID)
		wantCode(t, err, "CONFLICT")
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("message %q doesn't say %q", err, c.want)
		}
		if st := listingStatus(t, acc, listingID); st != models.ListingPendingReview {
			t.Errorf("%s: listing = %s", c.want, st)
		}
		// An owner whose session outlived the change can't publish either.
		exec(t, acc.pool, `UPDATE listings SET status = 'draft' WHERE id = $1`, listingID)
		wantCode(t, listingWentLive(ctx, acc.pool, listingID), "CONFLICT")
	}
	// Reinstated, it can be approved.
	seller := newUser(t, acc.pool, "Seller")
	cleanupUsers(t, acc.pool, seller)
	if err := svc.ApproveListing(ctx, admin, publishedListing(t, acc.pool, seller, models.ListingPendingReview)); err != nil {
		t.Fatal(err)
	}
}

// A counter-offer the seller left open on an ended auction closes with the account.
func TestDeletionClosesOpenCounterOffers(t *testing.T) {
	acc, authSvc := newTestAccount(t)
	ctx := context.Background()
	const pw = "a-long-password"
	sess, err := authSvc.Signup(ctx, "del-counter-"+uuid.NewString()+"@example.com", pw, "Seller")
	if err != nil {
		t.Fatal(err)
	}
	buyer := newUser(t, acc.pool, "Buyer")
	cleanupUsers(t, acc.pool, sess.User.ID, buyer)
	listingID := publishedListing(t, acc.pool, sess.User.ID, models.ListingEnded)
	offer := uuid.New()
	exec(t, acc.pool, `INSERT INTO offers (id, thread_id, listing_id, buyer_id, amount_cents, currency, status, proposed_by)
		VALUES ($1, $1, $2, $3, 100, 'USD', 'pending', 'seller')`, offer, listingID, buyer)
	if _, err := acc.RequestDeletion(ctx, sess.User.ID, pw, "DELETE"); err != nil {
		t.Fatal(err)
	}
	var status string
	var notified bool
	if err := acc.pool.QueryRow(ctx, `SELECT status, EXISTS (SELECT 1 FROM notifications WHERE user_id = $2) FROM offers WHERE id = $1`, offer, buyer).
		Scan(&status, &notified); err != nil {
		t.Fatal(err)
	}
	if status != models.OfferDeclined || !notified {
		t.Fatalf("counter-offer = %s, buyer notified %v", status, notified)
	}
}

// A draft that was once on the market (removed, then restored) still has the
// buyers' offers. It stays with them, and the account is deleted around it.
func TestPurgeKeepsDraftsWithOffers(t *testing.T) {
	acc, _ := newTestAccount(t)
	ctx := context.Background()
	seller, buyer := newUser(t, acc.pool, "Seller"), newUser(t, acc.pool, "Buyer")
	cleanupUsers(t, acc.pool, seller, buyer)
	listingID := publishedListing(t, acc.pool, seller, models.ListingDraft)
	exec(t, acc.pool, `INSERT INTO offers (listing_id, buyer_id, amount_cents, currency, status) VALUES ($1, $2, 100, 'USD', 'declined')`, listingID, buyer)
	exec(t, acc.pool, `UPDATE users SET deletion_scheduled_for = now() - interval '1 minute' WHERE id = $1`, seller)
	acc.purgeDue(ctx)
	if deleted, _ := acc.testUserState(t, seller); !deleted {
		t.Fatal("the account was not deleted")
	}
	if st := listingStatus(t, acc, listingID); st != models.ListingDraft {
		t.Fatalf("listing = %s, want it kept as a draft", st)
	}
}

// One account that can't be deleted doesn't hold up the ones behind it.
func TestPurgeSkipsAccountThatFails(t *testing.T) {
	acc, _ := newTestAccount(t)
	ctx := context.Background()
	bad, good := newUser(t, acc.pool, "Bad"), newUser(t, acc.pool, "Good")
	// Its placeholder address is taken, so it can't be anonymised.
	blocker := newUser(t, acc.pool, "Blocker")
	exec(t, acc.pool, `UPDATE users SET email = $2 WHERE id = $1`, blocker, "deleted+"+bad.String()+"@productexit.invalid")
	// The failing account is the oldest due one.
	exec(t, acc.pool, `UPDATE users SET deletion_scheduled_for = now() - interval '100 years' WHERE id = $1`, bad)
	exec(t, acc.pool, `UPDATE users SET deletion_scheduled_for = now() - interval '1 minute' WHERE id = $1`, good)
	t.Cleanup(func() { _, _ = acc.pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []uuid.UUID{bad, blocker}) })

	acc.purgeDue(ctx)

	if deleted, scheduled := acc.testUserState(t, bad); deleted || !scheduled {
		t.Errorf("failing account: deleted=%v scheduled=%v, want it left for the next pass", deleted, scheduled)
	}
	if deleted, _ := acc.testUserState(t, good); !deleted {
		t.Error("the account behind the failing one was not deleted")
	}
}
