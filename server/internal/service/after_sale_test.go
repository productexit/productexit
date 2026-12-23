package service

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/storage"
)

// completeSale ends a deal as an Escrow.com release does, as far as ownership goes.
func completeSale(t *testing.T, pool *pgxpool.Pool, dealID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	exec(t, pool, `UPDATE deals SET status = 'completed', completed_at = now() WHERE id = $1`, dealID)
	exec(t, pool, `UPDATE listings SET status = 'sold' WHERE id = (SELECT listing_id FROM deals WHERE id = $1)`, dealID)
	d, err := repos.GetDeal(ctx, pool, dealID)
	if err != nil {
		t.Fatal(err)
	}
	if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return repos.TransferProductOwnership(ctx, tx, d) }); err != nil {
		t.Fatal(err)
	}
}

// signedNDA stores a built-in NDA signature on a listing.
func signedNDA(t *testing.T, pool *pgxpool.Pool, product, listing, signer uuid.UUID, status string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO nda_signatures (product_id, listing_id, signer_id, kind, agreement_text, signed_name, status)
		VALUES ($1, $2, $3, 'builtin', 'text', 'Signer', $4) RETURNING id`, product, listing, signer, status).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// handedOver is a product n.seller sold to n.buyer, with n.other as a losing
// bidder who signed the NDA and was let into a folder.
type handedOver struct {
	negotiation
	room   *DataRoomService
	deal   uuid.UUID
	folder models.DataRoomFolder // "Handed over", nda level, one file from the seller
	signed uuid.UUID
}

func newSold(t *testing.T) handedOver {
	t.Helper()
	n := newNegotiation(t, "Handed")
	pool, ctx := n.offers.pool, t.Context()
	endEarlyAccess(t, pool, n.listing)
	f := handedOver{negotiation: n, room: NewDataRoomService(pool, storage.NewLocal(t.TempDir()))}
	exec(t, pool, `UPDATE products SET nda_mode = 'builtin', nda_hidden = '{financials}' WHERE id = $1`, n.product)
	f.signed = signedNDA(t, pool, n.product, n.listing, n.other, "approved")
	if _, err := n.offers.MakeOffer(ctx, n.other, n.listing, MakeOfferInput{AmountCents: 150_000, Message: "For the seller only"}); err != nil {
		t.Fatal(err)
	}
	dr, err := f.room.AddFolder(ctx, n.seller, n.product, FolderInput{Name: "Handed over", Access: "nda"})
	if err != nil {
		t.Fatal(err)
	}
	if dr, err = f.room.UploadFile(ctx, n.seller, n.product, folderNamed(t, dr, "Handed over").ID, "old.pdf", tinyPDF(t)); err != nil {
		t.Fatal(err)
	}
	f.folder = folderNamed(t, dr, "Handed over")
	if _, err := f.room.Grant(ctx, n.seller, n.product, f.folder.ID, n.other); err != nil {
		t.Fatal(err)
	}
	ref, err := n.offers.MakeOffer(ctx, n.buyer, n.listing, MakeOfferInput{AmountCents: 200_000})
	if err != nil {
		t.Fatal(err)
	}
	if f.deal, err = n.offers.Accept(ctx, n.seller, ref.ID, AcceptOfferInput{Signing: esigned("Seller")}); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `UPDATE listings SET reserve_price_cents = asking_price_cents + 12345 WHERE id = $1`, n.listing)
	completeSale(t, pool, f.deal)
	return f
}

// The seller's negotiations stay theirs when the product changes hands.
func TestNewOwnerDoesNotSeeTheSellersRecords(t *testing.T) {
	f := newSold(t)
	ctx := t.Context()
	ndas := NewNDAService(f.offers.pool, slog.Default())

	if got, err := f.offers.ReceivedOffers(ctx, f.buyer); err != nil || len(got) != 0 {
		t.Errorf("new owner's received offers = %d, %v; want none", len(got), err)
	}
	if got, err := f.offers.ReceivedOffers(ctx, f.seller); err != nil || len(got) != 2 {
		t.Errorf("seller's received offers = %d, %v; want 2", len(got), err)
	}
	if got, err := ndas.ForSeller(ctx, f.buyer); err != nil || len(got) != 0 {
		t.Errorf("new owner's NDA signatures = %d, %v; want none", len(got), err)
	}
	if got, err := ndas.ForSeller(ctx, f.seller); err != nil || len(got) != 1 {
		t.Errorf("seller's NDA signatures = %d, %v; want 1", len(got), err)
	}
	if _, err := ndas.SignedDocument(ctx, f.buyer, f.signed); err == nil {
		t.Error("the new owner opened an NDA signed for the seller")
	}
	if got, err := f.studio.Listings(ctx, f.buyer); err != nil || len(got) != 0 {
		t.Errorf("new owner's listing history = %d, %v; want none", len(got), err)
	}
	if got, err := f.studio.Listings(ctx, f.seller); err != nil || len(got) != 1 {
		t.Errorf("seller's listing history = %d, %v; want 1", len(got), err)
	}
	p, err := f.studio.Product(ctx, f.buyer, f.product)
	if err != nil {
		t.Fatal(err)
	}
	if p.Listing != nil && p.Listing.ReservePriceCents != nil {
		t.Error("the new owner's Studio shows the seller's hidden minimum price")
	}
}

func TestNewOwnersRoomLeavesOutTheSellersBuyers(t *testing.T) {
	f := newSold(t)
	pool, ctx := f.offers.pool, t.Context()
	var q uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO dd_questions (product_id, deal_id, asked_by, question, created_at)
		VALUES ($1, $2, $3, 'Asked of the seller', now() - interval '1 day') RETURNING id`, f.product, f.deal, f.buyer).Scan(&q); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `INSERT INTO data_room_events (file_id, user_id, action, created_at) VALUES ($1, $2, 'view', now() - interval '1 day')`,
		f.folder.Files[0].ID, f.other)
	exec(t, pool, `INSERT INTO data_room_visits (user_id, product_id, last_seen_at) VALUES ($1, $2, now() - interval '1 day')`, f.other, f.product)

	room, err := f.room.Studio(ctx, f.buyer, f.product)
	if err != nil {
		t.Fatal(err)
	}
	if len(room.Questions) != 0 {
		t.Errorf("questions asked of the seller = %d; want none", len(room.Questions))
	}
	if len(room.Activity) != 0 {
		t.Errorf("activity from before the sale = %+v; want none", room.Activity)
	}
	if len(room.Candidates) != 0 {
		t.Errorf("the seller's contacts = %+v; want none", room.Candidates)
	}
	if got := folderNamed(t, room, "Handed over"); len(got.Files) != 1 || len(got.Grants) != 0 {
		t.Errorf("handed-over folder: %d files, %d of the seller's grants; want 1 and 0", len(got.Files), len(got.Grants))
	}
	if _, err := f.room.Answer(ctx, f.buyer, q, "Answered by the asker", nil); err == nil {
		t.Error("the new owner answered a question that was asked of the seller")
	}
	// The question stays in the deal room of the sale, for both of them.
	for _, id := range []uuid.UUID{f.seller, f.buyer} {
		if dr, err := f.room.Deal(ctx, id, f.deal); err != nil || len(dr.Questions) != 1 {
			t.Errorf("deal room questions = %d, %v; want 1", len(dr.Questions), err)
		}
	}
}

func TestTheNewOwnersFilesAreTheirs(t *testing.T) {
	f := newSold(t)
	ctx := t.Context()
	add := func(folder, access, file string) uuid.UUID {
		t.Helper()
		dr, err := f.room.AddFolder(ctx, f.buyer, f.product, FolderInput{Name: folder, Access: access})
		if err != nil {
			t.Fatal(err)
		}
		if dr, err = f.room.UploadFile(ctx, f.buyer, f.product, folderNamed(t, dr, folder).ID, file, tinyPDF(t)); err != nil {
			t.Fatal(err)
		}
		return folderNamed(t, dr, folder).Files[0].ID
	}
	private := add("Private", "seller_only", "secret.pdf")
	later := add("Later", "nda", "later.pdf")
	dr, err := f.room.UploadFile(ctx, f.buyer, f.product, f.folder.ID, "new-in-old-folder.pdf", tinyPDF(t))
	if err != nil {
		t.Fatal(err)
	}
	var mixed uuid.UUID
	for _, file := range folderNamed(t, dr, "Handed over").Files {
		if file.Name == "new-in-old-folder.pdf" {
			mixed = file.ID
		}
	}

	for name, id := range map[string]uuid.UUID{"private": private, "nda folder": later, "old folder": mixed} {
		if _, _, _, err := f.room.OpenFile(ctx, f.seller, id, false); err == nil {
			t.Errorf("the former seller opened the new owner's file (%s)", name)
		}
		// Approved, and granted the old folder, by the seller, not by the new owner.
		if _, _, _, err := f.room.OpenFile(ctx, f.other, id, false); err == nil {
			t.Errorf("the seller's NDA signer opened the new owner's file (%s)", name)
		}
		if _, _, _, err := f.room.OpenFile(ctx, f.buyer, id, false); err != nil {
			t.Errorf("the new owner can't open their own file (%s): %v", name, err)
		}
	}
	// What the seller disclosed stays open to them, and is all their deal room shows.
	if _, _, _, err := f.room.OpenFile(ctx, f.seller, f.folder.Files[0].ID, false); err != nil {
		t.Errorf("the seller can't open what they disclosed: %v", err)
	}
	room, err := f.room.Deal(ctx, f.seller, f.deal)
	if err != nil {
		t.Fatal(err)
	}
	for _, folder := range room.Folders {
		if folder.Name == "Later" {
			t.Error("the seller's deal room lists a folder the new owner made")
		}
		if folder.Name == "Handed over" && len(folder.Files) != 1 {
			t.Errorf("the seller's deal room lists %d files in the old folder; want 1", len(folder.Files))
		}
	}
	// The new owner can let the same person in themselves.
	if _, err := f.room.Grant(ctx, f.buyer, f.product, f.folder.ID, f.other); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := f.room.OpenFile(ctx, f.other, mixed, false); err != nil {
		t.Errorf("a grant from the new owner doesn't work: %v", err)
	}
}

func TestPlausibleAfterASaleBelongsToWhoConnectedIt(t *testing.T) {
	f := newSold(t)
	pool, ctx := f.offers.pool, t.Context()
	s := NewTrafficService(pool, nil, nil, nil)
	connect := func(at string) {
		t.Helper()
		if err := repos.ConnectTrafficSource(ctx, pool, f.product, "plausible", uuid.NewString()+".example", "sealed"); err != nil {
			t.Fatal(err)
		}
		exec(t, pool, `UPDATE product_sources SET connected_at = now() + $2::interval WHERE product_id = $1 AND kind = 'plausible'`, f.product, at)
	}
	connect("1 minute") // the new owner's own key
	if err := s.heldSellerTraffic(ctx, f.product); err != nil {
		t.Errorf("the new owner can't replace their own key: %v", err)
	}
	if err := s.DisconnectPlausible(ctx, f.seller, f.product); err == nil {
		t.Error("the former seller disconnected the new owner's Plausible")
	}
	if err := s.DisconnectPlausible(ctx, f.buyer, f.product); err != nil {
		t.Errorf("the new owner can't disconnect their own Plausible: %v", err)
	}
	connect("-1 day") // the seller's key, from before the sale
	if err := s.heldSellerTraffic(ctx, f.product); err == nil {
		t.Error("the new owner connected over the seller's key")
	}
	if err := s.DisconnectPlausible(ctx, f.buyer, f.product); err == nil {
		t.Error("the new owner disconnected the seller's Plausible")
	}
	p, err := f.studio.Product(ctx, f.buyer, f.product)
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range p.Sources {
		if src.Kind == "plausible" {
			t.Error("the new owner's Studio lists the seller's Plausible connection")
		}
	}
	if err := s.DisconnectPlausible(ctx, f.seller, f.product); err != nil {
		t.Errorf("the seller can't disconnect their own Plausible: %v", err)
	}
}

func TestNewOwnerDoesNotGetTheSellersValuationReport(t *testing.T) {
	f := newSold(t)
	pool, ctx := f.offers.pool, t.Context()
	exec(t, pool, `INSERT INTO valuation_reports (product_id, owner_id, model_version, payload) VALUES ($1, $2, 'v1', '{"category":"sellers-report"}')`, f.product, f.seller)
	t.Cleanup(func() {
		exec(t, pool, `DELETE FROM valuation_reports WHERE product_id = $1`, f.product)
		exec(t, pool, `DELETE FROM entitlements WHERE user_id = ANY($1)`, []uuid.UUID{f.seller, f.buyer})
	})
	// The seller's paid plan included the report. It isn't the new owner's plan.
	var ent uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO entitlements (user_id, product_key, subject_type, subject_id, source)
		VALUES ($1, 'dd_review', 'listing', $2, 'admin') RETURNING id`, f.seller, f.product).Scan(&ent); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `UPDATE listings SET plan = 'premium', plan_entitlement_id = $2 WHERE id = $1`, f.listing, ent)
	svc := NewAddOnService(pool, NewValuationService(pool, nil, ""), f.room, nil)
	_, err := svc.Report(ctx, f.buyer, f.product)
	wantCode(t, err, CodeReportNotPurchased)

	exec(t, pool, `INSERT INTO product_metrics (product_id, period, source, mrr_cents, revenue_cents) VALUES ($1, date_trunc('month', now())::date, 'self_reported', 100000, 100000)`, f.product)
	// Buying it gets them a report of their own, not the seller's.
	exec(t, pool, `INSERT INTO entitlements (user_id, product_key, subject_type, subject_id, source)
		VALUES ($1, 'valuation_report', 'listing', $2, 'admin')`, f.buyer, f.product)
	r, err := svc.Report(ctx, f.buyer, f.product)
	if err != nil {
		t.Fatal(err)
	}
	if r.CreatedAt.Before(time.Now().Add(-time.Minute)) || r.Payload.ModelVersion == "" {
		t.Errorf("report = %+v; want a new one", r)
	}
	var owner uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT owner_id FROM valuation_reports WHERE id = $1`, r.ID).Scan(&owner); err != nil || owner != f.buyer {
		t.Errorf("report belongs to %s, %v; want the new owner", owner, err)
	}
}

func TestDeleteProductWithAValuationReport(t *testing.T) {
	n := newNegotiation(t, "Delme")
	exec(t, n.offers.pool, `INSERT INTO valuation_reports (product_id, owner_id, model_version, payload) VALUES ($1, $2, 'v1', '{}')`, n.product, n.seller)
	if err := n.studio.DeleteProduct(t.Context(), n.seller, n.product); err != nil {
		t.Fatalf("delete: %v", err)
	}
}

// An NDA signed before the sale still gets its copies, made after it.
func TestNDACopyIsMadeAfterTheSale(t *testing.T) {
	n := newNegotiation(t, "Latecopy")
	pool, ctx := n.offers.pool, t.Context()
	endEarlyAccess(t, pool, n.listing)
	if _, err := NewStudioService(pool).SetNDA(ctx, n.seller, n.product, models.NDABuiltin, []string{"identity"}); err != nil {
		t.Fatal(err)
	}
	ndas := NewNDAService(pool, nil)
	if err := ndas.Sign(ctx, n.listing, n.other, shownNDA(t, ndas, n.listing, esigned("Other Buyer"))); err != nil {
		t.Fatal(err)
	}
	ref, err := n.offers.MakeOffer(ctx, n.buyer, n.listing, MakeOfferInput{AmountCents: 200_000})
	if err != nil {
		t.Fatal(err)
	}
	deal, err := n.offers.Accept(ctx, n.seller, ref.ID, AcceptOfferInput{Signing: esigned("Seller")})
	if err != nil {
		t.Fatal(err)
	}
	completeSale(t, pool, deal)
	executed := NewExecutedDocumentService(pool, nil, storage.NewLocal(t.TempDir()))
	generate(t, executed, 1, n.other)
	if got := documentsOf(t, executed, n.other)[models.ExecutedNDA]; got.NDASignatureID == nil {
		t.Error("the signer has no copy")
	}
}
