package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/repos"
)

// exportDocs returns one file of the export as decoded rows.
func exportDocs(t *testing.T, pool *pgxpool.Pool, user uuid.UUID, file string) []map[string]any {
	t.Helper()
	out, err := repos.ExportSections(context.Background(), pool, user)
	if err != nil {
		t.Fatal(err)
	}
	var docs []map[string]any
	if err := json.Unmarshal(out[file], &docs); err != nil {
		t.Fatal(err)
	}
	return docs
}

func wantNoKeys(t *testing.T, what string, doc map[string]any, keys ...string) {
	t.Helper()
	for _, k := range keys {
		if _, ok := doc[k]; ok {
			t.Errorf("%s contains %q", what, k)
		}
	}
}

func TestExportReviewsKeepDoubleBlind(t *testing.T) {
	f := openReviewDeal(t, "Exportreviews")
	f.complete(t, 0)
	staff := newStaff(t, f.pool, "admin")
	insert := func(from, to uuid.UUID, body string) {
		exec(t, f.pool, `INSERT INTO deal_reviews (deal_id, reviewer_id, reviewee_id, rating, communication, body) VALUES ($1, $2, $3, 1, 1, $4)`,
			f.dealID, from, to, body)
	}
	insert(f.buyer, f.seller, "written by the buyer")

	// Unpublished: only its author sees it.
	if docs := exportDocs(t, f.pool, f.seller, "reviews.json"); len(docs) != 0 {
		t.Fatalf("the reviewee's export has an unpublished review: %v", docs)
	}
	if docs := exportDocs(t, f.pool, f.buyer, "reviews.json"); len(docs) != 1 || docs[0]["body"] != "written by the buyer" {
		t.Fatalf("the author's export lacks their own review: %v", docs)
	}

	insert(f.seller, f.buyer, "written by the seller")
	exec(t, f.pool, `UPDATE deal_reviews SET published_at = now() WHERE deal_id = $1`, f.dealID)
	if docs := exportDocs(t, f.pool, f.seller, "reviews.json"); len(docs) != 2 {
		t.Fatalf("published reviews = %v, want both", docs)
	}

	// Hidden by staff: gone for the reviewee, still there for its author, and
	// nobody is told who hid it or the staff note.
	exec(t, f.pool, `UPDATE deal_reviews SET hidden_at = now(), hidden_by = $2, hidden_reason = 'INTERNAL NOTE' WHERE reviewer_id = $1`, f.buyer, staff)
	if docs := exportDocs(t, f.pool, f.seller, "reviews.json"); len(docs) != 1 || docs[0]["body"] != "written by the seller" {
		t.Fatalf("reviewee's export after hiding = %v", docs)
	}
	mine := 0
	for _, d := range exportDocs(t, f.pool, f.buyer, "reviews.json") {
		wantNoKeys(t, "review", d, "hidden_by", "hidden_reason")
		if d["body"] == "written by the buyer" {
			mine++
		}
	}
	if mine != 1 {
		t.Fatal("the author lost their own hidden review")
	}
}

func TestExportConversationsHideRemovedMessages(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	listingID := publishedListing(t, pool, seller, "published")
	conv, kept, removed := uuid.New(), uuid.New(), uuid.New()
	exec(t, pool, `INSERT INTO conversations (id, listing_id, buyer_id, seller_id, seller_last_read_at) VALUES ($1, $2, $3, $4, now())`, conv, listingID, buyer, seller)
	exec(t, pool, `INSERT INTO conversation_messages (id, conversation_id, sender_id, body, removed_at) VALUES
		($1, $3, $4, 'kept text', NULL), ($2, $3, $4, 'ABUSIVE text', now())`, kept, removed, conv, seller)
	att := map[uuid.UUID]uuid.UUID{kept: uuid.New(), removed: uuid.New()}
	for msg, id := range att {
		exec(t, pool, `INSERT INTO message_attachments (id, message_id, filename, content_type, size_bytes, data) VALUES ($1, $2, 'f.txt', 'text/plain', 1, 'x')`, id, msg)
	}

	for who, user := range map[string]uuid.UUID{"recipient": buyer, "sender": seller} {
		out, err := repos.ExportSections(ctx, pool, user)
		if err != nil {
			t.Fatal(err)
		}
		conv := string(out["conversations.json"])
		if strings.Contains(conv, "ABUSIVE") {
			t.Errorf("%s: a removed message's text is exported", who)
		}
		if !strings.Contains(conv, "kept text") || !strings.Contains(conv, "Removed by Product Exit") {
			t.Errorf("%s: conversation = %s", who, conv)
		}
		for _, d := range exportDocs(t, pool, user, "conversations.json") {
			// When the other person last read the thread is never shown to them.
			wantNoKeys(t, who+"'s conversation", d, "buyer_last_read_at", "seller_last_read_at")
		}
	}

	files, err := repos.SentAttachmentsForExport(ctx, pool, seller)
	if err != nil || len(files) != 1 || files[0].ID != att[kept] {
		t.Fatalf("attachments = %+v, err %v, want only the kept message's", files, err)
	}
	// The same file can't be downloaded either.
	if _, err := repos.GetAttachment(ctx, pool, att[removed], buyer); err == nil {
		t.Error("a removed message's attachment still downloads")
	}
	if _, err := repos.GetAttachment(ctx, pool, att[kept], buyer); err != nil {
		t.Errorf("a kept attachment: %v", err)
	}
}

// After a sale the product belongs to the buyer, but the listing it was sold on
// and the other buyers' offers stay the seller's.
func TestExportAfterSaleKeepsSellersListingPrivate(t *testing.T) {
	pool := newTestPool(t)
	seller, buyer, rival := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer"), newUser(t, pool, "Rival")
	cleanupUsers(t, pool, seller, buyer, rival)
	listingID := publishedListing(t, pool, seller, "published")
	exec(t, pool, `INSERT INTO offers (listing_id, buyer_id, amount_cents, currency, status, message) VALUES
		($1, $2, 100, 'USD', 'accepted', 'mine'), ($1, $3, 90, 'USD', 'declined', 'RIVAL terms')`, listingID, buyer, rival)
	exec(t, pool, `UPDATE listings SET status = 'sold', listing_type = 'auction', auction_days = 7, ends_at = now(), reserve_price_cents = 100000000, high_bidder_id = $2, removed_by = $2, broker_id = $2 WHERE id = $1`, listingID, rival)
	exec(t, pool, `UPDATE products SET owner_id = $2, former_owner_id = $3, ownership_transferred_at = now()
		WHERE id = (SELECT product_id FROM listings WHERE id = $1)`, listingID, buyer, seller)

	if docs := exportDocs(t, pool, buyer, "products.json"); len(docs) != 1 {
		t.Fatalf("the buyer's products = %v", docs)
	}
	if docs := exportDocs(t, pool, buyer, "listings.json"); len(docs) != 0 {
		t.Errorf("the buyer's export has the seller's listing (reserve and all): %v", docs)
	}
	if docs := exportDocs(t, pool, buyer, "offers.json"); len(docs) != 1 || docs[0]["message"] != "mine" {
		t.Errorf("the buyer's offers = %v, want only their own", docs)
	}
	listings := exportDocs(t, pool, seller, "listings.json")
	if len(listings) != 1 {
		t.Fatalf("the seller's listings = %v, want the one they sold", listings)
	}
	// Bidders are "Bidder 1" to the seller, and staff are never named.
	wantNoKeys(t, "listing", listings[0], "high_bidder_id", "removed_by", "broker_id")
	if docs := exportDocs(t, pool, seller, "offers.json"); len(docs) != 2 {
		t.Errorf("the seller's offers = %v, want both", docs)
	}

	// The buyer's own later listing is theirs.
	exec(t, pool, `INSERT INTO listings (product_id, status, asking_price_cents, currency, created_at)
		SELECT product_id, 'draft', 100, 'USD', now() + interval '1 second' FROM listings WHERE id = $1`, listingID)
	if docs := exportDocs(t, pool, buyer, "listings.json"); len(docs) != 1 || docs[0]["status"] != "draft" {
		t.Errorf("the buyer's later listing = %v", docs)
	}
}

// A process that stops mid-build leaves the export "running". Another claim
// takes it once its lease runs out, and it is given up after a while.
func TestInterruptedExportIsRecovered(t *testing.T) {
	acc, _ := newTestAccount(t)
	ctx := context.Background()
	user := newUser(t, acc.pool, "Exporter")
	t.Cleanup(func() { _, _ = acc.pool.Exec(ctx, `DELETE FROM data_exports WHERE user_id = $1`, user) })
	status := func(id uuid.UUID) string {
		t.Helper()
		var s string
		if err := acc.pool.QueryRow(ctx, `SELECT status FROM data_exports WHERE id = $1`, id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	insert := func(age time.Duration, lease *time.Time) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := acc.pool.QueryRow(ctx, `INSERT INTO data_exports (user_id, status, requested_at, expires_at)
			VALUES ($1, 'running', now() - make_interval(secs => $2), $3) RETURNING id`, user, age.Seconds(), lease).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	past, future := time.Now().Add(-time.Minute), time.Now().Add(time.Hour)
	building := insert(2*time.Hour, &future)
	interrupted := insert(2*time.Hour, &past)
	legacy := insert(2*time.Hour, nil) // claimed before leases existed
	hopeless := insert(30*time.Hour, &past)

	acc.ExportPending(ctx)

	for id, want := range map[uuid.UUID]string{building: "running", interrupted: "ready", legacy: "ready", hopeless: "failed"} {
		if got := status(id); got != want {
			t.Errorf("export %s = %s, want %s", id, got, want)
		}
	}
	if res, err := acc.Download(ctx, user, interrupted); err != nil || res.Status != "ready" || len(res.Data) == 0 {
		t.Errorf("recovered export = %s, err %v", res.Status, err)
	}

	// A claim is leased, so a second worker can't take the same export.
	fresh, err := acc.pool.Exec(ctx, `INSERT INTO data_exports (user_id) VALUES ($1)`, user)
	if err != nil || fresh.RowsAffected() != 1 {
		t.Fatal(err)
	}
	e, ok, err := repos.ClaimQueuedExport(ctx, acc.pool)
	if err != nil || !ok || e.UserID != user {
		t.Fatalf("claim = %+v, %v, %v", e, ok, err)
	}
	if _, ok, err := repos.ClaimQueuedExport(ctx, acc.pool); err != nil || ok {
		t.Fatalf("second claim = %v, %v", ok, err)
	}
}
