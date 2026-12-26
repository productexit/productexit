package service

import (
	"testing"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/storage"
)

// Files the seller never shared, and older versions, don't open to the buyer
// because they now own the product; the seller keeps them.
func TestNewOwnerDoesNotGetUnsharedFiles(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	n := newNegotiation(t, "Unshared")
	endEarlyAccess(t, pool, n.listing)
	room := NewDataRoomService(pool, storage.NewLocal(t.TempDir()))
	exec(t, pool, `UPDATE products SET nda_mode = 'builtin' WHERE id = $1`, n.product)
	add := func(name, access string) models.DataRoomFolder {
		t.Helper()
		dr, err := room.AddFolder(ctx, n.seller, n.product, FolderInput{Name: name, Access: access})
		if err != nil {
			t.Fatal(err)
		}
		if dr, err = room.UploadFile(ctx, n.seller, n.product, folderNamed(t, dr, name).ID, name+".pdf", tinyPDF(t)); err != nil {
			t.Fatal(err)
		}
		return folderNamed(t, dr, name)
	}
	private, granted, shared := add("Private", models.AccessSellerOnly), add("Granted", models.AccessSellerOnly), add("Shared", models.AccessNDA)
	add("Serious", models.AccessLOI) // this sale has no letter of intent
	if _, err := room.Grant(ctx, n.seller, n.product, granted.ID, n.buyer); err != nil {
		t.Fatal(err)
	}
	oldVersion := shared.Files[0].ID
	if _, err := room.ReplaceFile(ctx, n.seller, n.product, oldVersion, "Shared v2.pdf", tinyPDF(t)); err != nil {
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

	dr, err := room.Studio(ctx, n.buyer, n.product)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]int{"Private": 0, "Granted": 1, "Shared": 1, "Serious": 0} {
		f := folderNamed(t, dr, name)
		if len(f.Files) != want {
			t.Errorf("%s: the new owner sees %d files, want %d", name, len(f.Files), want)
		}
		for _, file := range f.Files {
			if len(file.Versions) != 0 {
				t.Errorf("%s: the new owner sees older versions", name)
			}
		}
	}
	// Opening the folder up doesn't open the seller's files either.
	access := models.AccessNDA
	if _, err := room.UpdateFolder(ctx, n.buyer, n.product, private.ID, FolderPatch{Access: &access}); err != nil {
		t.Fatal(err)
	}
	for name, id := range map[string]uuid.UUID{"unshared": private.Files[0].ID, "older version": oldVersion} {
		if _, _, _, err := room.OpenFile(ctx, n.buyer, id, false); err == nil {
			t.Errorf("%s: the new owner opened it", name)
		}
		_, err := room.DeleteFile(ctx, n.buyer, n.product, id)
		wantCode(t, err, "NOT_FOUND")
		if _, _, _, err := room.OpenFile(ctx, n.seller, id, false); err != nil {
			t.Errorf("%s: the seller lost it: %v", name, err)
		}
	}
	_, err = room.DeleteFolder(ctx, n.buyer, n.product, private.ID)
	wantCode(t, err, "CONFLICT")
}

// The seller's archive stops at the sale.
func TestArchiveLeavesOutTheBuyersFigures(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	product, _, seller, buyer := soldWithSellerStripe(t, pool, false)
	exec(t, pool, `UPDATE products SET ownership_transferred_at = now() - interval '70 days' WHERE id = $1`, product)
	exec(t, pool, `UPDATE product_sources SET connected_at = now() - interval '100 days' WHERE product_id = $1`, product)
	exec(t, pool, `UPDATE product_metrics SET period = (date_trunc('month', now() - interval '70 days') - interval '1 month')::date WHERE product_id = $1`, product)
	exec(t, pool, `INSERT INTO product_metrics (product_id, period, source, mrr_cents, revenue_cents, paying_customers)
		VALUES ($1, date_trunc('month', now())::date, 'paddle', 777777, 777777, 99)`, product)

	studio := NewStudioService(pool)
	mine, err := studio.Product(ctx, buyer, product)
	if err != nil || mine.MRRCents == nil || *mine.MRRCents != 777_777 {
		t.Fatalf("the owner's MRR = %v, %v", mine.MRRCents, err)
	}
	old, err := studio.ArchiveProduct(ctx, seller, product)
	if err != nil {
		t.Fatal(err)
	}
	if old.MRRCents == nil || *old.MRRCents != 100_000 || old.Stats.MRRCents == nil || *old.Stats.MRRCents != 100_000 ||
		old.Stats.PayingCustomers == nil || *old.Stats.PayingCustomers != 40 || old.SuggestedRange != nil {
		t.Fatalf("archive = MRR %v, stats %+v, range %v", old.MRRCents, old.Stats, old.SuggestedRange)
	}
}
