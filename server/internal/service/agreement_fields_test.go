package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/pdfblanks"
	"github.com/productexit/productexit/server/internal/repos"
)

func TestBlankClassification(t *testing.T) {
	// Every party field fills a listed blank, so filling it can lift the block.
	for _, d := range agreementFieldDefs {
		if !hasPlaceholders(d.placeholder) {
			t.Errorf("%s fills %q, which is not a listed blank", d.key, d.placeholder)
		}
		if got := classifyBlank(d.placeholder); got.Class != models.BlankParty || got.FieldKey != d.key {
			t.Errorf("%s classified as %+v", d.key, got)
		}
	}
	for text, want := range map[string]string{
		"[SELLER AND BUYER REPRESENTATIONS AND WARRANTIES: to be agreed by the parties]": models.BlankCounsel,
		"[DISPUTE RESOLUTION AND COURTS: to be agreed by the parties]":                   models.BlankCounsel,
		placeholderLaw:          models.BlankParty,
		"[PRICE]":               models.BlankSystem,
		ndaRecipientPlaceholder: models.BlankSystem,
		"[governing law]":       models.BlankParty,
	} {
		if got := classifyBlank(text); got.Class != want {
			t.Errorf("%s = %s, want %s", text, got.Class, want)
		}
	}

	body := AgreementText("asset_purchase", AgreementTerms{BuyerName: "B", SellerName: "S", Reference: "PE-1", Price: "$1"})
	blanks := findBlanks(body)
	if len(blanks) == 0 || blanks[0].FieldKey != "buyer_legal_name_address" {
		t.Fatalf("blanks = %+v", blanks)
	}
	filled := applyAgreementFields(body, map[string]repos.AgreementFieldValue{
		"buyer_legal_name_address":  {Value: "Ada Ltd\n1 Main St"},
		"seller_legal_name_address": {Value: "Bo Inc"},
		"governing_law":             {Value: "England and Wales"},
	})
	if !strings.Contains(filled, "Buyer's legal name and address: Ada Ltd, 1 Main St") ||
		strings.Contains(filled, placeholderLaw) || !strings.Contains(filled, "England and Wales") {
		t.Fatalf("filled = %s", filled)
	}
	// With the party facts filled there is nothing left: no counsel blanks (L-3).
	if hasPlaceholders(filled) || len(findBlanks(filled)) != 0 {
		t.Fatalf("blanks left = %+v", findBlanks(filled))
	}
	// An agreement written from an older template still names its counsel blanks.
	legacy := filled + "\n[LIMITS ON LIABILITY AND ANY INDEMNITY: to be agreed by the parties]"
	e := placeholderError(legacy)
	if e.Code != CodeDocumentHasPlaceholders || strings.Contains(e.Message, "legal name") ||
		!strings.Contains(e.Message, "wording from a lawyer") ||
		!slices.Equal(e.Missing, []string{"[LIMITS ON LIABILITY AND ANY INDEMNITY: to be agreed by the parties]"}) {
		t.Fatalf("error = %+v", e)
	}
	e = placeholderError(body)
	if !strings.Contains(e.Message, "buyer's legal name and address") || !slices.Contains(e.Missing, "[SELLER LEGAL NAME AND ADDRESS]") {
		t.Fatalf("error = %+v", e)
	}

	law, _ := agreementFieldDefFor("governing_law")
	if _, err := cleanFieldValue(law, "[Delaware]"); err == nil {
		t.Fatal("brackets accepted")
	}
	address, _ := agreementFieldDefFor("buyer_legal_name_address")
	if v, err := cleanFieldValue(address, "  Ada  Ltd \r\n\r\n 1 Main\tSt\u202e "); err != nil || v != "Ada Ltd\n1 Main St" {
		t.Fatalf("cleaned = %q %v", v, err)
	}
	if v, err := cleanFieldValue(law, "England\nand Wales"); err != nil || v != "England and Wales" {
		t.Fatalf("one line = %q %v", v, err)
	}
}

func agreementBody(t *testing.T, d models.Deal, kind string) models.Agreement {
	t.Helper()
	i := slices.IndexFunc(d.Agreements, func(a models.Agreement) bool { return a.Kind == kind })
	if i < 0 {
		t.Fatalf("no %s agreement", kind)
	}
	return d.Agreements[i]
}

func field(t *testing.T, d models.Deal, key string) models.AgreementField {
	t.Helper()
	i := slices.IndexFunc(d.AgreementFields, func(f models.AgreementField) bool { return f.Key == key })
	if i < 0 {
		t.Fatalf("no %s field in %+v", key, d.AgreementFields)
	}
	return d.AgreementFields[i]
}

func TestAgreementFieldsFillAndLock(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	seller, buyer := newUser(t, pool, "Seller Name"), newUser(t, pool, "Buyer Name")
	cleanupUsers(t, pool, seller, buyer)
	deals, blocking := NewDealService(pool), NewDealService(pool).WithPlaceholderBlock(true)

	dealID := emptyDeal(t, pool, seller, buyer, models.SaleAsset)
	d, err := blocking.Get(ctx, buyer, dealID)
	if err != nil {
		t.Fatal(err)
	}
	if !d.BlanksBlockSigning {
		t.Fatal("block flag not reported")
	}
	f := field(t, d, "buyer_legal_name_address")
	if f.Locked || f.Value != "" || f.Filler != models.FillerBuyer ||
		!slices.Equal(f.Agreements, []string{"asset_purchase", "ip_assignment", "transition_services"}) {
		t.Fatalf("field = %+v", f)
	}
	if slices.ContainsFunc(d.AgreementFields, func(f models.AgreementField) bool { return f.Key == "company_legal_name" }) {
		t.Fatal("an asset sale has no company fields")
	}
	purchase := agreementBody(t, d, "asset_purchase")
	if slices.ContainsFunc(purchase.Blanks, func(b models.AgreementBlank) bool { return b.Class != models.BlankParty }) ||
		!slices.ContainsFunc(purchase.Blanks, func(b models.AgreementBlank) bool { return b.FieldKey == "buyer_legal_name_address" }) {
		t.Fatalf("blanks = %+v", purchase.Blanks)
	}

	_, err = deals.SetAgreementField(ctx, seller, dealID, "buyer_legal_name_address", "Seller typing")
	wantCode(t, err, "FORBIDDEN")
	_, err = deals.SetAgreementField(ctx, seller, dealID, "company_legal_name", "Acme Ltd")
	wantCode(t, err, "VALIDATION_FAILED")
	_, err = deals.SetAgreementField(ctx, seller, dealID, "nope", "x")
	wantCode(t, err, "NOT_FOUND")
	_, err = deals.SetAgreementField(ctx, buyer, dealID, "buyer_legal_name_address", "[Ada]")
	wantCode(t, err, "VALIDATION_FAILED")
	other := newUser(t, pool, "Stranger")
	cleanupUsers(t, pool, other)
	_, err = deals.SetAgreementField(ctx, other, dealID, "governing_law", "Delaware")
	wantCode(t, err, "NOT_FOUND")

	if d, err = deals.SetAgreementField(ctx, buyer, dealID, "buyer_legal_name_address", "Ada Ltd\n1 Main St"); err != nil {
		t.Fatal(err)
	}
	if d, err = deals.SetAgreementField(ctx, seller, dealID, "governing_law", "England and Wales"); err != nil {
		t.Fatal(err)
	}
	f = field(t, d, "buyer_legal_name_address")
	if f.Value != "Ada Ltd\n1 Main St" || f.EnteredByRole == nil || *f.EnteredByRole != "buyer" ||
		f.EnteredByName == nil || *f.EnteredByName != "Buyer Name" {
		t.Fatalf("field = %+v", f)
	}
	for _, kind := range f.Agreements {
		body := agreementBody(t, d, kind).Body
		if !strings.Contains(body, "Ada Ltd, 1 Main St") || strings.Contains(body, "[BUYER LEGAL NAME AND ADDRESS]") ||
			!strings.Contains(body, "Governing law\nEngland and Wales") {
			t.Fatalf("%s body = %s", kind, body)
		}
	}
	var events int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM deal_events WHERE deal_id = $1 AND kind = 'agreement_field_set'`,
		dealID).Scan(&events); err != nil || events != 2 {
		t.Fatalf("events = %d %v", events, err)
	}

	// The block says what is left and who can fill it; nothing is signed.
	_, err = blocking.SignAgreement(ctx, buyer, dealID, "asset_purchase", shownAgreement(t, pool, dealID, "asset_purchase", esigned("Buyer Name")))
	var refused *apierr.Error
	if !errors.As(err, &refused) || refused.Code != CodeDocumentHasPlaceholders ||
		!strings.Contains(refused.Message, "seller's legal name and address") ||
		strings.Contains(refused.Message, "wording from a lawyer") ||
		slices.Contains(refused.Missing, "[BUYER LEGAL NAME AND ADDRESS]") ||
		!slices.Contains(refused.Missing, "[SELLER LEGAL NAME AND ADDRESS]") {
		t.Fatalf("refusal = %+v", err)
	}

	// Signing one agreement freezes it and locks the blanks it has.
	if _, err := deals.SignAgreement(ctx, buyer, dealID, "ip_assignment", shownAgreement(t, pool, dealID, "ip_assignment", esigned("Buyer Name"))); err != nil {
		t.Fatal(err)
	}
	signed := agreementBody(t, d, "ip_assignment").Body
	_, err = deals.SetAgreementField(ctx, buyer, dealID, "buyer_legal_name_address", "Ada Holdings")
	wantCode(t, err, "CONFLICT")
	_, err = deals.SetAgreementField(ctx, seller, dealID, "seller_legal_name_address", "Bo Inc")
	wantCode(t, err, "CONFLICT")
	if d, err = deals.Get(ctx, seller, dealID); err != nil {
		t.Fatal(err)
	}
	if got := agreementBody(t, d, "ip_assignment").Body; got != signed {
		t.Fatal("signed text changed")
	}
	if f := field(t, d, "seller_legal_name_address"); !f.Locked {
		t.Fatalf("field = %+v", f)
	}
}

// L-3: with the placeholder block on (production), every agreement of an asset
// or share sale signs once the parties have filled their fields, with or
// without a seller note and an earnout.
func TestFilledAgreementsSignWithPlaceholderBlock(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	seller, buyer := newUser(t, pool, "Seller Name"), newUser(t, pool, "Buyer Name")
	cleanupUsers(t, pool, seller, buyer)
	blocking := NewDealService(pool).WithPlaceholderBlock(true)
	structures := NewDealStructuresService(pool, nil).WithPlaceholderBlock(true)

	for _, c := range []struct {
		saleType  string
		structure bool
	}{{models.SaleAsset, false}, {models.SaleShare, false}, {models.SaleAsset, true}, {models.SaleShare, true}} {
		dealID := emptyDeal(t, pool, seller, buyer, c.saleType)
		t.Cleanup(func() { exec(t, pool, `DELETE FROM deal_fee_receivables WHERE deal_id = $1`, dealID) })
		if c.structure {
			if err := structures.ProposeSellerNote(ctx, buyer, dealID, SellerNoteInput{PrincipalCents: 100_000, RateBps: 500, TermMonths: 6, Frequency: "monthly"}); err != nil {
				t.Fatal(err)
			}
			if err := structures.AcceptSellerNote(ctx, seller, dealID, shownNote(t, pool, seller, dealID, esigned("Seller Name"))); err != nil {
				t.Fatal(err)
			}
			if err := structures.CountersignSellerNote(ctx, buyer, dealID, shownNote(t, pool, buyer, dealID, esigned("Buyer Name"))); err != nil {
				t.Fatal(err)
			}
			percent := 500
			if err := structures.ProposeEarnout(ctx, buyer, dealID, EarnoutInput{Kind: "revenue_share", PercentBps: &percent, Months: 6, IntervalMonths: 3}); err != nil {
				t.Fatal(err)
			}
			if err := structures.AcceptEarnout(ctx, seller, dealID, shownEarnout(t, pool, seller, dealID, esigned("Seller Name"))); err != nil {
				t.Fatal(err)
			}
			// The agreements are rewritten with the note and earnout described.
			exec(t, pool, `UPDATE deal_agreements SET body = '' WHERE deal_id = $1`, dealID)
		}
		d, err := blocking.Get(ctx, buyer, dealID)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range d.Agreements {
			if slices.ContainsFunc(a.Blanks, func(b models.AgreementBlank) bool { return b.Class != models.BlankParty }) {
				t.Fatalf("%s %s has blanks the parties can't fill: %+v", c.saleType, a.Kind, a.Blanks)
			}
		}
		if c.structure {
			if body := agreementBody(t, d, models.AgreementKindsFor(c.saleType)[0]).Body; !strings.Contains(body, "seller note accepted") ||
				!strings.Contains(body, "revenue share of 5.00%") {
				t.Fatalf("%s purchase agreement doesn't describe the note and earnout:\n%s", c.saleType, body)
			}
		}
		for _, f := range d.AgreementFields {
			who := buyer
			if f.Filler == models.FillerSeller {
				who = seller
			}
			if d, err = blocking.SetAgreementField(ctx, who, dealID, f.Key, "Value for "+f.Key); err != nil {
				t.Fatalf("%s: %v", f.Key, err)
			}
		}
		if d.BlanksBlockSigning {
			for _, a := range d.Agreements {
				if len(a.Blanks) > 0 {
					t.Errorf("%s %s blanks left: %+v", c.saleType, a.Kind, a.Blanks)
				}
			}
		}
		for _, kind := range models.AgreementKindsFor(c.saleType) {
			if _, err := blocking.SignAgreement(ctx, buyer, dealID, kind, shownAgreement(t, pool, dealID, kind, esigned("Buyer Name"))); err != nil {
				t.Fatalf("%s buyer signing %s: %v", c.saleType, kind, err)
			}
			if _, err := blocking.SignAgreement(ctx, seller, dealID, kind, shownAgreement(t, pool, dealID, kind, esigned("Seller Name"))); err != nil {
				t.Fatalf("%s seller signing %s: %v", c.saleType, kind, err)
			}
		}
		if d, err = blocking.Get(ctx, seller, dealID); err != nil || d.Status != models.DealAwaitingFunding {
			t.Fatalf("%s status = %s %v", c.saleType, d.Status, err)
		}
	}
}

func TestAdminReissueAgreements(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	seller, buyer := newUser(t, pool, "Seller Name"), newUser(t, pool, "Buyer Name")
	cleanupUsers(t, pool, seller, buyer)
	admin := newStaff(t, pool, models.RoleAdmin)
	deals := NewDealService(pool)

	dealID := emptyDeal(t, pool, seller, buyer, models.SaleAsset)
	d, err := deals.Get(ctx, buyer, dealID)
	if err != nil {
		t.Fatal(err)
	}
	current := agreementBody(t, d, "asset_purchase").Body
	if _, err := deals.SignAgreement(ctx, buyer, dealID, "ip_assignment", shownAgreement(t, pool, dealID, "ip_assignment", esigned("Buyer Name"))); err != nil {
		t.Fatal(err)
	}
	// Text written by older templates: one unsigned, one signed by the buyer.
	exec(t, pool, `UPDATE deal_agreements SET body = 'Old template' WHERE deal_id = $1 AND kind IN ('asset_purchase', 'ip_assignment')`, dealID)

	got, err := deals.ReissueAgreements(ctx, admin, &dealID)
	if err != nil || got.Checked != 1 || !slices.Equal(got.Reissued, []uuid.UUID{dealID}) {
		t.Fatalf("reissue = %+v %v", got, err)
	}
	d, err = deals.Get(ctx, seller, dealID)
	if err != nil {
		t.Fatal(err)
	}
	if agreementBody(t, d, "asset_purchase").Body != current {
		t.Fatal("unsigned agreement not rewritten")
	}
	if a := agreementBody(t, d, "ip_assignment"); a.Body != "Old template" || a.BuyerSignedAt == nil {
		t.Fatalf("signed agreement changed: %+v", a)
	}
	var audits int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE actor_id = $1 AND action = 'deal.agreements_reissued'
		AND entity_id = $2`, admin, dealID.String()).Scan(&audits); err != nil || audits != 1 {
		t.Fatalf("audits = %d %v", audits, err)
	}
	for _, u := range []uuid.UUID{seller, buyer} {
		if n := len(outboxRows(t, pool, u, "deal_agreements_updated")); n != 1 {
			t.Errorf("emails = %d", n)
		}
	}
	// Nothing changed since: nothing is sent.
	if got, err = deals.ReissueAgreements(ctx, admin, &dealID); err != nil || len(got.Reissued) != 0 {
		t.Fatalf("second reissue = %+v %v", got, err)
	}

	// Once money has moved the deal is left alone.
	funded := emptyDeal(t, pool, seller, buyer, models.SaleAsset)
	exec(t, pool, `UPDATE deal_agreements SET body = 'Old template' WHERE deal_id = $1`, funded)
	exec(t, pool, `UPDATE deals SET status = 'handover_in_progress', funded_at = now() WHERE id = $1`, funded)
	if got, err = deals.ReissueAgreements(ctx, admin, &funded); err != nil || len(got.Reissued) != 0 {
		t.Fatalf("funded reissue = %+v %v", got, err)
	}
	var old int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM deal_agreements WHERE deal_id = $1 AND body <> 'Old template'`,
		funded).Scan(&old); err != nil || old != 0 {
		t.Fatalf("funded deal changed: %d %v", old, err)
	}
	missing := uuid.New()
	_, err = deals.ReissueAgreements(ctx, admin, &missing)
	wantCode(t, err, "NOT_FOUND")
}

func TestCustomNDABlankCheck(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	seller := newUser(t, pool, "Seller Name")
	cleanupUsers(t, pool, seller)
	studio := NewStudioService(pool)
	text := "This agreement protects confidential information about the business for sale."
	withBlanks := pdfblanks.SimplePDF("MUTUAL NDA", text, "Recipient: [RECIPIENT NAME]", "Governing law: ______")
	clean := pdfblanks.SimplePDF("MUTUAL NDA", text, "Governed by the laws of England and Wales.")

	// A draft: the upload is stored with a warning, and publishing waits for the seller's confirmation.
	p := readyDraft(t, pool, seller, "Blankcheck")
	p, err := studio.UploadNDADocument(ctx, seller, p.ID, "nda.pdf", withBlanks)
	if err != nil {
		t.Fatal(err)
	}
	if p.NDA.DocumentCheck != models.NDACheckBlanks || p.NDA.DocumentBlanksConfirmed ||
		!slices.Equal(p.NDA.DocumentBlanks, []string{"[RECIPIENT NAME]", "Governing law: ____"}) {
		t.Fatalf("nda = %+v", p.NDA)
	}
	if _, err := studio.SetNDA(ctx, seller, p.ID, models.NDACustom, []string{"identity"}); err != nil {
		t.Fatal(err)
	}
	_, err = studio.Publish(ctx, seller, p.ID)
	var refused *apierr.Error
	if !errors.As(err, &refused) || refused.Code != CodeNDAHasBlanks || !slices.Contains(refused.Missing, "[RECIPIENT NAME]") {
		t.Fatalf("publish = %v", err)
	}
	if p, err = studio.ConfirmNDABlanks(ctx, seller, p.ID); err != nil || !p.NDA.DocumentBlanksConfirmed {
		t.Fatalf("confirm = %+v %v", p.NDA, err)
	}
	if p, err = studio.Publish(ctx, seller, p.ID); err != nil {
		t.Fatal(err)
	}
	var audits int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE actor_id = $1 AND action = 'nda.blanks_confirmed'`,
		seller).Scan(&audits); err != nil || audits != 1 {
		t.Fatalf("audits = %d %v", audits, err)
	}

	// Live with the custom NDA: a new file with blanks is refused unless confirmed.
	_, err = studio.UploadNDADocumentConfirmed(ctx, seller, p.ID, "v2.pdf", withBlanks, false)
	wantCode(t, err, CodeNDAHasBlanks)
	if p, err = studio.UploadNDADocumentConfirmed(ctx, seller, p.ID, "v3.pdf", withBlanks, true); err != nil ||
		p.NDA.DocumentName != "v3.pdf" || !p.NDA.DocumentBlanksConfirmed {
		t.Fatalf("confirmed upload = %+v %v", p.NDA, err)
	}
	if p, err = studio.UploadNDADocument(ctx, seller, p.ID, "v4.pdf", clean); err != nil ||
		p.NDA.DocumentCheck != models.NDACheckClear || len(p.NDA.DocumentBlanks) != 0 {
		t.Fatalf("clean upload = %+v %v", p.NDA, err)
	}
	if p, err = studio.UploadNDADocument(ctx, seller, p.ID, "scan.pdf", []byte("%PDF-1.4\n% a scan\n")); err != nil ||
		p.NDA.DocumentCheck != models.NDACheckUnreadable {
		t.Fatalf("unreadable upload = %+v %v", p.NDA, err)
	}
}
