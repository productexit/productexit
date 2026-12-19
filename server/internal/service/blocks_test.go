package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/mailer"
	"github.com/productexit/productexit/server/internal/mailer/mailertest"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/storage"
)

// wantBlocked checks the exact refusal, which is the same whoever blocked whom.
func wantBlocked(t *testing.T, err error) {
	t.Helper()
	var e *apierr.Error
	if !errors.As(err, &e) || e.Status != http.StatusForbidden || e.Code != "USER_BLOCKED" || e.Message != "You can't contact this person." {
		t.Fatalf("err = %v, want 403 USER_BLOCKED", err)
	}
}

// contactRows counts everything two people's contact can write, so a refusal
// can be shown to have written nothing.
func contactRows(t *testing.T, pool *pgxpool.Pool, users ...uuid.UUID) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT
		(SELECT count(*) FROM conversations WHERE buyer_id = ANY($1) OR seller_id = ANY($1)) +
		(SELECT count(*) FROM conversation_messages WHERE sender_id = ANY($1)) +
		(SELECT count(*) FROM offers WHERE buyer_id = ANY($1)) +
		(SELECT count(*) FROM offers WHERE buyer_id = ANY($1) AND status = 'countered') +
		(SELECT count(*) FROM bids WHERE bidder_id = ANY($1)) +
		(SELECT count(*) FROM nda_signatures WHERE signer_id = ANY($1)) +
		(SELECT count(*) FROM signature_records WHERE signer_id = ANY($1)) +
		(SELECT count(*) FROM dd_questions WHERE asked_by = ANY($1)) +
		(SELECT count(*) FROM listing_flags f JOIN listings l ON l.id = f.listing_id JOIN products p ON p.id = l.product_id WHERE p.owner_id = ANY($1)) +
		(SELECT count(*) FROM audit_log WHERE actor_id = ANY($1)) +
		(SELECT count(*) FROM notifications WHERE user_id = ANY($1)) +
		(SELECT count(*) FROM email_outbox WHERE user_id = ANY($1))`, users).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// eachBlock runs refused with the buyer having blocked the seller and then the
// other way round. Each time the action must be refused and write nothing.
func eachBlock(t *testing.T, pool *pgxpool.Pool, buyer, seller uuid.UUID, refused func() error) {
	t.Helper()
	ctx, blocks := context.Background(), NewBlockService(pool)
	for _, pair := range [][2]uuid.UUID{{buyer, seller}, {seller, buyer}} {
		if err := blocks.Block(ctx, pair[0], pair[1]); err != nil {
			t.Fatal(err)
		}
		before := contactRows(t, pool, buyer, seller)
		wantBlocked(t, refused())
		if after := contactRows(t, pool, buyer, seller); after != before {
			t.Fatalf("a refused action wrote %d rows", after-before)
		}
		if err := blocks.Unblock(ctx, pair[0], pair[1]); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBlockList(t *testing.T) {
	pool := newTestPool(t)
	ctx, blocks := context.Background(), NewBlockService(pool)
	ana, ben, deleted := newUser(t, pool, "Ana"), newUser(t, pool, "Ben"), newUser(t, pool, "Deleted user")
	cleanupUsers(t, pool, ana, ben, deleted)
	exec(t, pool, `UPDATE users SET deleted_at = now() WHERE id = $1`, deleted)

	wantCode(t, blocks.Block(ctx, ana, ana), "VALIDATION_FAILED")
	wantCode(t, blocks.Block(ctx, ana, uuid.New()), "NOT_FOUND")
	wantCode(t, blocks.Block(ctx, ana, deleted), "NOT_FOUND")
	for range 2 { // idempotent
		if err := blocks.Block(ctx, ana, ben); err != nil {
			t.Fatal(err)
		}
	}
	list, err := blocks.List(ctx, ana)
	if err != nil || len(list) != 1 || list[0].UserID != ben || list[0].DisplayName != "Ben" || list[0].CreatedAt.IsZero() {
		t.Fatalf("Ana's list = %+v, %v", list, err)
	}
	if list, err := blocks.List(ctx, ben); err != nil || list == nil || len(list) != 0 {
		t.Fatalf("Ben must not learn of the block: %+v, %v", list, err)
	}
	for _, p := range [][2]uuid.UUID{{ana, ben}, {ben, ana}} {
		if blocked, err := repos.Blocked(ctx, pool, p[0], p[1]); err != nil || !blocked {
			t.Fatalf("Blocked = %v, %v, want true in either order", blocked, err)
		}
	}
	// Ben unblocking doesn't lift Ana's block.
	if err := blocks.Unblock(ctx, ben, ana); err != nil {
		t.Fatal(err)
	}
	wantBlocked(t, requireNotBlocked(ctx, pool, ben, ana))
	for range 2 { // idempotent
		if err := blocks.Unblock(ctx, ana, ben); err != nil {
			t.Fatal(err)
		}
	}
	if err := requireNotBlocked(ctx, pool, ana, ben); err != nil {
		t.Fatal(err)
	}
}

func TestBlockStopsMessages(t *testing.T) {
	pool := newTestPool(t)
	ctx, msgs, blocks := context.Background(), NewMessageService(pool), NewBlockService(pool)
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	listing := publishedListing(t, pool, seller, "published")
	inquire := func() error {
		_, err := msgs.Inquire(ctx, buyer, listing, "Hello", nil)
		return err
	}

	eachBlock(t, pool, buyer, seller, inquire)
	sent, err := msgs.Inquire(ctx, buyer, listing, "Hello", nil)
	if err != nil {
		t.Fatalf("unblocking restores contact: %v", err)
	}
	eachBlock(t, pool, buyer, seller, inquire) // an existing thread can't be continued from the listing either
	for _, who := range []uuid.UUID{buyer, seller} {
		eachBlock(t, pool, buyer, seller, func() error {
			_, err := msgs.Reply(ctx, who, sent.ConversationID, "Still there?", nil)
			return err
		})
	}

	// The thread stays readable, and only the person who blocked sees that.
	if err := blocks.Block(ctx, buyer, seller); err != nil {
		t.Fatal(err)
	}
	for who, want := range map[uuid.UUID]bool{buyer: true, seller: false} {
		conv, err := msgs.Conversation(ctx, who, sent.ConversationID)
		if err != nil || len(conv.Messages) != 1 || conv.BlockedByMe != want {
			t.Fatalf("blockedByMe = %v, want %v (%d messages, %v)", conv.BlockedByMe, want, len(conv.Messages), err)
		}
	}
	if err := blocks.Unblock(ctx, buyer, seller); err != nil {
		t.Fatal(err)
	}
	if _, err := msgs.Reply(ctx, seller, sent.ConversationID, "Yes", nil); err != nil {
		t.Fatalf("unblocking restores contact: %v", err)
	}
}

func TestBlockStopsOffersButNotDecisions(t *testing.T) {
	n := newNegotiation(t, "Blocked offers")
	pool, ctx, blocks := n.offers.pool, context.Background(), NewBlockService(n.offers.pool)
	offer := func() models.OfferRef {
		t.Helper()
		o, err := n.offers.MakeOffer(ctx, n.buyer, n.listing, MakeOfferInput{AmountCents: 4_000_000})
		if err != nil {
			t.Fatal(err)
		}
		return o
	}

	eachBlock(t, pool, n.buyer, n.seller, func() error {
		_, err := n.offers.MakeOffer(ctx, n.buyer, n.listing, MakeOfferInput{AmountCents: 4_000_000})
		return err
	})
	first := offer()
	eachBlock(t, pool, n.buyer, n.seller, func() error {
		_, err := n.offers.Counter(ctx, n.seller, first.ID, CounterInput{AmountCents: 4_500_000})
		return err
	})
	second, err := n.offers.Counter(ctx, n.seller, first.ID, CounterInput{AmountCents: 4_500_000})
	if err != nil {
		t.Fatal(err)
	}
	eachBlock(t, pool, n.buyer, n.seller, func() error {
		_, err := n.offers.Counter(ctx, n.buyer, second.ID, CounterInput{AmountCents: 4_200_000})
		return err
	})

	// What is already on the table can still be answered.
	both := func(f func(ctx context.Context, userID, otherID uuid.UUID) error) {
		t.Helper()
		if err := errors.Join(f(ctx, n.buyer, n.seller), f(ctx, n.seller, n.buyer)); err != nil {
			t.Fatal(err)
		}
	}
	both(blocks.Block)
	if err := n.offers.Decline(ctx, n.buyer, second.ID); err != nil {
		t.Fatalf("decline: %v", err)
	}
	both(blocks.Unblock)
	withdrawn := offer()
	both(blocks.Block)
	if err := n.offers.Withdraw(ctx, n.buyer, withdrawn.ID); err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	both(blocks.Unblock)
	accepted := offer()
	both(blocks.Block)
	dealID, err := n.offers.Accept(ctx, n.seller, accepted.ID, AcceptOfferInput{Signing: esigned("Seller")})
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	for _, who := range []uuid.UUID{n.buyer, n.seller} {
		if _, err := n.deals.PostMessage(ctx, who, dealID, "About the handover"); err != nil {
			t.Fatalf("deal message: %v", err)
		}
	}
}

func TestBlockStopsBids(t *testing.T) {
	n := newNegotiation(t, "Blocked bids")
	pool, ctx := n.offers.pool, context.Background()
	auctions := NewAuctionService(pool, nil)
	exec(t, pool, `UPDATE listings SET listing_type = 'auction', asking_price_cents = 100000, reserve_price_cents = 6000000,
		auction_days = 7, ends_at = now() + interval '3 days' WHERE id = $1`, n.listing)

	eachBlock(t, pool, n.buyer, n.seller, func() error {
		return auctions.PlaceBidIn(ctx, n.buyer, n.listing, 100_000, "")
	})
	if err := auctions.PlaceBidIn(ctx, n.buyer, n.listing, 100_000, ""); err != nil {
		t.Fatal(err)
	}
	// After it ends unsold, a counter-offer to the high bidder is new contact too.
	exec(t, pool, `UPDATE listings SET status = 'ended', ends_at = now() - interval '1 hour' WHERE id = $1`, n.listing)
	counter := func() error {
		_, err := n.offers.CounterHighBid(ctx, n.seller, n.product, CounterInput{AmountCents: 5_500_000})
		return err
	}
	eachBlock(t, pool, n.buyer, n.seller, counter)
	if err := counter(); err != nil {
		t.Fatal(err)
	}
}

func TestBlockStopsNDASignatures(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	ndas := NewNDAService(pool, nil).WithOrigin("https://productexit.test")
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	listing := publishedListing(t, pool, seller, "published")
	exec(t, pool, `UPDATE products SET nda_mode = 'builtin', nda_hidden = ARRAY['identity'] WHERE owner_id = $1`, seller)
	sign := func() error { return ndas.Sign(ctx, listing, buyer, shownNDA(t, ndas, listing, esigned("Alex Buyer"))) }

	eachBlock(t, pool, buyer, seller, sign)
	if err := sign(); err != nil {
		t.Fatal(err)
	}
}

func TestBlockStopsListingQuestionsButNotDealOnes(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	rooms := NewDataRoomService(pool, storage.NewLocal(t.TempDir()))
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	listing := publishedListing(t, pool, seller, "published")
	dealID := diligenceDeal(t, pool, listing, seller, buyer)
	ask := func() error {
		_, err := rooms.AskOnListing(ctx, buyer, listing, nil, "What is churn?")
		return err
	}

	eachBlock(t, pool, buyer, seller, ask)
	if err := ask(); err != nil {
		t.Fatal(err)
	}
	// An open deal goes on.
	if err := NewBlockService(pool).Block(ctx, seller, buyer); err != nil {
		t.Fatal(err)
	}
	if _, err := rooms.AskOnDeal(ctx, buyer, dealID, nil, "And who owns the domain?"); err != nil {
		t.Fatalf("a question in an open deal: %v", err)
	}
}

func TestInviteSkipsBlockedPairs(t *testing.T) {
	pool := newTestPool(t)
	ctx, matching, blocks := context.Background(), NewMatchingService(pool), NewBlockService(pool)
	seller := newUser(t, pool, "Seller")
	open, blocker, blocked := buyerWithProfile(t, pool, "Open"), buyerWithProfile(t, pool, "Blocker"), buyerWithProfile(t, pool, "Blocked")
	cleanupUsers(t, pool, seller, open, blocker, blocked)
	listing := publishedListing(t, pool, seller, "published")
	var product uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT product_id FROM listings WHERE id = $1`, listing).Scan(&product); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(blocks.Block(ctx, blocker, seller), blocks.Block(ctx, seller, blocked)); err != nil {
		t.Fatal(err)
	}
	if _, err := matching.Matches(ctx, seller, product); err != nil {
		t.Fatal(err)
	}
	// Leave only our buyers, so inviting never touches anyone else in the shared database.
	exec(t, pool, `DELETE FROM listing_buyer_matches WHERE listing_id = $1 AND buyer_id <> ALL($2)`, listing, []uuid.UUID{open, blocker, blocked})

	m, err := matching.Invite(ctx, seller, product, 20)
	if err != nil || m.Invited != 1 || m.Invitable != 0 {
		t.Fatalf("invited = %+v, %v, want only the open buyer", m, err)
	}
	if list, err := matching.Invitations(ctx, open); err != nil || len(list) != 1 {
		t.Fatalf("open buyer's invitations = %v, %v", list, err)
	}
}

func TestBlocksInExportAndDeletion(t *testing.T) {
	pool := newTestPool(t)
	ctx, blocks := context.Background(), NewBlockService(pool)
	ana, ben, cat := newUser(t, pool, "Ana"), newUser(t, pool, "Ben"), newUser(t, pool, "Cat")
	cleanupUsers(t, pool, ana, ben, cat)
	if err := errors.Join(blocks.Block(ctx, ana, ben), blocks.Block(ctx, cat, ana)); err != nil {
		t.Fatal(err)
	}

	docs := exportDocs(t, pool, ana, "blocked_people.json")
	if len(docs) != 1 || docs[0]["userId"] != ben.String() || docs[0]["displayName"] != "Ben" || docs[0]["createdAt"] == nil {
		t.Fatalf("Ana's export = %v, want only Ben", docs)
	}
	sections, err := repos.ExportSections(ctx, pool, ana)
	if err != nil {
		t.Fatal(err)
	}
	for name, raw := range sections {
		if strings.Contains(string(raw), cat.String()) {
			t.Errorf("%s tells Ana that Cat blocked her", name)
		}
	}
	if !strings.Contains(exportReadme, "blocked_people.json") {
		t.Error("the export's README doesn't describe blocked_people.json")
	}

	// The users row outlives deletion, so the blocks go with the personal records.
	if err := repos.ClearPersonalRecords(ctx, pool, ana); err != nil {
		t.Fatal(err)
	}
	for _, u := range []uuid.UUID{ana, cat} {
		list, err := blocks.List(ctx, u)
		if err != nil || len(list) != 0 {
			t.Fatalf("blocks left after deletion: %+v, %v", list, err)
		}
	}
}

// A cancelled or refunded deal is over, so a block applies in its room again.
// Open and completed deals still have obligations to talk about.
func TestBlockStopsWritingAfterADealEndsWithoutASale(t *testing.T) {
	pool := newTestPool(t)
	ctx, blocks := context.Background(), NewBlockService(pool)
	deals, rooms := NewDealService(pool), NewDataRoomService(pool, storage.NewLocal(t.TempDir()))
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	listing := publishedListing(t, pool, seller, "published")
	dealID := diligenceDeal(t, pool, listing, seller, buyer)
	if _, err := rooms.AskOnDeal(ctx, buyer, dealID, nil, "What is churn?"); err != nil {
		t.Fatal(err)
	}
	var question uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM dd_questions WHERE asked_by = $1`, buyer).Scan(&question); err != nil {
		t.Fatal(err)
	}
	answer := func() error {
		_, err := rooms.Answer(ctx, seller, question, "About 2%.", nil)
		return err
	}
	post := func(who uuid.UUID) func() error {
		return func() error {
			_, err := deals.PostMessage(ctx, who, dealID, "Hello again")
			return err
		}
	}
	writes := map[string]func() error{"answer": answer, "buyer's message": post(buyer), "seller's message": post(seller)}

	for status, refused := range map[string]bool{
		models.DealDueDiligence: false, models.DealDisputed: false, models.DealCompleted: false,
		models.DealCancelled: true, models.DealRefunded: true,
	} {
		exec(t, pool, `UPDATE deals SET status = $2 WHERE id = $1`, dealID, status)
		for name, write := range writes {
			t.Run(status+"/"+name, func(t *testing.T) {
				if err := write(); err != nil {
					t.Fatalf("with no block: %v", err)
				}
				if refused {
					eachBlock(t, pool, buyer, seller, write)
					return
				}
				for _, pair := range [][2]uuid.UUID{{buyer, seller}, {seller, buyer}} {
					if err := blocks.Block(ctx, pair[0], pair[1]); err != nil {
						t.Fatal(err)
					}
					if err := write(); err != nil {
						t.Fatalf("with a block: %v", err)
					}
					if err := blocks.Unblock(ctx, pair[0], pair[1]); err != nil {
						t.Fatal(err)
					}
				}
			})
		}
	}

	// A question that belongs to no deal is checked like any new contact.
	exec(t, pool, `UPDATE deals SET status = 'due_diligence' WHERE id = $1`, dealID)
	exec(t, pool, `UPDATE dd_questions SET deal_id = NULL WHERE id = $1`, question)
	eachBlock(t, pool, buyer, seller, answer)
	if err := answer(); err != nil {
		t.Fatal(err)
	}
}

func TestBlockStopsWaitingMessageEmail(t *testing.T) {
	pool := newTestPool(t)
	ctx, msgs, blocks := context.Background(), NewMessageService(pool), NewBlockService(pool)
	smtp := mailertest.Start(t)
	m := mailer.New(mapSettings{"SMTP_HOST": smtp.Host, "SMTP_PORT": smtp.Port, "EMAIL_FROM": "no-reply@example.com"})
	notes := NewNotificationService(pool, nil, m, "https://productexit.test", "test-secret")
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)

	for name, c := range map[string]struct{ recipientBlocks, senderBlocks bool }{
		"not blocked": {}, "recipient blocked sender": {recipientBlocks: true}, "sender blocked recipient": {senderBlocks: true},
	} {
		t.Run(name, func(t *testing.T) {
			buyer := newUser(t, pool, "Buyer")
			cleanupUsers(t, pool, buyer)
			listing := publishedListing(t, pool, seller, "published")
			sent, err := msgs.Inquire(ctx, buyer, listing, "Hello", nil)
			if err != nil {
				t.Fatal(err)
			}
			if c.recipientBlocks {
				err = blocks.Block(ctx, seller, buyer)
			} else if c.senderBlocks {
				err = blocks.Block(ctx, buyer, seller)
			}
			if err != nil {
				t.Fatal(err)
			}
			exec(t, pool, `UPDATE email_outbox SET send_after = now() WHERE user_id = $1 AND status = 'pending'`, seller)
			want, status := 1, "sent"
			if c.recipientBlocks || c.senderBlocks {
				want, status = 0, "skipped"
			}
			if n, err := notes.sendDueTo(ctx, []uuid.UUID{seller}); err != nil || n != want {
				t.Fatalf("sent %d emails, %v, want %d", n, err, want)
			}
			var got, reason string
			if err := pool.QueryRow(ctx, `SELECT status, last_error FROM email_outbox WHERE user_id = $1 AND data->>'ConversationID' = $2`,
				seller, sent.ConversationID.String()).Scan(&got, &reason); err != nil {
				t.Fatal(err)
			}
			if got != status || (reason != "") != (want == 0) {
				t.Fatalf("email = %s (%q), want %s", got, reason, status)
			}
		})
	}
}

func TestNDADecisionDoesNotNotifyBlockedPairs(t *testing.T) {
	pool := newTestPool(t)
	ctx, blocks := context.Background(), NewBlockService(pool)
	ndas := NewNDAService(pool, nil).WithOrigin("https://productexit.test")
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	listing := publishedListing(t, pool, seller, "published")
	exec(t, pool, `UPDATE products SET nda_mode = 'builtin', nda_hidden = ARRAY['identity'] WHERE owner_id = $1`, seller)
	if err := ndas.Sign(ctx, listing, buyer, shownNDA(t, ndas, listing, esigned("Alex Buyer"))); err != nil {
		t.Fatal(err)
	}
	sigs, err := ndas.ForSeller(ctx, seller)
	if err != nil || len(sigs) != 1 {
		t.Fatalf("signatures = %v, %v", sigs, err)
	}
	told := func() (n int) {
		if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM notifications WHERE user_id = $1) +
			(SELECT count(*) FROM email_outbox WHERE user_id = $1)`, buyer).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// decide flips the decision and returns how many notices the buyer got.
	decide := func(approve bool) int {
		t.Helper()
		before := told()
		sig, err := ndas.Decide(ctx, seller, sigs[0].ID, approve)
		if err != nil || (sig.Status == models.NDAStatusApproved) != approve {
			t.Fatalf("decide = %q, %v", sig.Status, err)
		}
		return told() - before
	}

	approve := true
	for _, pair := range [][2]uuid.UUID{{buyer, seller}, {seller, buyer}} {
		if err := blocks.Block(ctx, pair[0], pair[1]); err != nil {
			t.Fatal(err)
		}
		if n := decide(approve); n != 0 {
			t.Fatalf("a blocked buyer got %d notices", n)
		}
		if err := blocks.Unblock(ctx, pair[0], pair[1]); err != nil {
			t.Fatal(err)
		}
		approve = !approve
	}
	if n := decide(approve); n != 2 {
		t.Fatalf("an unblocked buyer got %d notices, want the bell and the email", n)
	}
}
