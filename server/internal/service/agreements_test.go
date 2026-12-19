package service

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// emptyDeal is a deal as it was opened before every agreement had text.
func emptyDeal(t *testing.T, pool *pgxpool.Pool, seller, buyer uuid.UUID, saleType string) uuid.UUID {
	t.Helper()
	ctx := t.Context()
	listingID := publishedListing(t, pool, seller, models.ListingUnderOffer)
	var offerID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO offers (listing_id, buyer_id, amount_cents, currency, status)
		VALUES ($1, $2, 400000, 'USD', 'accepted') RETURNING id`, listingID, buyer).Scan(&offerID); err != nil {
		t.Fatal(err)
	}
	dealID, err := repos.CreateDeal(ctx, pool, repos.NewDeal{
		ListingID: listingID, OfferID: &offerID, BuyerID: buyer, SellerID: seller,
		AmountCents: 400_000, AskingPriceCents: 400_000, Currency: "USD", FeeBps: 500, InspectionDays: 7,
		SaleType: saleType,
	}, []repos.NewHandoverItem{{Kind: "github_repo", Code: "GH", Title: "GitHub repository"}})
	if err != nil {
		t.Fatal(err)
	}
	return dealID
}

func TestEmptyAgreementCannotBeSigned(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	seller, buyer := newUser(t, pool, "Seller Name"), newUser(t, pool, "Buyer Name")
	cleanupUsers(t, pool, seller, buyer)
	deals := NewDealService(pool)

	for _, saleType := range []string{models.SaleAsset, models.SaleShare} {
		dealID := emptyDeal(t, pool, seller, buyer, saleType)
		for _, kind := range models.AgreementKindsFor(saleType) {
			_, err := deals.SignAgreement(ctx, buyer, dealID, kind, shownAgreement(t, pool, dealID, kind, esigned("Buyer Name")))
			wantCode(t, err, "CONFLICT")
			if ok, err := repos.SignAgreement(ctx, pool, dealID, kind, true, "Buyer Name"); err != nil || ok {
				t.Fatalf("%s: the query signed an empty agreement: %v %v", kind, ok, err)
			}
		}
		var signed int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM deal_agreements
			WHERE deal_id = $1 AND buyer_signed_at IS NOT NULL`, dealID).Scan(&signed); err != nil || signed != 0 {
			t.Fatalf("signed = %d %v", signed, err)
		}

		// Opening the deal room writes the missing text, and then it can be signed.
		d, err := deals.Get(ctx, buyer, dealID)
		if err != nil {
			t.Fatal(err)
		}
		if len(d.Agreements) != len(models.AgreementKindsFor(saleType)) {
			t.Fatalf("agreements = %+v", d.Agreements)
		}
		for _, a := range d.Agreements {
			if a.Body == "" || strings.Contains(a.Body, "@") {
				t.Fatalf("%s %s body = %q", saleType, a.Kind, a.Body)
			}
		}
		if _, err := deals.SignAgreement(ctx, buyer, dealID, d.Agreements[0].Kind, shownAgreement(t, pool, dealID, d.Agreements[0].Kind, esigned("Buyer Name"))); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRepairVoidsSignaturesOnEmptyAgreements(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	seller, buyer := newUser(t, pool, "Seller Name"), newUser(t, pool, "Buyer Name")
	cleanupUsers(t, pool, seller, buyer)
	deals := NewDealService(pool)

	// Signed with no text and waiting for funding: sent back to be signed again.
	dealID := emptyDeal(t, pool, seller, buyer, models.SaleAsset)
	exec(t, pool, `UPDATE deal_agreements SET buyer_signed_at = now(), seller_signed_at = now() WHERE deal_id = $1`, dealID)
	exec(t, pool, `UPDATE deal_agreements SET body = 'Signed contract', buyer_signed_name = 'Buyer Name',
		seller_signed_name = 'Seller Name' WHERE deal_id = $1 AND kind = 'non_compete_support'`, dealID)
	exec(t, pool, `UPDATE deals SET status = 'awaiting_funding', agreements_signed_at = now() WHERE id = $1`, dealID)
	d, err := deals.Get(ctx, seller, dealID)
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != models.DealAwaitingSignatures || d.AgreementsSignedAt != nil {
		t.Fatalf("deal = %s %v", d.Status, d.AgreementsSignedAt)
	}
	for _, a := range d.Agreements {
		if a.Kind == models.AgreementNonCompeteSupport {
			if a.Body != "Signed contract" || a.BuyerSignedAt == nil || a.SellerSignedName != "Seller Name" {
				t.Fatalf("a signature on real text changed: %+v", a)
			}
		} else if a.Body == "" || a.BuyerSignedAt != nil || a.SellerSignedAt != nil {
			t.Fatalf("%s = %+v", a.Kind, a)
		}
	}
	var events int
	if _, err := deals.Get(ctx, buyer, dealID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM deal_events
		WHERE deal_id = $1 AND kind = 'agreements_reissued'`, dealID).Scan(&events); err != nil || events != 1 {
		t.Fatalf("events = %d %v", events, err)
	}
	for _, u := range []uuid.UUID{seller, buyer} {
		if got := len(outboxRows(t, pool, u, "deal_agreements_reissued")); got != 1 {
			t.Errorf("reissue emails = %d", got)
		}
	}

	// A funded deal is left exactly as it was.
	funded := emptyDeal(t, pool, seller, buyer, models.SaleAsset)
	exec(t, pool, `UPDATE deal_agreements SET buyer_signed_at = now(), seller_signed_at = now() WHERE deal_id = $1`, funded)
	exec(t, pool, `UPDATE deals SET status = 'handover_in_progress', funded_at = now() WHERE id = $1`, funded)
	d, err = deals.Get(ctx, buyer, funded)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range d.Agreements {
		if a.Body != "" || a.BuyerSignedAt == nil {
			t.Fatalf("funded deal changed: %+v", a)
		}
	}
}
