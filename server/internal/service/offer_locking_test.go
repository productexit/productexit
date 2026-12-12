package service

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// twoOffers is a listing with two buyers' pending offers. A seller's counter is
// the pending row of b's negotiation when countered is set.
type twoOffers struct {
	seller, a, b, listing uuid.UUID
	offerA, offerB        uuid.UUID
}

func newTwoOffers(t *testing.T, pool *pgxpool.Pool, countered bool) twoOffers {
	t.Helper()
	ctx := context.Background()
	offers := NewOfferService(pool)
	o := twoOffers{seller: newUser(t, pool, "Seller"), a: newUser(t, pool, "A"), b: newUser(t, pool, "B")}
	cleanupUsers(t, pool, o.seller, o.a, o.b)
	o.listing = publishedListing(t, pool, o.seller, "published")
	ra, err := offers.MakeOffer(ctx, o.a, o.listing, MakeOfferInput{AmountCents: 250_000})
	if err != nil {
		t.Fatal(err)
	}
	rb, err := offers.MakeOffer(ctx, o.b, o.listing, MakeOfferInput{AmountCents: 260_000})
	if err != nil {
		t.Fatal(err)
	}
	if countered {
		if rb, err = offers.Counter(ctx, o.seller, rb.ID, CounterInput{AmountCents: 270_000}); err != nil {
			t.Fatal(err)
		}
	}
	o.offerA, o.offerB = ra.ID, rb.ID
	return o
}

// Accepting one offer declines the others, so it must not deadlock with a
// decision on one of them: both lock the listing first.
func TestAcceptDoesNotDeadlockWithOtherOfferDecisions(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	offers, admin := NewOfferService(pool), NewAdminService(pool)
	adminID := newStaff(t, pool, models.RoleAdmin)
	for _, c := range []struct {
		name      string
		countered bool
		other     func(o twoOffers) error
	}{
		{"withdraw", false, func(o twoOffers) error { return offers.Withdraw(ctx, o.b, o.offerB) }},
		{"decline", false, func(o twoOffers) error { return offers.Decline(ctx, o.seller, o.offerB) }},
		{"counter", false, func(o twoOffers) error {
			_, err := offers.Counter(ctx, o.seller, o.offerB, CounterInput{AmountCents: 300_000})
			return err
		}},
		{"buyer declines counter", true, func(o twoOffers) error { return offers.Decline(ctx, o.b, o.offerB) }},
		{"expire", false, func(o twoOffers) error {
			_, err := offers.ExpireDue(ctx)
			return err
		}},
		{"suspend the other buyer", false, func(o twoOffers) error {
			_, err := admin.Suspend(ctx, adminID, o.b, "Fraud")
			return err
		}},
		{"suspend the seller", false, func(o twoOffers) error {
			_, err := admin.Suspend(ctx, adminID, o.seller, "Fraud")
			return err
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			for round := range 12 {
				o := newTwoOffers(t, pool, c.countered)
				if c.name == "expire" {
					exec(t, pool, `UPDATE offers SET expires_at = now() - interval '1 minute' WHERE id = $1`, o.offerB)
				}
				var wg sync.WaitGroup
				var acceptErr, otherErr error
				wg.Add(2)
				go func() {
					defer wg.Done()
					_, acceptErr = offers.Accept(ctx, o.seller, o.offerA, AcceptOfferInput{Signing: esigned("Seller")})
				}()
				go func() {
					defer wg.Done()
					time.Sleep(time.Duration(round%6) * time.Millisecond)
					otherErr = c.other(o)
				}()
				wg.Wait()
				// Whoever loses gets a clear refusal, never a database error.
				var refused *apierr.Error
				if acceptErr != nil && !errors.As(acceptErr, &refused) {
					t.Fatalf("round %d: accept: %v", round, acceptErr)
				}
				if otherErr != nil && !errors.As(otherErr, &refused) {
					t.Fatalf("round %d: %s: %v", round, c.name, otherErr)
				}
			}
		})
	}
}

// Nothing may hold an offer while it waits for the listing: with the listing
// locked elsewhere, every decision on an offer waits without locking the offer.
func TestOfferDecisionsLockTheListingFirst(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	offers := NewOfferService(pool)
	for name, decide := range map[string]func(o twoOffers) error{
		"withdraw": func(o twoOffers) error { return offers.Withdraw(ctx, o.b, o.offerB) },
		"decline":  func(o twoOffers) error { return offers.Decline(ctx, o.seller, o.offerB) },
		"expire": func(o twoOffers) error {
			_, err := offers.ExpireDue(ctx)
			return err
		},
		"pause": func(o twoOffers) error {
			return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
				_, err := repos.PauseOtherOffers(ctx, tx, o.listing)
				return err
			})
		},
	} {
		t.Run(name, func(t *testing.T) {
			o := newTwoOffers(t, pool, false)
			if name == "expire" {
				exec(t, pool, `UPDATE offers SET expires_at = now() - interval '1 minute' WHERE id = $1`, o.offerB)
			}
			done := make(chan error, 1)
			err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, `SELECT 1 FROM listings WHERE id = $1 FOR UPDATE`, o.listing); err != nil {
					return err
				}
				go func() { done <- decide(o) }()
				time.Sleep(50 * time.Millisecond)
				_, err := tx.Exec(ctx, `SELECT 1 FROM offers WHERE listing_id = $1 FOR UPDATE NOWAIT`, o.listing)
				return err
			})
			if err != nil {
				t.Fatalf("an offer was locked before its listing: %v", err)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}

// One offer that can't expire is reported and retried; the ones behind it still expire.
func TestExpireDueSkipsABadRow(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	o := newTwoOffers(t, pool, false)
	// The first one due fails: a trigger refuses the update.
	exec(t, pool, `UPDATE offers SET expires_at = now() - interval '2 hours' WHERE id = $1`, o.offerA)
	exec(t, pool, `UPDATE offers SET expires_at = now() - interval '1 hour' WHERE id = $1`, o.offerB)
	exec(t, pool, `CREATE OR REPLACE FUNCTION test_refuse_expiry() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'bad row'; END $$`)
	exec(t, pool, `DROP TRIGGER IF EXISTS test_refuse_expiry ON offers`)
	exec(t, pool, `CREATE TRIGGER test_refuse_expiry BEFORE UPDATE ON offers FOR EACH ROW
		WHEN (OLD.id = '`+o.offerA.String()+`' AND NEW.status = 'expired') EXECUTE FUNCTION test_refuse_expiry()`)
	t.Cleanup(func() {
		exec(t, pool, `DROP TRIGGER IF EXISTS test_refuse_expiry ON offers`)
		exec(t, pool, `DROP FUNCTION IF EXISTS test_refuse_expiry()`)
	})
	n, err := NewOfferService(pool).ExpireDue(ctx)
	if err == nil || n < 1 {
		t.Fatalf("expired %d, err %v: want the good one expired and the bad one reported", n, err)
	}
	var a, b string
	_ = pool.QueryRow(ctx, `SELECT (SELECT status FROM offers WHERE id = $1), (SELECT status FROM offers WHERE id = $2)`, o.offerA, o.offerB).Scan(&a, &b)
	if a != models.OfferPending || b != models.OfferExpired {
		t.Fatalf("bad row = %s, row behind it = %s", a, b)
	}
}
