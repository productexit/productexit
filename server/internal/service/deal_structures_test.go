package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/storage"
)

func TestAmortizeClearsThePrincipal(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name      string
		principal int64
		rateBps   int
		term      int
		freq      string
	}{
		{"interest free monthly", 100_000, 0, 12, "monthly"},
		{"12% monthly", 1_000_000, 1200, 12, "monthly"},
		{"8% quarterly", 5_000_000, 800, 12, "quarterly"},
		{"long term", 2_500_000, 650, 60, "monthly"},
	}
	for _, c := range cases {
		rows, err := amortize(c.principal, c.rateBps, c.term, c.freq, start)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		var sum, interest int64
		for i, r := range rows {
			sum += r.PrincipalCents
			interest += r.InterestCents
			if r.Seq != i+1 {
				t.Fatalf("%s: seq %d at %d", c.name, r.Seq, i)
			}
			if i > 0 && !r.DueOn.After(rows[i-1].DueOn) {
				t.Fatalf("%s: due dates not increasing", c.name)
			}
		}
		if sum != c.principal {
			t.Fatalf("%s: principal parts sum to %d, want %d", c.name, sum, c.principal)
		}
		if c.rateBps == 0 && interest != 0 {
			t.Fatalf("%s: interest-free note charged %d", c.name, interest)
		}
		if c.rateBps > 0 && interest <= 0 {
			t.Fatalf("%s: no interest charged", c.name)
		}
	}
	if _, err := amortize(1000, 500, 4, "quarterly", start); err == nil {
		t.Fatal("a quarterly term that isn't whole quarters was accepted")
	}
}

func TestEscrowCentsUsesUpfrontOnlyWithANote(t *testing.T) {
	up := int64(40_000)
	if got := (models.Deal{AmountCents: 100_000}).EscrowCents(); got != 100_000 {
		t.Fatalf("no note: escrow = %d", got)
	}
	if got := (models.Deal{AmountCents: 100_000, UpfrontCents: &up}).EscrowCents(); got != 40_000 {
		t.Fatalf("with note: escrow = %d", got)
	}
}

func TestShareSaleSellerNoteAndEarnout(t *testing.T) {
	acc, authSvc := newTestAccount(t)
	ctx := context.Background()
	const pw = "a-long-password"
	seller, _ := authSvc.Signup(ctx, "ds-s-"+uuid.NewString()+"@example.com", pw, "Seller")
	buyer, _ := authSvc.Signup(ctx, "ds-b-"+uuid.NewString()+"@example.com", pw, "Buyer")
	outsider, _ := authSvc.Signup(ctx, "ds-o-"+uuid.NewString()+"@example.com", pw, "Outsider")
	markVerified(t, acc, seller.User.ID, buyer.User.ID)
	dealID, cleanup := insertTestDeal(t, acc, seller.User.ID, buyer.User.ID, 1_000_000, 1000)
	t.Cleanup(cleanup)
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = acc.pool.Exec(bg, `DELETE FROM earnout_measurements WHERE deal_id = $1`, dealID)
		_, _ = acc.pool.Exec(bg, `DELETE FROM earnouts WHERE deal_id = $1`, dealID)
		_, _ = acc.pool.Exec(bg, `DELETE FROM support_sessions WHERE deal_id = $1`, dealID)
		_, _ = acc.pool.Exec(bg, `DELETE FROM transition_plans WHERE deal_id = $1`, dealID)
		_, _ = acc.pool.Exec(bg, `DELETE FROM deal_installments WHERE deal_id = $1`, dealID)
		_, _ = acc.pool.Exec(bg, `DELETE FROM seller_notes WHERE deal_id = $1`, dealID)
		_, _ = acc.pool.Exec(bg, `DELETE FROM deal_disclosures WHERE deal_id = $1`, dealID)
	})
	// An open deal in due diligence, as a share sale.
	if _, err := acc.pool.Exec(ctx, `UPDATE deals SET status = 'due_diligence', sale_type = 'share' WHERE id = $1`, dealID); err != nil {
		t.Fatal(err)
	}
	svc := NewDealStructuresService(acc.pool, authSvc).WithDataRoom(NewDataRoomService(acc.pool, storage.NewLocal(t.TempDir())))

	// 28.1 disclosure: jurisdiction and the liabilities confirmation are both needed.
	if err := svc.SaveDisclosure(ctx, seller.User.ID, dealID, "Delaware", false); err == nil {
		t.Fatal("disclosure accepted without the liabilities confirmation")
	}
	if err := svc.SaveDisclosure(ctx, outsider.User.ID, dealID, "Delaware", true); err == nil {
		t.Fatal("outsider saved a disclosure")
	}
	if err := svc.SaveDisclosure(ctx, seller.User.ID, dealID, "Delaware", true); err != nil {
		t.Fatal(err)
	}

	// The disclosure is filed in the Legal folder.
	var legalFiles int
	if err := acc.pool.QueryRow(ctx, `SELECT count(*) FROM data_room_files f JOIN data_room_folders fo ON fo.id = f.folder_id
		JOIN listings l ON l.product_id = f.product_id JOIN deals d ON d.listing_id = l.id
		WHERE d.id = $1 AND fo.name = 'Legal' AND f.name LIKE 'share-disclosure-%'`, dealID).Scan(&legalFiles); err != nil || legalFiles != 1 {
		t.Fatalf("disclosure in Legal folder: %d, %v", legalFiles, err)
	}

	// 28.2 seller note: the buyer proposes, the seller accepts, the upfront part is escrowed.
	bad := SellerNoteInput{PrincipalCents: 1_000_000, RateBps: 800, TermMonths: 12, Frequency: "monthly"}
	if err := svc.ProposeSellerNote(ctx, buyer.User.ID, dealID, bad); err == nil {
		t.Fatal("a note for the whole price was accepted")
	}
	note := SellerNoteInput{PrincipalCents: 400_000, RateBps: 800, TermMonths: 12, Frequency: "monthly"}
	if err := svc.ProposeSellerNote(ctx, buyer.User.ID, dealID, note); err != nil {
		t.Fatal(err)
	}
	if err := svc.AcceptSellerNote(ctx, seller.User.ID, dealID, shownNote(t, acc.pool, seller.User.ID, dealID, esigned("Seller Name"))); err != nil {
		t.Fatal(err)
	}
	var upfront *int64
	var structure string
	if err := acc.pool.QueryRow(ctx, `SELECT upfront_cents, payment_structure FROM deals WHERE id = $1`, dealID).Scan(&upfront, &structure); err != nil {
		t.Fatal(err)
	}
	if upfront == nil || *upfront != 600_000 || structure != "seller_note" {
		t.Fatalf("upfront = %v, structure = %s", upfront, structure)
	}
	// A note can't be changed once agreed.
	if err := svc.ProposeSellerNote(ctx, buyer.User.ID, dealID, note); err == nil {
		t.Fatal("agreed note was changed")
	}

	sum, err := svc.Structures(ctx, buyer.User.ID, dealID)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Disclosure == nil || sum.SellerNote == nil || len(sum.Installments) != 12 || sum.SellerNote.UpfrontCents != 600_000 {
		t.Fatalf("structures = %+v", sum)
	}
	// Both parties confirm the first payment: it becomes paid.
	first := sum.Installments[0].ID
	if err := svc.ConfirmInstallment(ctx, buyer.User.ID, dealID, uuid.MustParse(first)); err != nil {
		t.Fatal(err)
	}
	if err := svc.ConfirmInstallment(ctx, seller.User.ID, dealID, uuid.MustParse(first)); err != nil {
		t.Fatal(err)
	}
	sum, _ = svc.Structures(ctx, buyer.User.ID, dealID)
	if sum.Installments[0].PaidAt == nil {
		t.Fatal("payment confirmed by both parties is not paid")
	}
	// The outsider sees nothing.
	if _, err := svc.Structures(ctx, outsider.User.ID, dealID); err == nil {
		t.Fatal("outsider read the deal structure")
	}

	// 28.3 earnout: a revenue share, agreed before close; measurements start at completion.
	pct := 1000
	if err := svc.ProposeEarnout(ctx, buyer.User.ID, dealID, EarnoutInput{Kind: "revenue_share", PercentBps: &pct, Months: 6, IntervalMonths: 3}); err != nil {
		t.Fatal(err)
	}
	if err := svc.AcceptEarnout(ctx, seller.User.ID, dealID, shownEarnout(t, acc.pool, seller.User.ID, dealID, esigned("Seller Name"))); err != nil {
		t.Fatal(err)
	}
	// Close the deal and create the measurement dates, as markReleased does.
	if _, err := acc.pool.Exec(ctx, `UPDATE deals SET status = 'completed', completed_at = now() WHERE id = $1`, dealID); err != nil {
		t.Fatal(err)
	}
	if err := repos.CreateEarnoutSchedule(ctx, acc.pool, dealID, time.Now()); err != nil {
		t.Fatal(err)
	}
	// Move the first measurement into the past, with revenue for its months, and run the job.
	exec(t, acc.pool, `INSERT INTO product_metrics (product_id, period, source, mrr_cents, revenue_cents)
		SELECT l.product_id, (date_trunc('month', now()) - make_interval(months => g))::date, 'stripe', 1000, 1000
		FROM deals d JOIN listings l ON l.id = d.listing_id, generate_series(0, 6) g WHERE d.id = $1`, dealID)
	if _, err := acc.pool.Exec(ctx, `UPDATE earnout_measurements SET measure_on = current_date - 3 WHERE deal_id = $1 AND seq = 1`, dealID); err != nil {
		t.Fatal(err)
	}
	svc.RunOnce(ctx)
	sum, _ = svc.Structures(ctx, buyer.User.ID, dealID)
	if len(sum.Measurements) != 2 || sum.Measurements[0].Status != "measured" {
		t.Fatalf("measurements = %+v", sum.Measurements)
	}
	m := uuid.MustParse(sum.Measurements[0].ID)
	if err := svc.ConfirmMeasurement(ctx, buyer.User.ID, dealID, m); err != nil {
		t.Fatal(err)
	}
	if err := svc.ConfirmMeasurement(ctx, seller.User.ID, dealID, m); err != nil {
		t.Fatal(err)
	}

	// 28.4 transition plan and support tracker: sessions are logged after close and confirmed by the buyer.
	plan := TransitionPlanInput{HoursPerWeek: 4, DurationWeeks: 8, Channels: []string{"email", "call"}, Tasks: []string{"Hand over the repo"}}
	if err := svc.SaveTransitionPlan(ctx, buyer.User.ID, dealID, plan); err == nil {
		t.Fatal("buyer saved the seller's plan")
	}
	if err := svc.SaveTransitionPlan(ctx, seller.User.ID, dealID, plan); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveTransitionPlan(ctx, seller.User.ID, dealID, TransitionPlanInput{HoursPerWeek: 4, DurationWeeks: 8, Channels: []string{"fax"}}); err == nil {
		t.Fatal("unknown channel accepted")
	}
	sid, err := svc.LogSupportSession(ctx, seller.User.ID, dealID, 2.5, "2026-06-01", "Walked through billing")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LogSupportSession(ctx, seller.User.ID, dealID, 30, "2026-06-01", ""); err == nil {
		t.Fatal("a 30-hour session was accepted")
	}
	if err := svc.ConfirmSupportSession(ctx, buyer.User.ID, dealID, sid); err != nil {
		t.Fatal(err)
	}
	sum, _ = svc.Structures(ctx, buyer.User.ID, dealID)
	if sum.TransitionPlan == nil || sum.TransitionPlan.HoursAgreed != 32 || sum.TransitionPlan.HoursUsed != 2.5 {
		t.Fatalf("transition plan = %+v", sum.TransitionPlan)
	}
}
