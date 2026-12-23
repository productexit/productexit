package service

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/integrations"
	"github.com/productexit/productexit/server/internal/mailer"
	"github.com/productexit/productexit/server/internal/mailer/mailertest"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/storage"
)

// noticeCurrencies are a listing currency and how notices write amounts in it.
// The USD prefix is what every notice has always shown.
var noticeCurrencies = []struct{ code, prefix string }{
	{"USD", "$"}, {"EUR", "EUR "}, {"CAD", "CAD "}, {"AUD", "AUD "},
}

// useTestRates stores 1 EUR = 1.08 USD = 1.50 CAD = 1.65 AUD for the test.
func useTestRates(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := newFXTestPool(t)
	exec(t, pool, `INSERT INTO fx_rates (base, quote, rate_numeric, as_of) VALUES
		('EUR', 'USD', 1.08, current_date), ('EUR', 'CAD', 1.5, current_date), ('EUR', 'AUD', 1.65, current_date)`)
	return pool
}

// setCurrency prices a listing (and so its offers, bids and deals) in code.
func setCurrency(t *testing.T, pool *pgxpool.Pool, listing uuid.UUID, code string) {
	t.Helper()
	exec(t, pool, `UPDATE listings SET currency = $2 WHERE id = $1`, listing, code)
}

// notices returns everything a user was told about one event: the bell title
// and body, then the email's values.
func notices(t *testing.T, pool *pgxpool.Pool, user uuid.UUID, key string) string {
	t.Helper()
	var out string
	if err := pool.QueryRow(context.Background(), `
		SELECT COALESCE((SELECT string_agg(title || ' | ' || body, ' || ' ORDER BY created_at) FROM notifications WHERE user_id = $1 AND kind = $2), '')
		    || ' || ' || COALESCE((SELECT string_agg(data::text, ' || ' ORDER BY created_at) FROM email_outbox WHERE user_id = $1 AND template_key = $2), '')`,
		user, key).Scan(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

// wantNotice checks that a notice has every fragment, and no dollar sign when
// the amount isn't in US dollars.
func wantNotice(t *testing.T, pool *pgxpool.Pool, user uuid.UUID, key, code string, fragments ...string) {
	t.Helper()
	got := notices(t, pool, user, key)
	for _, f := range fragments {
		if !strings.Contains(got, f) {
			t.Errorf("%s %s notice lacks %q: %s", code, key, f, got)
		}
	}
	if code != "USD" && strings.Contains(got, "$") {
		t.Errorf("%s %s notice shows dollars: %s", code, key, got)
	}
}

func clearNotices(t *testing.T, pool *pgxpool.Pool, users ...uuid.UUID) {
	t.Helper()
	exec(t, pool, `DELETE FROM email_outbox WHERE user_id = ANY($1)`, users)
	exec(t, pool, `DELETE FROM notifications WHERE user_id = ANY($1)`, users)
}

func TestOfferNoticesUseTheListingCurrency(t *testing.T) {
	useTestRates(t)
	for _, c := range noticeCurrencies {
		t.Run(c.code, func(t *testing.T) {
			n := newNegotiation(t, "Currency offers")
			pool, ctx := n.offers.pool, context.Background()
			setCurrency(t, pool, n.listing, c.code)
			offer := func(who uuid.UUID, cents int64) uuid.UUID {
				t.Helper()
				ref, err := n.offers.MakeOffer(ctx, who, n.listing, MakeOfferInput{AmountCents: cents})
				if err != nil {
					t.Fatal(err)
				}
				return ref.ID
			}

			// Received, withdrawn, declined.
			id := offer(n.buyer, 250_000)
			wantNotice(t, pool, n.seller, "offer_received", c.code, "Buyer offered "+c.prefix+"2,500 ", `"Amount": "`+c.prefix+`2,500"`)
			if err := n.offers.Withdraw(ctx, n.buyer, id); err != nil {
				t.Fatal(err)
			}
			wantNotice(t, pool, n.seller, "offer_withdrawn", c.code, "withdrew an offer of "+c.prefix+"2,500 ", `"Amount": "`+c.prefix+`2,500"`)
			if err := n.offers.Decline(ctx, n.seller, offer(n.buyer, 6_450)); err != nil {
				t.Fatal(err)
			}
			wantNotice(t, pool, n.buyer, "offer_declined", c.code, "Your offer of "+c.prefix+"64.50 was declined", `"Amount": "`+c.prefix+`64.50"`)
			clearNotices(t, pool, n.seller, n.buyer, n.other)

			// Countered both ways, declined, then expired.
			counter := func(who, offerID uuid.UUID, cents int64) uuid.UUID {
				t.Helper()
				ref, err := n.offers.Counter(ctx, who, offerID, CounterInput{AmountCents: cents})
				if err != nil {
					t.Fatal(err)
				}
				return ref.ID
			}
			id = counter(n.seller, offer(n.buyer, 250_000), 300_000)
			wantNotice(t, pool, n.buyer, "offer_countered", c.code, "The seller countered with "+c.prefix+"3,000 ", `"Amount": "`+c.prefix+`3,000"`)
			if err := n.offers.Decline(ctx, n.buyer, id); err != nil {
				t.Fatal(err)
			}
			wantNotice(t, pool, n.seller, "counter_declined", c.code, "declined your counter-offer of "+c.prefix+"3,000 ")
			id = offer(n.buyer, 270_000)
			exec(t, pool, `UPDATE offers SET expires_at = now() - interval '1 minute' WHERE id = $1`, id)
			if _, err := n.offers.ExpireDue(ctx); err != nil {
				t.Fatal(err)
			}
			for _, who := range []uuid.UUID{n.buyer, n.seller} {
				wantNotice(t, pool, who, "offer_expired", c.code, "The "+c.prefix+"2,700 offer expired", `"Amount": "`+c.prefix+`2,700"`)
			}
			clearNotices(t, pool, n.seller, n.buyer, n.other)

			// Accepted: the winner hears the price, the other buyer their own.
			offer(n.other, 240_000)
			id = counter(n.seller, offer(n.buyer, 250_000), 280_000)
			dealID, err := n.offers.Accept(ctx, n.buyer, id, AcceptOfferInput{})
			if err != nil {
				t.Fatal(err)
			}
			wantNotice(t, pool, n.seller, "counter_accepted", c.code, "accepted your counter-offer of "+c.prefix+"2,800 ")
			wantNotice(t, pool, n.other, "offer_declined", c.code, "Your offer of "+c.prefix+"2,400 was declined")

			// Deal notices carry the deal's price.
			if err := notifyDeal(ctx, pool, dealID, dealNote{key: "deal_refunded", to: []string{"buyer", "seller"}, title: "{Listing} refunded"}); err != nil {
				t.Fatal(err)
			}
			for _, who := range []uuid.UUID{n.buyer, n.seller} {
				wantNotice(t, pool, who, "deal_refunded", c.code, `"Amount": "`+c.prefix+`2,800"`)
			}
		})
	}
}

// An accepted offer names its price, and a buyer whose offer is paused by a
// letter of intent is told their own amount, both in the listing's currency.
func TestAcceptedAndPausedOfferNoticesUseTheListingCurrency(t *testing.T) {
	useTestRates(t)
	for _, c := range noticeCurrencies {
		t.Run(c.code, func(t *testing.T) {
			n := newNegotiation(t, "Currency LOI")
			pool, ctx := n.offers.pool, context.Background()
			setCurrency(t, pool, n.listing, c.code)
			exec(t, pool, `UPDATE listings SET use_loi = true WHERE id = $1`, n.listing)
			ref, err := n.offers.MakeOffer(ctx, n.buyer, n.listing, MakeOfferInput{AmountCents: 250_000})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := n.offers.MakeOffer(ctx, n.other, n.listing, MakeOfferInput{AmountCents: 240_000}); err != nil {
				t.Fatal(err)
			}
			dealID, err := n.offers.Accept(ctx, n.seller, ref.ID, AcceptOfferInput{})
			if err != nil {
				t.Fatal(err)
			}
			wantNotice(t, pool, n.buyer, "loi_opened", c.code, "accepted your offer of "+c.prefix+"2,500 ", `"Amount": "`+c.prefix+`2,500"`)
			exec(t, pool, `UPDATE deals SET governing_law = 'Delaware' WHERE id = $1`, dealID)
			for _, who := range []uuid.UUID{n.buyer, n.seller} {
				if _, err := n.deals.SignLOI(ctx, who, dealID, shownLOI(t, pool, who, dealID, esigned("Party Name"))); err != nil {
					t.Fatal(err)
				}
			}
			wantNotice(t, pool, n.other, "offer_paused", c.code, `"Amount": "`+c.prefix+`2,400"`)
		})
	}
}

func TestAuctionNoticesUseTheListingCurrency(t *testing.T) {
	useTestRates(t)
	for _, c := range noticeCurrencies {
		t.Run(c.code, func(t *testing.T) {
			pool, ctx := newTestPool(t), context.Background()
			auctions, admin := NewAuctionService(pool, slog.New(slog.DiscardHandler)), NewAdminService(pool)
			adminID := newStaff(t, pool, models.RoleAdmin)
			seller, alice, bob := newUser(t, pool, "Seller"), newUser(t, pool, "Alice"), newUser(t, pool, "Bob")
			cleanupUsers(t, pool, seller, alice, bob)
			t.Cleanup(func() { clearNotices(t, pool, seller, alice, bob) })
			auction := func() uuid.UUID {
				t.Helper()
				p := publishAuction(t, pool, seller, 100_000, 120_000)
				setCurrency(t, pool, p.Listing.ID, c.code)
				// A domain belongs to one product, and the next auction uses the same one.
				exec(t, pool, `UPDATE product_sources SET external_ref = product_id::text WHERE product_id = $1 AND kind = 'domain'`, p.ID)
				return p.Listing.ID
			}
			bid := func(who, listing uuid.UUID, cents int64) {
				t.Helper()
				if err := auctions.PlaceBid(ctx, who, listing, cents); err != nil {
					t.Fatal(err)
				}
			}
			due := func(listing uuid.UUID) {
				t.Helper()
				exec(t, pool, `UPDATE listings SET ends_at = now() - interval '1 minute' WHERE id = $1`, listing)
				if closeOwnAuction(t, pool, listing) != 1 {
					t.Fatal("the auction did not close")
				}
			}

			// Too low, received, outbid, sold.
			sold := auction()
			if err := auctions.PlaceBid(ctx, alice, sold, 50_000); err == nil || !strings.Contains(err.Error(), "Bids must be at least "+c.prefix+"1,000.") {
				t.Errorf("low bid: %v", err)
			}
			bid(alice, sold, 110_000)
			bid(bob, sold, 150_000)
			wantNotice(t, pool, seller, "bid_received", c.code, "New bid of "+c.prefix+"1,100 ", "New bid of "+c.prefix+"1,500 ", `"Amount": "`+c.prefix+`1,500"`)
			wantNotice(t, pool, alice, "outbid", c.code, "The new highest bid is "+c.prefix+"1,500.",
				`"NewBid": "`+c.prefix+`1,500"`, `"YourBid": "`+c.prefix+`1,100"`)
			due(sold)
			wantNotice(t, pool, bob, "auction_won", c.code, "with a bid of "+c.prefix+"1,500 ", `"Amount": "`+c.prefix+`1,500"`)
			wantNotice(t, pool, seller, "auction_ended_seller", c.code, "Your auction sold for "+c.prefix+"1,500 ", `"Amount": "`+c.prefix+`1,500"`)

			// Ended below the minimum price.
			unsold := auction()
			bid(alice, unsold, 110_000)
			due(unsold)
			wantNotice(t, pool, seller, "auction_reserve_not_met", c.code, "The highest bid was "+c.prefix+"1,100.")

			// A suspended bidder's bids are cancelled, then the auction is.
			live := auction()
			bid(alice, live, 110_000)
			bid(bob, live, 120_000)
			if _, err := repos.VoidBidderBids(ctx, pool, live, bob, repos.BidVoidBidderSuspended); err != nil {
				t.Fatal(err)
			}
			if err := notifyBidsVoided(ctx, pool, live); err != nil {
				t.Fatal(err)
			}
			wantNotice(t, pool, seller, "bids_voided", c.code, "The highest bid is now "+c.prefix+"1,100.")
			if err := admin.RemoveListing(ctx, adminID, live, RemoveListingInput{Reason: "Policy"}); err != nil {
				t.Fatal(err)
			}
			wantNotice(t, pool, alice, "auction_cancelled", c.code, "Your bid of "+c.prefix+"1,100 no longer stands.", `"YourBid": "`+c.prefix+`1,100"`)
		})
	}
}

func TestSavedSearchAlertUsesTheListingCurrency(t *testing.T) {
	useTestRates(t)
	for _, c := range noticeCurrencies {
		t.Run(c.code, func(t *testing.T) {
			w := newWatch(t)
			pool, ctx := w.pool, context.Background()
			seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
			cleanupUsers(t, pool, seller, buyer)
			t.Cleanup(func() { clearNotices(t, pool, seller, buyer) })
			makeMember(t, pool, buyer)
			if _, err := w.SaveSearch(ctx, buyer, SaveSearchInput{Name: "All", AlertFrequency: "instant", Query: json.RawMessage(`{}`)}); err != nil {
				t.Fatal(err)
			}
			listing := publishedListing(t, pool, seller, "published")
			setCurrency(t, pool, listing, c.code)
			exec(t, pool, `INSERT INTO product_metrics (product_id, period, mrr_cents, source)
				SELECT product_id, date_trunc('month', now())::date, 123400, 'self_reported' FROM listings WHERE id = $1`, listing)
			if err := matchSavedSearches(ctx, pool, listing); err != nil {
				t.Fatal(err)
			}
			wantNotice(t, pool, buyer, "saved_search_match", c.code,
				c.prefix+"10,000 · MRR "+c.prefix+"1,234", `"Price": "`+c.prefix+`10,000"`)
		})
	}
}

// Instalment reminders and earnout results are emailed directly, with cents.
func TestInstallmentAndEarnoutEmailsUseTheDealCurrency(t *testing.T) {
	for _, c := range noticeCurrencies {
		t.Run(c.code, func(t *testing.T) {
			acc, authSvc := newTestAccount(t)
			pool, ctx := acc.pool, context.Background()
			store, err := integrations.NewStore(pool, "0123456789abcdef0123456789abcdef", false)
			if err != nil {
				t.Fatal(err)
			}
			smtp := mailertest.Start(t)
			t.Setenv("SMTP_HOST", smtp.Host)
			t.Setenv("SMTP_PORT", smtp.Port)
			t.Setenv("EMAIL_FROM", "Product Exit <no-reply@example.com>")
			authSvc.WithMailer(mailer.New(store), "https://app.example/")

			seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
			cleanupUsers(t, pool, seller, buyer)
			dealID := dealAwaitingFunding(t, pool, seller, buyer, 900_000, c.code)
			t.Cleanup(func() { exec(t, pool, `DELETE FROM deal_fee_receivables WHERE deal_id = $1`, dealID) })
			svc := NewDealStructuresService(pool, authSvc).WithDataRoom(NewDataRoomService(pool, storage.NewLocal(t.TempDir())))
			if err := svc.ProposeSellerNote(ctx, buyer, dealID, SellerNoteInput{PrincipalCents: 421_000, TermMonths: 1, Frequency: "monthly"}); err != nil {
				t.Fatal(err)
			}
			if err := svc.AcceptSellerNote(ctx, seller, dealID, shownNote(t, pool, seller, dealID, esigned("Seller Name"))); err != nil {
				t.Fatal(err)
			}
			pay, target := int64(125_050), int64(100)
			if err := svc.ProposeEarnout(ctx, buyer, dealID, EarnoutInput{Kind: "mrr_target", AmountCents: &pay, TargetMRRCents: &target, Months: 3, IntervalMonths: 3}); err != nil {
				t.Fatal(err)
			}
			if err := svc.AcceptEarnout(ctx, seller, dealID, shownEarnout(t, pool, seller, dealID, esigned("Seller Name"))); err != nil {
				t.Fatal(err)
			}
			exec(t, pool, `UPDATE deals SET status = 'completed', completed_at = now() WHERE id = $1`, dealID)
			exec(t, pool, `INSERT INTO product_metrics (product_id, period, mrr_cents, source)
				SELECT l.product_id, (date_trunc('month', now()) - make_interval(months => g))::date, 5000, 'stripe'
				FROM listings l JOIN deals d ON d.listing_id = l.id, generate_series(1, 3) g WHERE d.id = $1`, dealID)
			if err := repos.CreateEarnoutSchedule(ctx, pool, dealID, time.Now()); err != nil {
				t.Fatal(err)
			}
			exec(t, pool, `UPDATE earnout_measurements SET measure_on = current_date - 3 WHERE deal_id = $1`, dealID)
			exec(t, pool, `UPDATE deal_installments SET due_on = current_date + 1 WHERE deal_id = $1`, dealID)
			svc.RunOnce(ctx)
			authSvc.mailWG.Wait()

			mail := strings.Join(smtp.Messages(), "\n")
			for _, want := range []string{"A payment of " + c.prefix + "4210.00 on deal", "The payment it produced is " + c.prefix + "1250.50."} {
				if !strings.Contains(strings.Join(strings.Fields(strings.ReplaceAll(mail, "=\r\n", "")), " "), want) {
					t.Errorf("%s: no %q in the emails:\n%s", c.code, want, mail)
				}
			}
		})
	}
}
