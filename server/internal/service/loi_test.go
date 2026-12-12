package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

func TestLOITextSaysWhatIsBinding(t *testing.T) {
	text := LOIText(LOITerms{
		BuyerName: "Buyer", SellerName: "Seller", ProductName: "Widget", Reference: "SLB-1",
		Amount: "$50,000.00", Payment: "Cash at close", Assets: "The repo",
		DDDays: 21, ExclusivityDays: 21, TargetClose: "March 1, 2027", SupportDays: 14,
		GoverningLaw: "Delaware",
	})
	for _, want := range []string{"NOT BINDING", "EXCLUSIVITY", "CONFIDENTIALITY", "COSTS", "GOVERNING LAW", "Governing law: Delaware.", "version 2"} {
		if !strings.Contains(text, want) {
			t.Errorf("letter of intent missing %q", want)
		}
	}
}

func TestLOIAndExclusivity(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	offers := NewOfferService(pool)
	deals := NewDealService(pool)

	seller, buyer, other, outsider := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer"), newUser(t, pool, "Other"), newUser(t, pool, "Outsider")
	cleanupUsers(t, pool, seller, buyer, other, outsider)

	// Below the threshold, and without the listing flag, the seller still signs the handover contract.
	plain := publishedListing(t, pool, seller, "published")
	small, err := offers.MakeOffer(ctx, buyer, plain, MakeOfferInput{AmountCents: 200_000})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := offers.Accept(ctx, seller, small.ID, AcceptOfferInput{}); err == nil {
		t.Fatal("a small offer still needs the handover signature")
	}

	listing := publishedListing(t, pool, seller, "published")
	var productID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT product_id FROM listings WHERE id = $1`, listing).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	yes := true
	if _, err := NewStudioService(pool).UpdateListing(ctx, seller, productID, UpdateListingInput{UseLOI: &yes}); err != nil {
		t.Fatal(err)
	}

	ref, err := offers.MakeOffer(ctx, buyer, listing, MakeOfferInput{AmountCents: 400_000})
	if err != nil {
		t.Fatal(err)
	}
	otherRef, err := offers.MakeOffer(ctx, other, listing, MakeOfferInput{AmountCents: 350_000})
	if err != nil {
		t.Fatal(err)
	}
	dealID, err := offers.Accept(ctx, seller, ref.ID, AcceptOfferInput{})
	if err != nil {
		t.Fatalf("a letter of intent does not need a signature at accept: %v", err)
	}
	room, err := deals.Get(ctx, seller, dealID)
	if err != nil || !room.UsesLOI || room.Status != models.DealLOI || room.LOI == nil {
		t.Fatalf("opened deal = status %s usesLoi %v err %v", room.Status, room.UsesLOI, err)
	}
	var otherStatus string
	var paused *time.Time
	if err := pool.QueryRow(ctx, `SELECT status, paused_at FROM offers WHERE id = $1`, otherRef.ID).Scan(&otherStatus, &paused); err != nil {
		t.Fatal(err)
	}
	if otherStatus != models.OfferPending || paused != nil {
		t.Fatalf("other offer = %s paused %v, want pending and unpaused until the letter is signed", otherStatus, paused)
	}

	closeOn := time.Now().UTC().AddDate(0, 0, 40).Format("2006-01-02")
	draft := LOIInput{
		AmountCents: 400_000, Assets: "The repo", DDDays: 21, ExclusivityDays: 14,
		TargetClose: closeOn, SupportDays: 10, Conditions: "Board approval", GoverningLaw: "Delaware",
	}
	if _, err := deals.EditLOI(ctx, seller, dealID, draft); err != nil {
		t.Fatal(err)
	}
	if _, err := deals.EditLOI(ctx, buyer, dealID, draft); err != nil {
		t.Fatal(err)
	}
	var edits int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM deal_events WHERE deal_id = $1 AND kind = 'loi_edited'`, dealID).Scan(&edits); err != nil {
		t.Fatal(err)
	}
	if edits != 1 {
		t.Fatalf("identical edit wrote %d events, want 1", edits)
	}

	if _, err := deals.SignLOI(ctx, buyer, dealID, shownLOI(t, pool, buyer, dealID, esigned("Buyer Name"))); err != nil {
		t.Fatal(err)
	}
	room, err = deals.SignLOI(ctx, seller, dealID, shownLOI(t, pool, seller, dealID, esigned("Seller Name")))
	if err != nil || room.Status != models.DealDueDiligence || room.ExclusivityEndsAt == nil || room.DDEndsAt == nil {
		t.Fatalf("signed = %s err %v", room.Status, err)
	}
	var body string
	if err := pool.QueryRow(ctx, `SELECT body FROM deal_agreements WHERE deal_id = $1 AND kind = 'loi'`, dealID).Scan(&body); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "NOT BINDING") || !strings.Contains(body, "Buyer Name") || !strings.Contains(body, "Seller Name") {
		t.Fatalf("frozen letter = %s", body)
	}
	if err := pool.QueryRow(ctx, `SELECT status, paused_at FROM offers WHERE id = $1`, otherRef.ID).Scan(&otherStatus, &paused); err != nil {
		t.Fatal(err)
	}
	if otherStatus != models.OfferPending || paused == nil {
		t.Fatalf("other offer after signing = %s paused %v", otherStatus, paused)
	}
	exec(t, pool, `UPDATE offers SET expires_at = now() - interval '1 day' WHERE id = $1`, otherRef.ID)
	if _, err := offers.ExpireDue(ctx); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT status FROM offers WHERE id = $1`, otherRef.ID).Scan(&otherStatus); err != nil || otherStatus != models.OfferPending {
		t.Fatalf("paused offer status = %s err %v", otherStatus, err)
	}
	detail, err := NewListingService(pool).Detail(ctx, listing, nil)
	if err != nil || !detail.UnderLOI {
		t.Fatalf("under LOI = %v err %v", detail.UnderLOI, err)
	}

	var sigID uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO nda_signatures (product_id, listing_id, signer_id, kind, agreement_text, signed_name, status)
		VALUES ($1, $2, $3, 'builtin', 'nda', 'Outsider', 'pending') RETURNING id`,
		productID, listing, outsider).Scan(&sigID); err != nil {
		t.Fatal(err)
	}
	if _, err := NewNDAService(pool, nil).Decide(ctx, seller, sigID, true); err == nil {
		t.Fatal("a new buyer cannot be approved during exclusivity")
	}
	if _, err := NewNDAService(pool, nil).Decide(ctx, seller, sigID, false); err != nil {
		t.Fatal(err)
	}

	extend := time.Now().UTC().AddDate(0, 0, 45).Format("2006-01-02")
	if _, err := deals.ProposeExclusivity(ctx, buyer, dealID, ExclusivityInput{EndsOn: extend, Signing: esigned("Buyer Name")}); err != nil {
		t.Fatal(err)
	}
	room, err = deals.Get(ctx, seller, dealID)
	if err != nil || room.OpenAmendment == nil || room.OpenAmendment.BuyerSignedAt == nil {
		t.Fatalf("open amendment = %+v err %v", room.OpenAmendment, err)
	}
	before := *room.ExclusivityEndsAt
	room, err = deals.SignExclusivity(ctx, seller, dealID, shownAmendment(t, pool, seller, dealID, esigned("Seller Name")))
	if err != nil || room.OpenAmendment != nil || room.ExclusivityEndsAt == nil || !room.ExclusivityEndsAt.After(before) {
		t.Fatalf("extended exclusivity = %v amendment %v err %v", room.ExclusivityEndsAt, room.OpenAmendment, err)
	}

	exec(t, pool, `UPDATE deals SET exclusivity_ends_at = now() + interval '2 days', exclusivity_reminded_3d_at = NULL, exclusivity_reminded_at = NULL WHERE id = $1`, dealID)
	if _, err := deals.RemindExclusivity(ctx); err != nil {
		t.Fatal(err)
	}
	var reminded3d, reminded bool
	if err := pool.QueryRow(ctx, `SELECT exclusivity_reminded_3d_at IS NOT NULL, exclusivity_reminded_at IS NOT NULL FROM deals WHERE id = $1`, dealID).Scan(&reminded3d, &reminded); err != nil {
		t.Fatal(err)
	}
	if !reminded3d || reminded {
		t.Fatalf("three-day reminder = %v, ended reminder = %v", reminded3d, reminded)
	}
	exec(t, pool, `UPDATE deals SET exclusivity_ends_at = now() - interval '1 hour', exclusivity_reminded_3d_at = NULL, exclusivity_reminded_at = NULL WHERE id = $1`, dealID)
	if _, err := deals.RemindExclusivity(ctx); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT exclusivity_reminded_3d_at IS NOT NULL, exclusivity_reminded_at IS NOT NULL FROM deals WHERE id = $1`, dealID).Scan(&reminded3d, &reminded); err != nil {
		t.Fatal(err)
	}
	if !reminded3d || !reminded {
		t.Fatalf("after exclusivity ended, stamps = 3d %v due %v", reminded3d, reminded)
	}
	// Put exclusivity back in the future so proceeding is the path under test, not a lapsed window.
	exec(t, pool, `UPDATE deals SET exclusivity_ends_at = now() + interval '14 days' WHERE id = $1`, dealID)

	if _, err := deals.Proceed(ctx, buyer, dealID); err != nil {
		t.Fatal(err)
	}
	room, err = deals.ConfirmProceed(ctx, seller, dealID)
	if err != nil || room.Status != models.DealAwaitingSignatures || room.SupportDays != 10 {
		t.Fatalf("proceeded = %s support %d err %v", room.Status, room.SupportDays, err)
	}
	if err := pool.QueryRow(ctx, `SELECT body FROM deal_agreements WHERE deal_id = $1 AND kind = 'asset_purchase'`, dealID).Scan(&body); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "$4,000") {
		t.Fatalf("purchase agreement missing the letter's price: %s", body)
	}
	for _, a := range room.Agreements {
		if a.Kind != models.AgreementNonCompeteSupport && a.Kind != models.AgreementLOI &&
			(!strings.Contains(a.Body, "Delaware") || a.BuyerSignedAt != nil) {
			t.Fatalf("%s did not take the letter's terms: %s", a.Kind, a.Body)
		}
	}
	if err := pool.QueryRow(ctx, `SELECT status FROM offers WHERE id = $1`, otherRef.ID).Scan(&otherStatus); err != nil || otherStatus != models.OfferDeclined {
		t.Fatalf("paused offer after proceeding = %s err %v", otherStatus, err)
	}

	// Walking away republishes the listing and resumes a paused offer. An auction listing ends.
	again := publishedListing(t, pool, seller, "published")
	exec(t, pool, `UPDATE listings SET use_loi = true WHERE id = $1`, again)
	left, err := offers.MakeOffer(ctx, buyer, again, MakeOfferInput{AmountCents: 300_000})
	if err != nil {
		t.Fatal(err)
	}
	waiting, err := offers.MakeOffer(ctx, other, again, MakeOfferInput{AmountCents: 280_000})
	if err != nil {
		t.Fatal(err)
	}
	leftDeal, err := offers.Accept(ctx, seller, left.ID, AcceptOfferInput{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := deals.EditLOI(ctx, seller, leftDeal, draft); err != nil {
		t.Fatal(err)
	}
	if _, err := deals.SignLOI(ctx, buyer, leftDeal, shownLOI(t, pool, buyer, leftDeal, esigned("Buyer Name"))); err != nil {
		t.Fatal(err)
	}
	if _, err := deals.SignLOI(ctx, seller, leftDeal, shownLOI(t, pool, seller, leftDeal, esigned("Seller Name"))); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `UPDATE listings SET listing_type = 'auction', reserve_price_cents = 1000000, auction_days = 7, ends_at = now() WHERE id = $1`, again)
	var expiresBefore *time.Time
	if err := pool.QueryRow(ctx, `SELECT expires_at FROM offers WHERE id = $1`, waiting.ID).Scan(&expiresBefore); err != nil {
		t.Fatal(err)
	}
	room, err = deals.WalkAway(ctx, buyer, leftDeal, "Changed my mind")
	if err != nil || room.Status != models.DealCancelled {
		t.Fatalf("walk away = %s err %v", room.Status, err)
	}
	var listingStatus string
	if err := pool.QueryRow(ctx, `SELECT status FROM listings WHERE id = $1`, again).Scan(&listingStatus); err != nil || listingStatus != models.ListingEnded {
		t.Fatalf("auction listing after walk away = %s err %v", listingStatus, err)
	}
	var expiresAfter *time.Time
	if err := pool.QueryRow(ctx, `SELECT status, paused_at, expires_at FROM offers WHERE id = $1`, waiting.ID).Scan(&otherStatus, &paused, &expiresAfter); err != nil {
		t.Fatal(err)
	}
	if otherStatus != models.OfferPending || paused != nil || expiresBefore == nil || expiresAfter == nil || !expiresAfter.After(*expiresBefore) {
		t.Fatalf("resumed offer = %s paused %v expires %v -> %v", otherStatus, paused, expiresBefore, expiresAfter)
	}
}

func TestLOIPaymentDescribesSellerNote(t *testing.T) {
	d := models.Deal{AmountCents: 10_000_000, Currency: "USD"}
	if got := loiPayment(d); got != "Cash at close" {
		t.Fatalf("no note: %q", got)
	}
	up := int64(6_000_000)
	d.UpfrontCents = &up
	got := loiPayment(d)
	if !strings.Contains(got, formatMoneyIn(up, "USD")) || !strings.Contains(got, formatMoneyIn(4_000_000, "USD")) || !strings.Contains(got, "seller note") {
		t.Fatalf("with note: %q", got)
	}
}
