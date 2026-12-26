package service

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/escrowcom"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/storage"
)

func TestOwnershipTransfersOnRelease(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	fake := newFakeEscrowCom()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)

	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	dealID := dealAwaitingFunding(t, pool, seller, buyer, 800_000, "USD")

	var productID, listingID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT listing_id FROM deals WHERE id = $1`, dealID).Scan(&listingID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT product_id FROM listings WHERE id = $1`, listingID).Scan(&productID); err != nil {
		t.Fatal(err)
	}

	data := NewDataRoomService(pool, storage.New(t.TempDir(), nil))
	room, err := data.Studio(ctx, seller, productID)
	if err != nil {
		t.Fatal(err)
	}
	financials := folderNamed(t, room, "Financials")
	if room, err = data.UpdateFolder(ctx, seller, productID, financials.ID, FolderPatch{Access: strPtr(models.AccessLOI)}); err != nil {
		t.Fatal(err)
	}
	financials = folderNamed(t, room, "Financials")
	if room, err = data.UploadFile(ctx, seller, productID, financials.ID, "notes.png", pngBytes); err != nil {
		t.Fatal(err)
	}
	financials = folderNamed(t, room, "Financials")
	if len(financials.Files) != 1 {
		t.Fatalf("files = %d", len(financials.Files))
	}
	fileID := financials.Files[0].ID

	inst := time.Now().UnixNano()
	repoID := inst + 1
	if _, err := pool.Exec(ctx, `
		INSERT INTO github_installations (id, user_id, account_login, account_type)
		VALUES ($1, $2, 'seller-gh', 'User')`, inst, seller); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO product_repos (product_id, installation_id, repo_id, full_name, private)
		VALUES ($1, $2, $3, 'seller-gh/app', true)`, productID, inst, repoID); err != nil {
		t.Fatal(err)
	}
	token := "sealed-seller-token"
	if _, err := pool.Exec(ctx, `
		INSERT INTO product_sources (product_id, kind, external_ref, access_token_enc)
		VALUES ($1, 'stripe', $2, $3)`, productID, "acct_"+productID.String(), token); err != nil {
		t.Fatal(err)
	}

	deals := NewDealService(pool)
	escrow := NewEscrowService(pool, escrowcom.New("api@productexit.test", "113;key", srv.URL), deals, EscrowOptions{})
	d, err := escrow.Start(ctx, buyer, dealID)
	if err != nil {
		t.Fatal(err)
	}
	txID := d.Escrow.TransactionID
	fake.agree(txID)
	fake.setAsset(txID, map[string]any{"secured": true})
	if d, err = escrow.Refresh(ctx, seller, dealID); err != nil || d.Status != models.DealHandover {
		t.Fatalf("funding: %v %s", err, d.Status)
	}
	fake.setAsset(txID, map[string]any{"secured": true, "disbursed_to_beneficiary": true})
	if d, err = escrow.Refresh(ctx, seller, dealID); err != nil || d.Status != models.DealCompleted {
		t.Fatalf("release: %v %s", err, d.Status)
	}

	var owner, former uuid.UUID
	var listingStatus, storedToken string
	var reposLeft, installs int
	if err := pool.QueryRow(ctx, `
		SELECT p.owner_id, p.former_owner_id, l.status,
		       (SELECT count(*)::int FROM product_repos WHERE product_id = p.id),
		       (SELECT count(*)::int FROM github_installations WHERE id = $2),
		       (SELECT access_token_enc FROM product_sources WHERE product_id = p.id AND kind = 'stripe')
		  FROM products p JOIN listings l ON l.id = $3
		 WHERE p.id = $1`, productID, inst, listingID).
		Scan(&owner, &former, &listingStatus, &reposLeft, &installs, &storedToken); err != nil {
		t.Fatal(err)
	}
	if owner != buyer || former != seller || listingStatus != models.ListingSold || reposLeft != 0 || installs != 1 || storedToken != token {
		t.Fatalf("owner=%s former=%s status=%s repos=%d installs=%d token=%q", owner, former, listingStatus, reposLeft, installs, storedToken)
	}

	var audits int
	var from, to string
	if err := pool.QueryRow(ctx, `
		SELECT count(*)::int, min(data->>'from'), min(data->>'to')
		  FROM audit_log
		 WHERE entity = 'deal' AND entity_id = $1 AND action = 'deal.ownership_transferred'`, dealID.String()).
		Scan(&audits, &from, &to); err != nil {
		t.Fatal(err)
	}
	if audits != 1 || from != seller.String() || to != buyer.String() {
		t.Fatalf("audit count=%d from=%s to=%s", audits, from, to)
	}
	if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		return repos.TransferProductOwnership(ctx, tx, d)
	}); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		SELECT count(*)::int FROM audit_log
		 WHERE entity = 'deal' AND entity_id = $1 AND action = 'deal.ownership_transferred'`, dealID.String()).Scan(&audits); err != nil || audits != 1 {
		t.Fatalf("replay audits=%d err=%v", audits, err)
	}

	studio := NewStudioService(pool)
	if _, err := studio.Product(ctx, seller, productID); err == nil {
		t.Fatal("former seller still opens Studio")
	} else {
		wantCode(t, err, "NOT_FOUND")
	}
	name := "Renamed"
	if _, err := studio.UpdateProduct(ctx, seller, productID, UpdateProductInput{Name: &name}); err == nil {
		t.Fatal("former seller edited the product")
	} else {
		wantCode(t, err, "NOT_FOUND")
	}
	archived, err := studio.Archive(ctx, seller)
	if err != nil || len(archived) != 1 || archived[0].ID != productID {
		t.Fatalf("archive = %+v err=%v", archived, err)
	}
	if got := archived[0]; got.SalePriceCents == nil || *got.SalePriceCents != d.AmountCents || got.SaleCurrency == nil || *got.SaleCurrency != d.Currency {
		t.Fatalf("archive sale price = %v %v, want %d %s", got.SalePriceCents, got.SaleCurrency, d.AmountCents, d.Currency)
	}
	boughtCards, err := studio.Products(ctx, buyer)
	if err != nil || len(boughtCards) != 1 || boughtCards[0].SalePriceCents != nil {
		t.Fatalf("the new owner's product carries the sale: %+v err=%v", boughtCards, err)
	}
	copy, err := studio.ArchiveProduct(ctx, seller, productID)
	if err != nil || copy.ContentEditable || copy.Name != "Msgtest" {
		t.Fatalf("archive product editable=%v name=%q err=%v", copy.ContentEditable, copy.Name, err)
	}
	if copy.SalePriceCents == nil || *copy.SalePriceCents != d.AmountCents || copy.SaleCurrency == nil || *copy.SaleCurrency != d.Currency {
		t.Fatalf("archived product sale price = %v %v", copy.SalePriceCents, copy.SaleCurrency)
	}
	var prompted bool
	for _, src := range copy.Sources {
		if src.Kind == "stripe" && src.PromptDisconnect && src.ExternalRef != "" {
			prompted = true
		}
	}
	if !prompted {
		t.Fatalf("seller archive sources = %+v", copy.Sources)
	}
	if _, err := studio.ArchiveProduct(ctx, buyer, productID); err == nil {
		t.Fatal("buyer can open the seller archive")
	} else {
		wantCode(t, err, "NOT_FOUND")
	}

	owned, err := studio.Product(ctx, buyer, productID)
	if err != nil || owned.ContentEditable {
		t.Fatalf("buyer product editable=%v err=%v", owned.ContentEditable, err)
	}
	for _, src := range owned.Sources {
		if src.Kind == "stripe" || src.Kind == "paddle" || src.Kind == "lemon_squeezy" || src.Kind == "dodo_payments" {
			t.Fatalf("buyer sees the seller's revenue source: %+v", src)
		}
	}
	if _, err := studio.Relist(ctx, buyer, productID); err == nil {
		t.Fatal("buyer relisted a sold product")
	} else {
		wantSoldProduct(t, err)
	}

	rev := NewRevenueService(pool, mapSettings{}, plainSealer{}, nil, RevenueOptions{})
	if err := rev.DisconnectStripe(ctx, buyer, productID); err == nil {
		t.Fatal("buyer disconnected the seller's Stripe token")
	} else {
		wantCode(t, err, "NOT_FOUND")
	}
	if err := pool.QueryRow(ctx, `SELECT access_token_enc FROM product_sources WHERE product_id = $1 AND kind = 'stripe'`, productID).Scan(&storedToken); err != nil || storedToken != token {
		t.Fatalf("token after buyer disconnect = %q err=%v", storedToken, err)
	}

	dealRoom, err := data.Deal(ctx, seller, dealID)
	if err != nil {
		t.Fatal(err)
	}
	if folderNamed(t, dealRoom, "Financials").Name != "Financials" {
		t.Fatal("seller lost the completed deal room")
	}
	body, _, _, err := data.OpenFile(ctx, seller, fileID, false)
	if err != nil || len(body) == 0 {
		t.Fatalf("seller open file: %v len=%d", err, len(body))
	}
	if _, err := data.Studio(ctx, seller, productID); err == nil {
		t.Fatal("former seller still manages the data room")
	} else {
		wantCode(t, err, "NOT_FOUND")
	}
	buyerRoom, err := data.Studio(ctx, buyer, productID)
	if err != nil || folderNamed(t, buyerRoom, "Financials").Name == "" {
		t.Fatalf("buyer data room: %v", err)
	}
}
