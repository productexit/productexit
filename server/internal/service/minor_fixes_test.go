package service

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/escrowcom"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/storage"
)

// One person's watchlist email that can't be queued doesn't hold up the others'.
func TestOneFailingWatchEmailDoesNotStopTheRest(t *testing.T) {
	w := newWatch(t)
	pool, ctx := w.pool, t.Context()
	seller, a, b := newUser(t, pool, "Seller"), newUser(t, pool, "A"), newUser(t, pool, "B")
	cleanupUsers(t, pool, seller, a, b)
	listing := publishedListing(t, pool, seller, "published")
	for _, broken := range []uuid.UUID{a, b} { // the order they're handled in isn't fixed
		other := a
		if broken == a {
			other = b
		}
		exec(t, pool, `DELETE FROM email_outbox WHERE user_id = ANY($1)`, []uuid.UUID{a, b})
		exec(t, pool, `DELETE FROM watch_events WHERE user_id = ANY($1)`, []uuid.UUID{a, b})
		for _, u := range []uuid.UUID{a, b} {
			exec(t, pool, `INSERT INTO watch_events (user_id, listing_id, kind, detail, event_key) VALUES ($1, $2, 'under_offer', '', $3)`, u, listing, broken.String())
		}
		stop := refuseEmailTo(t, pool, broken)
		err := w.flushWatchEmails(ctx, time.Now())
		stop()
		if err == nil {
			t.Error("the failure must still be reported")
		}
		if n := len(outboxRows(t, pool, other, "watchlist_update")); n != 1 {
			t.Errorf("the other person got %d emails; want 1", n)
		}
	}
}

// refuseEmailTo makes queueing any email to one person fail until stop is called.
func refuseEmailTo(t *testing.T, pool *pgxpool.Pool, user uuid.UUID) (stop func()) {
	t.Helper()
	name := "refuse_" + strings.ReplaceAll(user.String(), "-", "")
	exec(t, pool, `CREATE FUNCTION `+name+`() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'refused by test'; END $$`)
	exec(t, pool, `CREATE TRIGGER `+name+` BEFORE INSERT ON email_outbox FOR EACH ROW WHEN (NEW.user_id = '`+user.String()+`') EXECUTE FUNCTION `+name+`()`)
	stop = func() { _, _ = pool.Exec(context.Background(), `DROP FUNCTION IF EXISTS `+name+`() CASCADE`) }
	t.Cleanup(stop)
	return stop
}

// A listing that takes asset and share offers opens a letter of intent for a
// share offer, and both the notice and the page it links to say so.
func TestShareOfferNoticeSaysLetterOfIntent(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	listing := publishedListing(t, pool, seller, "published")
	exec(t, pool, `UPDATE listings SET sale_types_accepted = '{asset,share}' WHERE id = $1`, listing)
	offers := NewOfferService(pool)
	ref, err := offers.MakeOffer(ctx, buyer, listing, MakeOfferInput{AmountCents: 100_000, SaleType: models.SaleShare})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := offers.Accept(ctx, seller, ref.ID, AcceptOfferInput{}); err != nil {
		t.Fatal(err)
	}
	if n := len(outboxRows(t, pool, buyer, "loi_opened")); n != 1 {
		t.Errorf("letter-of-intent notices = %d; want 1", n)
	}
}

func TestDealRoomKeepsItsWholeHistory(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	dealID := diligenceDeal(t, pool, publishedListing(t, pool, seller, "under_offer"), seller, buyer)
	exec(t, pool, `INSERT INTO messages (deal_id, sender_id, body, created_at) SELECT $1, $2, 'message ' || i, now() - make_interval(mins => i) FROM generate_series(1, 260) i`, dealID, buyer)
	deals := NewDealService(pool)
	for name, get := range map[string]func() (models.Deal, error){
		"party": func() (models.Deal, error) { return deals.Get(ctx, seller, dealID) },
		"staff": func() (models.Deal, error) { return deals.StaffDeal(ctx, dealID) },
	} {
		d, err := get()
		if err != nil {
			t.Fatal(err)
		}
		if len(d.Activity) < 260 {
			t.Errorf("%s sees %d entries; want all 260", name, len(d.Activity))
		}
	}
}

func TestDealMessageTellsTheOtherParty(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	dealID := diligenceDeal(t, pool, publishedListing(t, pool, seller, "under_offer"), seller, buyer)
	deals := NewDealService(pool)
	for _, body := range []string{"Hello", "One more thing"} {
		if _, err := deals.PostMessage(ctx, buyer, dealID, body); err != nil {
			t.Fatal(err)
		}
	}
	// Messages close together make one notice.
	if n := countRows(t, pool, `SELECT count(*) FROM notifications WHERE user_id = $1 AND kind = 'deal_message' AND link = $2`, seller, dealPath(dealID)); n != 1 {
		t.Errorf("seller's notices = %d; want 1", n)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM notifications WHERE user_id = $1 AND kind = 'deal_message'`, buyer); n != 0 {
		t.Errorf("the sender was told about their own message")
	}
}

func TestSupportTextIsCheckedForOffensiveLanguage(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	dealID := diligenceDeal(t, pool, publishedListing(t, pool, seller, "under_offer"), seller, buyer)
	exec(t, pool, `UPDATE deals SET sale_type = 'share' WHERE id = $1`, dealID)
	svc := NewDealStructuresService(pool, nil)
	bad := listedTerm(t)
	plan := TransitionPlanInput{HoursPerWeek: 2, DurationWeeks: 4, Channels: []string{"email"}, Tasks: []string{bad}}
	wantCode(t, svc.SaveTransitionPlan(ctx, seller, dealID, plan), CodeObjectionableContent)
	wantCode(t, svc.SaveDisclosure(ctx, seller, dealID, bad, true), CodeObjectionableContent)
	exec(t, pool, `UPDATE deals SET status = 'completed' WHERE id = $1`, dealID)
	_, err := svc.LogSupportSession(ctx, seller, dealID, 1, "2026-12-01", bad)
	wantCode(t, err, CodeObjectionableContent)
	// The limit counts characters, not bytes.
	if _, err := svc.LogSupportSession(ctx, seller, dealID, 1, "2026-12-01", strings.Repeat("é", 900)); err != nil {
		t.Errorf("900 accented characters: %v", err)
	}
	t.Cleanup(func() { exec(t, pool, `DELETE FROM support_sessions WHERE deal_id = $1`, dealID) })
}

func TestRemovedListingClosesItsDataRoomFiles(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	svc := NewDataRoomService(pool, storage.New(t.TempDir(), nil))
	seller, visitor, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Visitor"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, visitor, buyer)
	listing := publishedListing(t, pool, seller, "published")
	product := productOf(t, &AnalyticsService{pool: pool}, listing)
	exec(t, pool, `UPDATE products SET nda_mode = 'builtin' WHERE id = $1`, product)
	room, err := svc.Studio(ctx, seller, product)
	if err != nil {
		t.Fatal(err)
	}
	folder := folderNamed(t, room, "Financials")
	if _, err := svc.UpdateFolder(ctx, seller, product, folder.ID, FolderPatch{Access: strPtr(models.AccessNDA)}); err != nil {
		t.Fatal(err)
	}
	if room, err = svc.UploadFile(ctx, seller, product, folder.ID, "shot.png", tinyPNG()); err != nil {
		t.Fatal(err)
	}
	file := folderNamed(t, room, "Financials").Files[0].ID
	for _, u := range []uuid.UUID{visitor, buyer} {
		exec(t, pool, `INSERT INTO nda_signatures (product_id, listing_id, signer_id, kind, agreement_text, signed_name, status) VALUES ($1, $2, $3, 'builtin', 'x', 'X', 'approved')`, product, listing, u)
	}
	diligenceDeal(t, pool, listing, seller, buyer)
	if _, _, _, err := svc.OpenFile(ctx, visitor, file, false); err != nil {
		t.Fatalf("while listed: %v", err)
	}
	exec(t, pool, `UPDATE listings SET status = 'removed' WHERE id = $1`, listing)
	_, _, _, err = svc.OpenFile(ctx, visitor, file, false)
	wantCode(t, err, "NOT_FOUND")
	for who, u := range map[string]uuid.UUID{"seller": seller, "deal buyer": buyer} {
		if _, _, _, err := svc.OpenFile(ctx, u, file, false); err != nil {
			t.Errorf("%s: %v", who, err)
		}
	}
}

// A transaction Escrow.com can't return goes to the back of the queue.
func TestFailedEscrowSyncTakesItsTurn(t *testing.T) {
	f := newFundedEscrow(t)
	ctx := t.Context()
	exec(t, f.pool, `UPDATE escrow_transactions SET provider_ref = 'gone-' || deal_id, synced_at = now() - interval '1 day' WHERE deal_id = $1`, f.dealID)
	f.esc.SyncOpen(ctx, time.Now().Add(-time.Hour))
	open, err := repos.OpenEscrows(ctx, f.pool, time.Now().Add(-time.Hour), 1000)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range open {
		if e.DealID == f.dealID {
			t.Error("the failed transaction is still first in line")
		}
	}
}

// Relisting ends the old auction, so what was still open on it is declined.
func TestRelistDeclinesTheOpenCounter(t *testing.T) {
	n := newNegotiation(t, "Relistcounter")
	pool, ctx := n.offers.pool, t.Context()
	exec(t, pool, `UPDATE listings SET listing_type = 'auction', reserve_price_cents = 6000000, auction_days = 7,
		ends_at = now() - interval '1 hour', status = 'ended', current_bid_cents = 5200000, bid_count = 1, high_bidder_id = $2 WHERE id = $1`, n.listing, n.buyer)
	exec(t, pool, `INSERT INTO bids (listing_id, bidder_id, amount_cents) VALUES ($1, $2, 5200000)`, n.listing, n.buyer)
	c, err := n.offers.CounterHighBid(ctx, n.seller, n.product, CounterInput{AmountCents: 5_500_000})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewStudioService(pool).Relist(ctx, n.seller, n.product); err != nil {
		t.Fatal(err)
	}
	if s := offerStatus(t, pool, c.ID); s != models.OfferDeclined {
		t.Errorf("counter = %s; want declined", s)
	}
	if rows := outboxRows(t, pool, n.buyer, "offer_declined"); len(rows) != 1 {
		t.Errorf("bidder told %d times; want once", len(rows))
	}
}

func offerStatus(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) string {
	t.Helper()
	var s string
	if err := pool.QueryRow(context.Background(), `SELECT status FROM offers WHERE id = $1`, id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestLapsedExclusivityAmendmentCannotBeSigned(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	dealID := diligenceDeal(t, pool, publishedListing(t, pool, seller, "under_offer"), seller, buyer)
	exec(t, pool, `UPDATE deals SET exclusivity_ends_at = now() + interval '1 day' WHERE id = $1`, dealID)
	deals := NewDealService(pool)
	if _, err := deals.ProposeExclusivity(ctx, buyer, dealID, ExclusivityInput{EndsOn: time.Now().UTC().AddDate(0, 0, 10).Format("2006-01-02"), Signing: esigned("Buyer")}); err != nil {
		t.Fatal(err)
	}
	open, err := repos.OpenAmendment(ctx, pool, dealID)
	if err != nil {
		t.Fatal(err)
	}
	signing := esigned("Seller")
	signing.DocumentHash = documentHash(open.Body)
	exec(t, pool, `UPDATE loi_amendments SET exclusivity_ends_at = now() - interval '1 day' WHERE deal_id = $1`, dealID)
	_, err = deals.SignExclusivity(ctx, seller, dealID, signing)
	wantConflict(t, err, "has passed")
}

// An offer paused by someone else's exclusivity keeps its clock stopped, so
// it can still be declined after its date.
func TestPausedOfferPastItsDateCanBeDeclined(t *testing.T) {
	n := newNegotiation(t, "Pausedoffer")
	pool, ctx := n.offers.pool, t.Context()
	ref, err := n.offers.MakeOffer(ctx, n.buyer, n.listing, MakeOfferInput{AmountCents: 5_000_000})
	if err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `UPDATE offers SET paused_at = now() - interval '5 days', expires_at = now() - interval '1 day' WHERE id = $1`, ref.ID)
	if err := n.offers.Decline(ctx, n.seller, ref.ID); err != nil {
		t.Fatal(err)
	}
}

// A transaction opened at Escrow.com, never recorded here and then cancelled
// there has used up its reference.
func TestEscrowStartSkipsACancelledReference(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	fake, esc := fakeEscrow(t, pool)
	dealID := dealAwaitingFunding(t, pool, seller, buyer, 250_000, "USD")
	d, err := esc.deals.Get(ctx, buyer, dealID)
	if err != nil {
		t.Fatal(err)
	}
	client, _, _ := esc.config()
	buyerEmail, sellerEmail, _ := repos.DealPartyEmails(ctx, pool, dealID)
	lost, err := client.Create(ctx, escrowcom.NewTransaction{Reference: d.Reference, Currency: "USD", BuyerEmail: buyerEmail, SellerEmail: sellerEmail, ItemTitle: "x", AmountCents: 250_000})
	if err != nil {
		t.Fatal(err)
	}
	fake.set(lost.IDString(), "is_cancelled", true)
	if d, err = esc.Start(ctx, buyer, dealID); err != nil {
		t.Fatal(err)
	}
	if got, want := fmt.Sprint(fake.tx(d.Escrow.TransactionID)["reference"]), d.Reference+"-2"; got != want {
		t.Errorf("reference = %s; want %s", got, want)
	}
}

// Asking inside a folder needs one connection, not two: with every connection
// busy asking, a second one would never come.
func TestAskingUsesOneConnection(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	listing := publishedListing(t, pool, seller, "under_offer")
	product := productOf(t, &AnalyticsService{pool: pool}, listing)
	diligenceDeal(t, pool, listing, seller, buyer)
	room, err := NewDataRoomService(pool, storage.New(t.TempDir(), nil)).Studio(ctx, seller, product)
	if err != nil {
		t.Fatal(err)
	}
	folder := folderNamed(t, room, "Legal").ID
	if _, err := NewDataRoomService(pool, storage.New(t.TempDir(), nil)).UpdateFolder(ctx, seller, product, folder, FolderPatch{Access: strPtr(models.AccessLOI)}); err != nil {
		t.Fatal(err)
	}
	cfg := pool.Config()
	cfg.MaxConns, cfg.MinConns = 1, 0
	single, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer single.Close()
	short, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if _, err := NewDataRoomService(single, storage.New(t.TempDir(), nil)).Ask(short, buyer, product, &folder, "Which contracts renew?"); err != nil {
		t.Fatal(err)
	}
}
