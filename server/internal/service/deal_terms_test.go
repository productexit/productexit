package service

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/escrowcom"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/storage"
)

func noteInput(principalCents int64) SellerNoteInput {
	return SellerNoteInput{PrincipalCents: principalCents, RateBps: 800, TermMonths: 12, Frequency: "monthly"}
}

// dropFeeRows removes the fee on a seller note, which restricts deleting its deal.
func dropFeeRows(t *testing.T, pool *pgxpool.Pool, dealID uuid.UUID) {
	t.Helper()
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM deal_fee_receivables WHERE deal_id = $1`, dealID)
	})
}

func fakeEscrow(t *testing.T, pool *pgxpool.Pool) (*fakeEscrowCom, *EscrowService) {
	t.Helper()
	fake := newFakeEscrowCom()
	fake.nextID = time.Now().UnixNano() % 1_000_000_000
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	return fake, NewEscrowService(pool, escrowcom.New("api@productexit.test", "113;key", srv.URL), NewDealService(pool),
		EscrowOptions{WebBase: escrowcom.SandboxWeb})
}

// loiDeal opens a deal on a letter of intent that is ready to sign.
func loiDeal(t *testing.T, pool *pgxpool.Pool, seller, buyer uuid.UUID, amountCents int64) (uuid.UUID, LOIInput) {
	t.Helper()
	ctx := t.Context()
	offers := NewOfferService(pool)
	listing := publishedListing(t, pool, seller, "published")
	exec(t, pool, `UPDATE listings SET use_loi = true WHERE id = $1`, listing)
	ref, err := offers.MakeOffer(ctx, buyer, listing, MakeOfferInput{AmountCents: amountCents})
	if err != nil {
		t.Fatal(err)
	}
	dealID, err := offers.Accept(ctx, seller, ref.ID, AcceptOfferInput{})
	if err != nil {
		t.Fatal(err)
	}
	dropFeeRows(t, pool, dealID)
	draft := LOIInput{
		AmountCents: amountCents, Assets: "The repo", DDDays: 21, ExclusivityDays: 14, SupportDays: 10, GoverningLaw: "Delaware",
		TargetClose: time.Now().UTC().AddDate(0, 0, 40).Format("2006-01-02"),
	}
	if _, err := NewDealService(pool).EditLOI(ctx, seller, dealID, draft); err != nil {
		t.Fatal(err)
	}
	return dealID, draft
}

func wantConflict(t *testing.T, err error, says string) {
	t.Helper()
	wantCode(t, err, "CONFLICT")
	var e *apierr.Error
	if errors.As(err, &e); !strings.Contains(e.Message, says) {
		t.Fatalf("message = %q, want it to mention %q", e.Message, says)
	}
}

// Once Escrow.com holds a transaction for the price, a seller note can't change
// what is paid through it. A cancelled transaction opens the question again.
func TestSellerNoteRefusedOnceEscrowIsOpen(t *testing.T) {
	acc, a := newTestAccount(t)
	pool, ctx := acc.pool, t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	dealID := dealAwaitingFunding(t, pool, seller, buyer, 4_500_000, "USD")
	dropFeeRows(t, pool, dealID)
	_, escrow := fakeEscrow(t, pool)
	svc := NewDealStructuresService(pool, a)

	// Proposed before escrow opens, answered after: it must not become acceptable.
	if err := svc.ProposeSellerNote(ctx, buyer, dealID, noteInput(1_000_000)); err != nil {
		t.Fatal(err)
	}
	if _, err := escrow.Start(ctx, buyer, dealID); err != nil {
		t.Fatal(err)
	}
	wantConflict(t, svc.ProposeSellerNote(ctx, buyer, dealID, noteInput(2_000_000)), "Escrow.com")
	wantConflict(t, svc.AcceptSellerNote(ctx, seller, dealID, shownNote(t, pool, seller, dealID, esigned("Seller Name"))), "Escrow.com")
	var upfront *int64
	if err := pool.QueryRow(ctx, `SELECT upfront_cents FROM deals WHERE id = $1`, dealID).Scan(&upfront); err != nil || upfront != nil {
		t.Fatalf("upfront = %v %v, want the whole price still in escrow", upfront, err)
	}

	// Not reachable through Start, but a countersignature must not land on an open transaction either.
	exec(t, pool, `UPDATE seller_notes SET status = 'accepted', accepted_name = 'Seller Name', accepted_at = now() WHERE deal_id = $1`, dealID)
	wantConflict(t, svc.CountersignSellerNote(ctx, buyer, dealID, shownNote(t, pool, buyer, dealID, esigned("Buyer Name"))), "Escrow.com")
	exec(t, pool, `UPDATE seller_notes SET status = 'proposed', accepted_name = '', accepted_at = NULL WHERE deal_id = $1`, dealID)

	// An earnout doesn't change what goes through escrow, so it can still be agreed.
	percent := 500
	if err := svc.ProposeEarnout(ctx, buyer, dealID, EarnoutInput{Kind: "revenue_share", PercentBps: &percent, Months: 6, IntervalMonths: 3}); err != nil {
		t.Fatalf("earnout with escrow open: %v", err)
	}

	exec(t, pool, `UPDATE escrow_transactions SET status = 'cancelled' WHERE deal_id = $1`, dealID)
	if err := svc.AcceptSellerNote(ctx, seller, dealID, shownNote(t, pool, seller, dealID, esigned("Seller Name"))); err != nil {
		t.Fatalf("after the transaction was cancelled: %v", err)
	}
}

// Accepting a note and opening escrow at the same moment: one of them wins and
// the escrow amount always matches what the deal says is paid upfront.
func TestSellerNoteAndEscrowStartDoNotRace(t *testing.T) {
	acc, a := newTestAccount(t)
	pool, ctx := acc.pool, t.Context()
	_, escrow := fakeEscrow(t, pool)
	svc := NewDealStructuresService(pool, a)
	for range 8 {
		seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
		cleanupUsers(t, pool, seller, buyer)
		dealID := dealAwaitingFunding(t, pool, seller, buyer, 4_500_000, "USD")
		dropFeeRows(t, pool, dealID)
		if err := svc.ProposeSellerNote(ctx, buyer, dealID, noteInput(2_000_000)); err != nil {
			t.Fatal(err)
		}
		signing := shownNote(t, pool, seller, dealID, esigned("Seller Name"))
		var wg sync.WaitGroup
		var startErr, acceptErr error
		wg.Add(2)
		go func() { defer wg.Done(); _, startErr = escrow.Start(ctx, buyer, dealID) }()
		go func() { defer wg.Done(); acceptErr = svc.AcceptSellerNote(ctx, seller, dealID, signing) }()
		wg.Wait()
		if (startErr == nil) == (acceptErr == nil) {
			t.Fatalf("exactly one should win: start=%v accept=%v", startErr, acceptErr)
		}
	}
}

func TestLOIPriceIsFixedByAnAgreedSellerNote(t *testing.T) {
	acc, a := newTestAccount(t)
	pool, ctx := acc.pool, t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	deals, svc := NewDealService(pool), NewDealStructuresService(pool, a)
	dealID, draft := loiDeal(t, pool, seller, buyer, 900_000)

	// A note that is only proposed doesn't hold the price, but it is checked against the new one.
	if err := svc.ProposeSellerNote(ctx, buyer, dealID, noteInput(400_000)); err != nil {
		t.Fatal(err)
	}
	draft.AmountCents = 300_000
	if _, err := deals.EditLOI(ctx, seller, dealID, draft); err != nil {
		t.Fatal(err)
	}
	wantCode(t, svc.AcceptSellerNote(ctx, seller, dealID, shownNote(t, pool, seller, dealID, esigned("Seller Name"))), "VALIDATION_FAILED")
	draft.AmountCents = 800_000
	if _, err := deals.EditLOI(ctx, seller, dealID, draft); err != nil {
		t.Fatal(err)
	}

	// The buyer signs the letter; accepting the note then changes how the price
	// is paid, so that signature no longer stands.
	if _, err := deals.SignLOI(ctx, buyer, dealID, shownLOI(t, pool, buyer, dealID, esigned("Buyer Name"))); err != nil {
		t.Fatal(err)
	}
	if err := svc.AcceptSellerNote(ctx, seller, dealID, shownNote(t, pool, seller, dealID, esigned("Seller Name"))); err != nil {
		t.Fatal(err)
	}
	d, err := deals.Get(ctx, buyer, dealID)
	if err != nil || d.LOI.BuyerSignedAt != nil || d.EscrowCents() != 400_000 {
		t.Fatalf("letter after the note: signed %v, upfront %d, %v", d.LOI.BuyerSignedAt, d.EscrowCents(), err)
	}

	for _, price := range []int64{300_000, 5_000_000} {
		draft.AmountCents = price
		_, err := deals.EditLOI(ctx, seller, dealID, draft)
		wantConflict(t, err, "walk away")
	}
	// The other terms can still change.
	draft.AmountCents, draft.Conditions = 800_000, "Board approval"
	if d, err = deals.EditLOI(ctx, buyer, dealID, draft); err != nil {
		t.Fatal(err)
	}
	if d.AmountCents != 800_000 || d.EscrowCents()+400_000 != d.AmountCents || d.LOI.Conditions != "Board approval" {
		t.Fatalf("deal = price %d upfront %d conditions %q", d.AmountCents, d.EscrowCents(), d.LOI.Conditions)
	}
	if d, err = deals.WalkAway(ctx, buyer, dealID, "Price"); err != nil || d.Status != models.DealCancelled {
		t.Fatalf("walk away = %s %v", d.Status, err)
	}
}

// A document filed by the platform goes in the seller's data room whoever
// signed last, and a buyer still can't write there themselves.
func TestSellerNoteIsFiledForTheSeller(t *testing.T) {
	acc, a := newTestAccount(t)
	pool, ctx := acc.pool, t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	dealID := dealAwaitingFunding(t, pool, seller, buyer, 900_000, "USD")
	dropFeeRows(t, pool, dealID)
	room := NewDataRoomService(pool, storage.NewLocal(t.TempDir()))
	svc := NewDealStructuresService(pool, a).WithDataRoom(room)
	if err := svc.ProposeSellerNote(ctx, buyer, dealID, noteInput(400_000)); err != nil {
		t.Fatal(err)
	}
	if err := svc.AcceptSellerNote(ctx, seller, dealID, shownNote(t, pool, seller, dealID, esigned("Seller Name"))); err != nil {
		t.Fatal(err)
	}
	if err := svc.CountersignSellerNote(ctx, buyer, dealID, shownNote(t, pool, buyer, dealID, esigned("Buyer Name"))); err != nil {
		t.Fatalf("countersign: %v", err)
	}

	var folder, product uuid.UUID
	rows, err := pool.Query(ctx, `SELECT f.name, f.uploaded_by, f.folder_id, f.product_id FROM data_room_files f
		JOIN listings l ON l.product_id = f.product_id JOIN deals d ON d.listing_id = l.id WHERE d.id = $1 ORDER BY f.created_at`, dealID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		var by uuid.UUID
		if err := rows.Scan(&name, &by, &folder, &product); err != nil {
			t.Fatal(err)
		}
		if by != seller {
			t.Errorf("%s was filed by %s, want the seller", name, by)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(names) != 2 || !strings.Contains(names[1], "countersigned") {
		t.Fatalf("filed = %v", names)
	}
	if _, err := room.UploadFile(ctx, buyer, product, folder, "mine.txt", []byte("hello")); err == nil {
		t.Fatal("a buyer wrote to the seller's data room")
	}
}

// Filing is a convenience copy: when storage is down the signature still stands
// and the signer is told so.
func TestFilingFailureDoesNotFailTheSignature(t *testing.T) {
	acc, a := newTestAccount(t)
	pool, ctx := acc.pool, t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	dealID := dealAwaitingFunding(t, pool, seller, buyer, 900_000, "USD")
	dropFeeRows(t, pool, dealID)
	exec(t, pool, `UPDATE deals SET sale_type = 'share' WHERE id = $1`, dealID)
	svc := NewDealStructuresService(pool, a).WithDataRoom(NewDataRoomService(pool, nil)) // no storage
	if err := svc.SaveDisclosure(ctx, seller, dealID, "Delaware", true); err != nil {
		t.Fatalf("disclosure: %v", err)
	}
	if err := svc.ProposeSellerNote(ctx, buyer, dealID, noteInput(400_000)); err != nil {
		t.Fatal(err)
	}
	if err := svc.AcceptSellerNote(ctx, seller, dealID, shownNote(t, pool, seller, dealID, esigned("Seller Name"))); err != nil {
		t.Fatalf("accept: %v", err)
	}
	if err := svc.CountersignSellerNote(ctx, buyer, dealID, shownNote(t, pool, buyer, dealID, esigned("Buyer Name"))); err != nil {
		t.Fatalf("countersign: %v", err)
	}
	view, err := svc.Structures(ctx, buyer, dealID)
	if err != nil || view.SellerNote.BuyerSignedAt == "" || view.Disclosure == nil {
		t.Fatalf("saved state = %+v %v", view.SellerNote, err)
	}
}

// The identity threshold applies where the buyer commits, not only to the first offer.
func TestIdentityThresholdThroughTheLOI(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	exec(t, pool, `UPDATE users SET kyc_status = 'unverified' WHERE id = ANY($1)`, []uuid.UUID{seller, buyer})
	deals := NewDealService(pool)
	dealID, draft := loiDeal(t, pool, seller, buyer, 900_000)

	raised := draft
	raised.AmountCents = 2_000_000
	_, err := deals.EditLOI(ctx, buyer, dealID, raised)
	wantCode(t, err, "IDENTITY_REQUIRED")
	if _, err := deals.EditLOI(ctx, seller, dealID, raised); err != nil {
		t.Fatalf("the seller's edit must not depend on the buyer: %v", err)
	}
	// The buyer can still discuss the other terms, and bring the price back down.
	raised.Conditions = "Board approval"
	if _, err := deals.EditLOI(ctx, buyer, dealID, raised); err != nil {
		t.Fatal(err)
	}
	_, err = deals.SignLOI(ctx, buyer, dealID, shownLOI(t, pool, buyer, dealID, esigned("Buyer Name")))
	wantCode(t, err, "IDENTITY_REQUIRED")
	if _, err := deals.SignLOI(ctx, seller, dealID, shownLOI(t, pool, seller, dealID, esigned("Seller Name"))); err != nil {
		t.Fatalf("the seller signs whatever the buyer's status: %v", err)
	}

	// A letter signed before this rule: the binding agreements check again.
	exec(t, pool, `UPDATE deals SET status = 'awaiting_signatures' WHERE id = $1`, dealID)
	kind := models.AgreementNonCompeteSupport
	_, err = deals.SignAgreement(ctx, buyer, dealID, kind, shownAgreement(t, pool, dealID, kind, esigned("Buyer Name")))
	wantCode(t, err, "IDENTITY_REQUIRED")
	if _, err := deals.SignAgreement(ctx, seller, dealID, kind, shownAgreement(t, pool, dealID, kind, esigned("Seller Name"))); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `UPDATE users SET kyc_status = 'verified' WHERE id = $1`, buyer)
	if _, err := deals.SignAgreement(ctx, buyer, dealID, kind, shownAgreement(t, pool, dealID, kind, esigned("Buyer Name"))); err != nil {
		t.Fatal(err)
	}
}
