package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// signedFrom is a consented signature carrying where it came from.
func signedFrom(name, ip string) Signing {
	s := esigned(name)
	s.IP, s.UserAgent = ip, "agent of "+name
	return s
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// A template that gains a bracketed blank must add it to templatePlaceholders,
// or production would let it be signed unfilled.
func TestTemplatePlaceholdersAreListed(t *testing.T) {
	full := AgreementTerms{
		BuyerName: "B", SellerName: "S", ProductName: "P", Reference: "R", Price: "$1", InspectionDays: 7, SupportDays: 3,
		NonCompeteMonths: 2, Assets: "repo", HandoverItems: []string{"repo"}, FromLOI: true, Conditions: "c",
		GoverningLaw: "Delaware", TargetClose: "May 1, 2027", Jurisdiction: "Delaware", SellerNote: "Note.", Earnout: "Earnout.",
	}
	texts := []string{
		LOIText(LOITerms{}), AmendmentText("", "", "", "", "", "", ""), BuiltinNDAText(NDAParties{}),
		HandoverContract("", 0, 0),
	}
	for _, kind := range models.AllAgreementKinds {
		texts = append(texts, AgreementText(kind, AgreementTerms{}), AgreementText(kind, AgreementTerms{FromLOI: true}),
			AgreementText(kind, full))
	}
	// Not blanks: a sentence about brackets, and the signature lines of an unsigned letter.
	allowed := []string{"[SQUARE BRACKETS]", "[signature]", "[date]"}
	bracketed := regexp.MustCompile(`\[[^\[\]]*\]`)
	for _, text := range texts {
		for _, m := range bracketed.FindAllString(text, -1) {
			if !slices.Contains(allowed, m) && !hasPlaceholders(m) {
				t.Errorf("%s is in a template but not in the placeholder list", m)
			}
		}
	}
}

func TestHasPlaceholders(t *testing.T) {
	filledLOI := LOIText(LOITerms{
		BuyerName: "Ada [Acme]", SellerName: "Bo", ProductName: "Widget [Beta]", Reference: "PE-1", Amount: "$1",
		Assets: "[docs](https://example.com) and [1]", TargetClose: "May 1, 2027", GoverningLaw: "Delaware",
		Conditions: "[TBD] [Our own note] [PRICE list attached]",
	})
	for name, text := range map[string]string{
		"typed brackets and an unsigned letter": filledLOI,
		"a markdown link":                       "See [the schedule](https://example.com/a).",
		"the draft notice":                      "Text in [SQUARE BRACKETS] marks a point this document does not settle.",
		"the handover contract":                 HandoverContract("Widget", 30, 12),
		"a signed built-in NDA": BuiltinNDAText(NDAParties{
			Discloser: "Bo", Recipient: "Ada", ListingID: "l", ListingURL: "u", Date: "May 1, 2027"}),
	} {
		if hasPlaceholders(text) {
			t.Errorf("%s was taken for a template blank:\n%s", name, text)
		}
	}
	for _, kind := range []string{"asset_purchase", models.AgreementSharePurchase, "ip_assignment", "transition_services"} {
		if !hasPlaceholders(AgreementText(kind, AgreementTerms{})) {
			t.Errorf("%s should have blanks", kind)
		}
	}
	if !hasPlaceholders(LOIText(LOITerms{TargetClose: "May 1, 2027"})) {
		t.Error("a letter with no governing law has a blank")
	}
}

func TestSigningConsent(t *testing.T) {
	wantCode(t, Signing{SignedName: "A Name"}.checkConsent(), CodeESignConsentRequired)
	wantCode(t, Signing{ElectronicRecordsConsent: true, ConsentVersion: "old"}.checkConsent(), CodeESignConsentOutdated)
	if err := esigned("A Name").checkConsent(); err != nil {
		t.Fatal(err)
	}
}

func TestDealSignatureAudit(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	offers, deals := NewOfferService(pool), NewDealService(pool)
	blocking := NewDealService(pool).WithPlaceholderBlock(true)
	structures := NewDealStructuresService(pool, nil)
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)

	listing := publishedListing(t, pool, seller, "published")
	exec(t, pool, `UPDATE listings SET use_loi = true WHERE id = $1`, listing)
	ref, err := offers.MakeOffer(ctx, buyer, listing, MakeOfferInput{AmountCents: 400_000})
	if err != nil {
		t.Fatal(err)
	}
	dealID, err := offers.Accept(ctx, seller, ref.ID, AcceptOfferInput{})
	if err != nil {
		t.Fatal(err)
	}
	draft := LOIInput{
		AmountCents: 400_000, Assets: "The repo", DDDays: 21, ExclusivityDays: 14,
		TargetClose: time.Now().UTC().AddDate(0, 0, 40).Format("2006-01-02"), GoverningLaw: "Delaware",
	}
	if _, err := deals.EditLOI(ctx, seller, dealID, draft); err != nil {
		t.Fatal(err)
	}

	// Without consent, or unverified, nothing is signed.
	_, err = deals.SignLOI(ctx, buyer, dealID, Signing{SignedName: "Buyer Name"})
	wantCode(t, err, CodeESignConsentRequired)
	exec(t, pool, `UPDATE users SET email_verified_at = NULL WHERE id = $1`, buyer)
	_, err = deals.SignLOI(ctx, buyer, dealID, shownLOI(t, pool, buyer, dealID, esigned("Buyer Name")))
	wantCode(t, err, CodeEmailNotVerified)
	_, err = deals.SignAgreement(ctx, buyer, dealID, "asset_purchase", shownAgreement(t, pool, dealID, "asset_purchase", esigned("Buyer Name")))
	wantCode(t, err, CodeEmailNotVerified)
	wantCode(t, structures.AcceptSellerNote(ctx, buyer, dealID, esigned("Buyer Name")), CodeEmailNotVerified)
	wantCode(t, structures.CountersignSellerNote(ctx, buyer, dealID, esigned("Buyer Name")), CodeEmailNotVerified)
	wantCode(t, structures.AcceptEarnout(ctx, buyer, dealID, esigned("Buyer Name")), CodeEmailNotVerified)
	exec(t, pool, `UPDATE users SET email_verified_at = now() WHERE id = $1`, buyer)

	// A filled-in letter signs even with the block on, although its signature lines are still blank.
	shown, err := blocking.Get(ctx, buyer, dealID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := blocking.SignLOI(ctx, buyer, dealID, shownLOI(t, pool, buyer, dealID, signedFrom("Buyer Name", "203.0.113.7"))); err != nil {
		t.Fatal(err)
	}
	loi := func(all bool) []models.SignatureRecord {
		t.Helper()
		r, err := repos.SignatureRecords(ctx, pool, repos.SignatureFilter{
			Subject: models.SignatureDealAgreement, DealID: &dealID, AgreementKind: models.AgreementLOI, IncludeVoided: all})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := loi(false)
	if len(r) != 1 || r[0].SignerID != buyer || r[0].SignerRole != "buyer" || r[0].SignedName != "Buyer Name" ||
		r[0].IP != "203.0.113.7" || r[0].UserAgent != "agent of Buyer Name" || r[0].ConsentVersion != ESignConsentVersion ||
		r[0].DocumentText != shown.LOI.Text || r[0].DocumentSHA256 != sha256Hex([]byte(shown.LOI.Text)) || r[0].SignedAt.IsZero() {
		t.Fatalf("letter record = %+v", r)
	}
	// Editing the letter clears the signature; its record stays, marked void.
	draft.Conditions = "Board approval"
	if _, err := deals.EditLOI(ctx, seller, dealID, draft); err != nil {
		t.Fatal(err)
	}
	if r = loi(false); len(r) != 0 {
		t.Fatalf("records after an edit = %+v", r)
	}
	if r = loi(true); len(r) != 1 || r[0].VoidedAt == nil || r[0].VoidReason == "" {
		t.Fatalf("voided record = %+v", r)
	}
	for id, name := range map[uuid.UUID]string{buyer: "Buyer Name", seller: "Seller Name"} {
		if _, err := deals.SignLOI(ctx, id, dealID, shownLOI(t, pool, id, dealID, esigned(name))); err != nil {
			t.Fatal(err)
		}
	}
	body, r, err := repos.SignedAgreement(ctx, pool, dealID, models.AgreementLOI)
	if err != nil || len(r) != 2 || !strings.Contains(body, "Board approval") {
		t.Fatalf("signed letter = %d records, %v", len(r), err)
	}

	// Amendment: a replaced proposal is voided, and both signers of the applied one are recorded.
	for _, days := range []int{40, 45} {
		in := ExclusivityInput{EndsOn: time.Now().UTC().AddDate(0, 0, days).Format("2006-01-02"), Signing: esigned("Buyer Name")}
		if _, err := deals.ProposeExclusivity(ctx, buyer, dealID, in); err != nil {
			t.Fatal(err)
		}
	}
	room, err := deals.Get(ctx, seller, dealID)
	if err != nil || room.OpenAmendment == nil {
		t.Fatalf("amendment: %v", err)
	}
	if _, err := deals.SignExclusivity(ctx, seller, dealID, shownAmendment(t, pool, seller, dealID, esigned("Seller Name"))); err != nil {
		t.Fatal(err)
	}
	amendments, err := repos.SignatureRecords(ctx, pool, repos.SignatureFilter{Subject: models.SignatureLOIAmendment, DealID: &dealID})
	if err != nil || len(amendments) != 2 || *amendments[0].AmendmentID != *amendments[1].AmendmentID ||
		amendments[1].DocumentText != room.OpenAmendment.Body {
		t.Fatalf("amendment records = %+v %v", amendments, err)
	}

	if _, err := deals.Proceed(ctx, buyer, dealID); err != nil {
		t.Fatal(err)
	}
	if _, err := deals.ConfirmProceed(ctx, seller, dealID); err != nil {
		t.Fatal(err)
	}

	// With the block on, a template with blanks can't be signed and nothing is stored.
	_, err = blocking.SignAgreement(ctx, buyer, dealID, "asset_purchase", shownAgreement(t, pool, dealID, "asset_purchase", esigned("Buyer Name")))
	wantCode(t, err, CodeDocumentHasPlaceholders)
	var signedCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM deal_agreements WHERE deal_id = $1 AND kind <> 'loi'
		AND (buyer_signed_at IS NOT NULL OR seller_signed_at IS NOT NULL)`, dealID).Scan(&signedCount); err != nil || signedCount != 0 {
		t.Fatalf("signed after a refusal = %d %v", signedCount, err)
	}
	if _, err := blocking.SignAgreement(ctx, buyer, dealID, models.AgreementNonCompeteSupport, shownAgreement(t, pool, dealID, models.AgreementNonCompeteSupport, esigned("Buyer Name"))); err != nil {
		t.Fatalf("a document with no blanks must sign: %v", err)
	}

	// Seller note and earnout: the record is the text each signer was shown.
	// The fee row restricts deleting the deal, so it goes before the shared cleanup.
	t.Cleanup(func() { exec(t, pool, `DELETE FROM deal_fee_receivables WHERE deal_id = $1`, dealID) })
	if err := structures.ProposeSellerNote(ctx, buyer, dealID, SellerNoteInput{PrincipalCents: 100_000, RateBps: 500, TermMonths: 6, Frequency: "monthly"}); err != nil {
		t.Fatal(err)
	}
	percent := 500
	if err := structures.ProposeEarnout(ctx, buyer, dealID, EarnoutInput{Kind: "revenue_share", PercentBps: &percent, Months: 6, IntervalMonths: 3}); err != nil {
		t.Fatal(err)
	}
	wantCode(t, structures.AcceptSellerNote(ctx, seller, dealID, Signing{SignedName: "Seller Name"}), CodeESignConsentRequired)
	if err := structures.AcceptSellerNote(ctx, seller, dealID, shownNote(t, pool, seller, dealID, esigned("Seller Name"))); err != nil {
		t.Fatal(err)
	}
	view, err := structures.Structures(ctx, buyer, dealID)
	if err != nil {
		t.Fatal(err)
	}
	if err := structures.CountersignSellerNote(ctx, buyer, dealID, shownNote(t, pool, buyer, dealID, esigned("Buyer Name"))); err != nil {
		t.Fatal(err)
	}
	notes, err := repos.SignatureRecords(ctx, pool, repos.SignatureFilter{Subject: models.SignatureSellerNote, DealID: &dealID})
	if err != nil || len(notes) != 2 || !strings.Contains(notes[0].DocumentText, "Accepted by the seller as: Seller Name") ||
		notes[1].DocumentText != view.SellerNote.DocumentText {
		t.Fatalf("note records = %+v %v", notes, err)
	}
	wantCode(t, structures.AcceptEarnout(ctx, seller, dealID, shownEarnout(t, pool, seller, dealID, esigned(" "))), "VALIDATION_FAILED")
	if !strings.Contains(view.Earnout.DocumentText, "5.00%") {
		t.Fatalf("earnout preview = %q", view.Earnout.DocumentText)
	}
	if err := structures.AcceptEarnout(ctx, seller, dealID, shownEarnout(t, pool, seller, dealID, esigned("Seller Name"))); err != nil {
		t.Fatal(err)
	}
	earnouts, err := repos.SignatureRecords(ctx, pool, repos.SignatureFilter{Subject: models.SignatureEarnout, DealID: &dealID})
	if err != nil || len(earnouts) != 1 || !strings.Contains(earnouts[0].DocumentText, "Accepted by the seller as: Seller Name") {
		t.Fatalf("earnout records = %+v %v", earnouts, err)
	}
	if view, err = structures.Structures(ctx, buyer, dealID); err != nil || view.Earnout.AcceptedName != "Seller Name" ||
		view.Earnout.DocumentText != earnouts[0].DocumentText {
		t.Fatalf("earnout view = %+v %v", view.Earnout, err)
	}

	// The export holds the owner's own signature records only, so never the other side's IP.
	exec(t, pool, `UPDATE signature_records SET ip = '198.51.100.9', document_text = document_text || ' other@example.com'
		WHERE signer_id = $1`, seller)
	sections, err := repos.ExportSections(ctx, pool, buyer)
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal(sections["signatures.json"], &rows); err != nil || len(rows) == 0 {
		t.Fatalf("signatures.json = %s %v", sections["signatures.json"], err)
	}
	for _, row := range rows {
		if row["signer_id"] != buyer.String() {
			t.Fatalf("exported another signer: %v", row)
		}
	}
	for name, raw := range sections {
		if strings.Contains(string(raw), "198.51.100.9") {
			t.Fatalf("%s holds the other party's IP address", name)
		}
	}
	if sections, err = repos.ExportSections(ctx, pool, seller); err != nil ||
		strings.Contains(string(sections["signatures.json"]), "other@example.com") {
		t.Fatalf("an address in a signed document was exported: %v", err)
	}
}

func TestStudioAndNDASignatureAudit(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	studio, ndas := NewStudioService(pool).WithPlaceholderBlock(true), NewNDAService(pool, nil).WithPlaceholderBlock(true)
	offers := NewOfferService(pool).WithPlaceholderBlock(true)
	seller, buyer, other := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer"), newUser(t, pool, "Other")
	cleanupUsers(t, pool, seller, buyer, other)

	p, err := studio.CreateProduct(ctx, seller, CreateProductInput{
		Name: "Signtest", Tagline: "A product.", Category: "developer_tools", BillingModel: "subscription", Stage: "post_revenue",
	})
	if err != nil {
		t.Fatal(err)
	}
	support, months := 30, 12
	terms := UpdateListingInput{SupportDays: &support, NonCompeteMonths: &months, Signing: Signing{SignedName: "Seller Name"}}
	_, err = studio.UpdateListing(ctx, seller, p.ID, terms)
	wantCode(t, err, CodeESignConsentRequired)
	exec(t, pool, `UPDATE users SET email_verified_at = NULL WHERE id = $1`, seller)
	terms.Signing = signedFrom("Seller Name", "203.0.113.8")
	_, err = studio.UpdateListing(ctx, seller, p.ID, terms)
	wantCode(t, err, CodeEmailNotVerified)
	exec(t, pool, `UPDATE users SET email_verified_at = now() WHERE id = $1`, seller)
	if _, err = studio.UpdateListing(ctx, seller, p.ID, terms); err != nil {
		t.Fatal(err)
	}
	// Saving one term signs the contract again with the other kept.
	support = 14
	got, err := studio.UpdateListing(ctx, seller, p.ID, UpdateListingInput{SupportDays: &support, Signing: esigned("Seller Name")})
	if err != nil {
		t.Fatal(err)
	}
	handover, err := repos.SignatureRecords(ctx, pool, repos.SignatureFilter{ListingID: &got.Listing.ID, IncludeVoided: true})
	if err != nil || len(handover) != 2 || handover[0].VoidedAt == nil || handover[0].IP != "203.0.113.8" ||
		handover[1].VoidedAt != nil || handover[1].DocumentText != HandoverContract("Signtest", 14, 12) {
		t.Fatalf("handover records = %+v %v", handover, err)
	}

	// Accepting an offer records the seller's signature on the deal's contract.
	listing := publishedListing(t, pool, seller, "published")
	ref, err := offers.MakeOffer(ctx, buyer, listing, MakeOfferInput{AmountCents: 200_000})
	if err != nil {
		t.Fatal(err)
	}
	_, err = offers.Accept(ctx, seller, ref.ID, AcceptOfferInput{Signing: Signing{SignedName: "Seller Name"}})
	wantCode(t, err, CodeESignConsentRequired)
	dealID, err := offers.Accept(ctx, seller, ref.ID, AcceptOfferInput{Signing: signedFrom("  Seller   Name ", "203.0.113.9")})
	if err != nil {
		t.Fatal(err)
	}
	body, records, err := repos.SignedAgreement(ctx, pool, dealID, models.AgreementNonCompeteSupport)
	if err != nil || len(records) != 1 || records[0].DocumentText != body || records[0].SignedName != "Seller Name" ||
		records[0].IP != "203.0.113.9" || records[0].SignerID != seller {
		t.Fatalf("acceptance record = %+v %v", records, err)
	}

	// A seller's own NDA is hashed over the file.
	gated := publishedListing(t, pool, seller, "published")
	var productID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT product_id FROM listings WHERE id = $1`, gated).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	pdf := []byte("%PDF-1.4\n% an agreement\n")
	if _, err := studio.UploadNDADocument(ctx, seller, productID, "mine.pdf", pdf); err != nil {
		t.Fatal(err)
	}
	if _, err := studio.SetNDA(ctx, seller, productID, models.NDACustom, []string{"identity"}); err != nil {
		t.Fatal(err)
	}
	wantCode(t, ndas.Sign(ctx, gated, buyer, Signing{SignedName: "Buyer Name"}), CodeESignConsentRequired)
	if err := ndas.Sign(ctx, gated, buyer, shownNDA(t, ndas, gated, signedFrom("Buyer Name", "203.0.113.10"))); err != nil {
		t.Fatal(err)
	}
	check := func(signer uuid.UUID, hashOf string, document []byte) {
		t.Helper()
		var id uuid.UUID
		if err := pool.QueryRow(ctx, `SELECT id FROM nda_signatures WHERE signer_id = $1`, signer).Scan(&id); err != nil {
			t.Fatal(err)
		}
		text, records, err := repos.SignedNDA(ctx, pool, id)
		if err != nil || len(records) != 1 || records[0].HashOf != hashOf || records[0].DocumentText != text {
			t.Fatalf("NDA record = %+v %v", records, err)
		}
		if document == nil {
			document = []byte(text)
		}
		if records[0].DocumentSHA256 != sha256Hex(document) || (records[0].NDADocumentID != nil) != (hashOf == models.SignatureHashPDF) {
			t.Fatalf("NDA hash = %+v", records[0])
		}
	}
	check(buyer, models.SignatureHashPDF, pdf)
	if _, err := studio.SetNDA(ctx, seller, productID, models.NDABuiltin, []string{"identity"}); err != nil {
		t.Fatal(err)
	}
	if err := ndas.Sign(ctx, gated, other, shownNDA(t, ndas, gated, esigned("Other Name"))); err != nil {
		t.Fatal(err)
	}
	check(other, models.SignatureHashText, nil)
}
