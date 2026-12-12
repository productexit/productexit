package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// wantOnlyShownTerms checks one signing surface: a signature that names no
// document, or the one read before change ran, is refused; one that names the
// current document is accepted. read adds the version the signer sees now.
func wantOnlyShownTerms(t *testing.T, name string, read func(Signing) Signing, change func(), sign func(Signing) error) {
	t.Helper()
	before := read(esigned(name))
	if before.DocumentHash == "" {
		t.Fatal("the document was shown without a version")
	}
	wantCode(t, sign(esigned(name)), CodeDocumentHashRequired)
	change()
	wantCode(t, sign(before), CodeDocumentChanged)
	after := read(esigned(name))
	if after.DocumentHash == before.DocumentHash {
		t.Fatal("the version didn't change with the document")
	}
	if err := sign(after); err != nil {
		t.Fatalf("signing the current document: %v", err)
	}
}

func signatureCount(t *testing.T, pool *pgxpool.Pool, dealID uuid.UUID, subject string) int {
	t.Helper()
	r, err := repos.SignatureRecords(t.Context(), pool, repos.SignatureFilter{Subject: subject, DealID: &dealID})
	if err != nil {
		t.Fatal(err)
	}
	return len(r)
}

// The buyer swaps the note between the seller reading and signing it.
func TestSellerNoteSwappedBeforeSigning(t *testing.T) {
	acc, a := newTestAccount(t)
	pool, ctx := acc.pool, t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	dealID := dealAwaitingFunding(t, pool, seller, buyer, 4_500_000, "USD")
	dropFeeRows(t, pool, dealID)
	svc := NewDealStructuresService(pool, a)
	propose := func(in SellerNoteInput) {
		t.Helper()
		if err := svc.ProposeSellerNote(ctx, buyer, dealID, in); err != nil {
			t.Fatal(err)
		}
	}
	propose(SellerNoteInput{PrincipalCents: 100_000, RateBps: 1000, TermMonths: 6, Frequency: "monthly"})
	wantOnlyShownTerms(t, "Seller Name",
		func(s Signing) Signing { return shownNote(t, pool, seller, dealID, s) },
		func() { propose(SellerNoteInput{PrincipalCents: 4_400_000, TermMonths: 120, Frequency: "monthly"}) },
		func(s Signing) error {
			err := svc.AcceptSellerNote(ctx, seller, dealID, s)
			var rows int
			if qerr := pool.QueryRow(ctx, `SELECT count(*) FROM deal_installments WHERE deal_id = $1`, dealID).Scan(&rows); qerr != nil {
				t.Fatal(qerr)
			}
			if signed := signatureCount(t, pool, dealID, models.SignatureSellerNote); err != nil && (signed != 0 || rows != 0) {
				t.Fatalf("a refused signature left %d records and %d payments", signed, rows)
			}
			return err
		})
	// The countersignature is on the accepted note, with the seller's name and date on it.
	wantOnlyShownTerms(t, "Buyer Name",
		func(s Signing) Signing { return shownNote(t, pool, buyer, dealID, s) },
		func() { exec(t, pool, `UPDATE seller_notes SET rate_bps = 100 WHERE deal_id = $1`, dealID) },
		func(s Signing) error { return svc.CountersignSellerNote(ctx, buyer, dealID, s) })
}

// A proposal's schedule starts on the day it is accepted. Reading it one day
// and accepting it another is the same note; a new price is not.
func TestSellerNoteReadYesterday(t *testing.T) {
	acc, a := newTestAccount(t)
	pool, ctx := acc.pool, t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	dealID, draft := loiDeal(t, pool, seller, buyer, 900_000)
	svc := NewDealStructuresService(pool, a)
	if err := svc.ProposeSellerNote(ctx, buyer, dealID, noteInput(400_000)); err != nil {
		t.Fatal(err)
	}
	// The same note against a lower price leaves less to be paid in cash.
	stale := shownNote(t, pool, seller, dealID, esigned("Seller Name"))
	draft.AmountCents = 500_000
	if _, err := NewDealService(pool).EditLOI(ctx, buyer, dealID, draft); err != nil {
		t.Fatal(err)
	}
	wantCode(t, svc.AcceptSellerNote(ctx, seller, dealID, stale), CodeDocumentChanged)

	svc.now = func() time.Time { return time.Now().AddDate(0, 0, -3) }
	view, err := svc.Structures(ctx, seller, dealID)
	if err != nil {
		t.Fatal(err)
	}
	svc.now = time.Now
	signing := esigned("Seller Name")
	signing.DocumentHash = view.SellerNote.DocumentHash
	if err := svc.AcceptSellerNote(ctx, seller, dealID, signing); err != nil {
		t.Fatalf("accepting a note read three days ago: %v", err)
	}
}

func TestLetterChangedBeforeSigning(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	deals := NewDealService(pool)
	dealID, draft := loiDeal(t, pool, seller, buyer, 900_000)

	wantOnlyShownTerms(t, "Seller Name",
		func(s Signing) Signing { return shownLOI(t, pool, seller, dealID, s) },
		func() {
			draft.ExclusivityDays = 60
			if _, err := deals.EditLOI(ctx, buyer, dealID, draft); err != nil {
				t.Fatal(err)
			}
		},
		func(s Signing) error { _, err := deals.SignLOI(ctx, seller, dealID, s); return err })

	// The other side's signature appears on the letter without changing its terms.
	if _, err := deals.EditLOI(ctx, buyer, dealID, LOIInput{
		AmountCents: 900_000, Assets: "The repo and the domain", DDDays: 21, ExclusivityDays: 14, GoverningLaw: "Delaware", TargetClose: draft.TargetClose,
	}); err != nil {
		t.Fatal(err)
	}
	read := shownLOI(t, pool, buyer, dealID, esigned("Buyer Name"))
	if _, err := deals.SignLOI(ctx, seller, dealID, shownLOI(t, pool, seller, dealID, esigned("Seller Name"))); err != nil {
		t.Fatal(err)
	}
	if d, err := deals.SignLOI(ctx, buyer, dealID, read); err != nil || d.Status != models.DealDueDiligence {
		t.Fatalf("signing after the other side signed = %s %v", d.Status, err)
	}

	extend := func(days int) {
		t.Helper()
		if _, err := deals.ProposeExclusivity(ctx, buyer, dealID, ExclusivityInput{
			EndsOn: time.Now().UTC().AddDate(0, 0, days).Format("2006-01-02"), Signing: esigned("Buyer Name")}); err != nil {
			t.Fatal(err)
		}
	}
	extend(20)
	wantOnlyShownTerms(t, "Seller Name",
		func(s Signing) Signing { return shownAmendment(t, pool, seller, dealID, s) },
		func() { extend(55) },
		func(s Signing) error { _, err := deals.SignExclusivity(ctx, seller, dealID, s); return err })
}

// Either side filling in a blank rewrites the agreements nobody has signed.
func TestAgreementChangedBeforeSigning(t *testing.T) {
	acc, a := newTestAccount(t)
	pool, ctx := acc.pool, t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	deals := NewDealService(pool)
	dealID, _ := loiDeal(t, pool, seller, buyer, 900_000)
	exec(t, pool, `UPDATE deals SET status = 'awaiting_signatures' WHERE id = $1`, dealID)
	read := func(s Signing) Signing {
		d, err := deals.Get(ctx, buyer, dealID)
		if err != nil {
			t.Fatal(err)
		}
		for _, ag := range d.Agreements {
			if ag.Kind == "asset_purchase" {
				s.DocumentHash = ag.DocumentHash
			}
		}
		return s
	}
	wantOnlyShownTerms(t, "Buyer Name", read,
		func() {
			if _, err := deals.SetAgreementField(ctx, seller, dealID, "governing_law", "The laws of Mars"); err != nil {
				t.Fatal(err)
			}
		},
		func(s Signing) error {
			_, err := deals.SignAgreement(ctx, buyer, dealID, "asset_purchase", s)
			return err
		})

	svc := NewDealStructuresService(pool, a)
	earnout := func(bps int) {
		t.Helper()
		if err := svc.ProposeEarnout(ctx, buyer, dealID, EarnoutInput{Kind: "revenue_share", PercentBps: &bps, Months: 6, IntervalMonths: 3}); err != nil {
			t.Fatal(err)
		}
	}
	earnout(2000)
	wantOnlyShownTerms(t, "Seller Name",
		func(s Signing) Signing { return shownEarnout(t, pool, seller, dealID, s) },
		func() { earnout(1) },
		func(s Signing) error { return svc.AcceptEarnout(ctx, seller, dealID, s) })
}

func TestNDAChangedBeforeSigning(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	seller, first, second := newUser(t, pool, "Seller"), newUser(t, pool, "First"), newUser(t, pool, "Second")
	cleanupUsers(t, pool, seller, first, second)
	studio, ndas := NewStudioService(pool), NewNDAService(pool, nil)
	listing := publishedListing(t, pool, seller, "published")
	var productID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT product_id FROM listings WHERE id = $1`, listing).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	set := func(mode string) {
		t.Helper()
		if _, err := studio.SetNDA(ctx, seller, productID, mode, []string{"identity"}); err != nil {
			t.Fatal(err)
		}
	}
	upload := func(body string) {
		t.Helper()
		if _, err := studio.UploadNDADocument(ctx, seller, productID, "mine.pdf", []byte("%PDF-1.4\n% "+body+"\n")); err != nil {
			t.Fatal(err)
		}
	}
	read := func(s Signing) Signing { return shownNDA(t, ndas, listing, s) }

	// The built-in text, then the seller's own file instead.
	set(models.NDABuiltin)
	wantOnlyShownTerms(t, "First Buyer", read,
		func() { upload("an agreement"); set(models.NDACustom) },
		func(s Signing) error { return ndas.Sign(ctx, listing, first, s) })
	// One file, then another with the same name.
	wantOnlyShownTerms(t, "Second Buyer", read,
		func() { upload("a harsher agreement") },
		func(s Signing) error { return ndas.Sign(ctx, listing, second, s) })
}

// The terms a signer sets in the same request need no version, and nothing else is exempt.
func TestDocumentCheckIsRequiredByDefault(t *testing.T) {
	wantCode(t, esigned("A Name").checkDocument(signedDocument{subject: models.SignatureDealAgreement, text: "x"}), CodeDocumentHashRequired)
	named := esigned("A Name")
	named.DocumentHash = documentHash("x")
	if err := named.checkDocument(signedDocument{subject: models.SignatureDealAgreement, text: "x"}); err != nil {
		t.Fatal(err)
	}
	wantCode(t, named.checkDocument(signedDocument{subject: models.SignatureDealAgreement, text: "y"}), CodeDocumentChanged)
	for _, doc := range []signedDocument{{subject: models.SignatureHandoverContract, text: "y"}, {text: "y", termsFixed: true}} {
		if err := esigned("A Name").checkDocument(doc); err != nil {
			t.Fatal(err)
		}
	}
}
