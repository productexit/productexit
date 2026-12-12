package service

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

type disputeRow struct {
	status, outcome, note string
	by                    *uuid.UUID
	resolved              bool
}

func (f disputeFixture) dispute(t *testing.T) disputeRow {
	t.Helper()
	var d disputeRow
	if err := f.pool.QueryRow(context.Background(), `SELECT status, COALESCE(outcome, ''), resolution_note, resolved_by, resolved_at IS NOT NULL
		FROM disputes WHERE id = $1`, f.disputeID).Scan(&d.status, &d.outcome, &d.note, &d.by, &d.resolved); err != nil {
		t.Fatal(err)
	}
	return d
}

// Escrow.com ending a deal ends the dispute on it, so it leaves the staff queue.
func TestEscrowEndClosesOpenDispute(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct{ asset, deal string }{
		{"disbursed_to_beneficiary", models.DealCompleted},
		{"disbursed_to_payer", models.DealRefunded},
	} {
		t.Run(c.deal, func(t *testing.T) {
			f := newFundedEscrow(t)
			(&f).dispute(t)
			before, err := repos.OpenDisputeCount(ctx, f.pool)
			if err != nil {
				t.Fatal(err)
			}
			f.escrow(t, map[string]any{"secured": true, c.asset: true})
			if deal, _ := f.status(t); deal != c.deal {
				t.Fatalf("deal = %s", deal)
			}
			d := f.disputeFixture.dispute(t)
			if d.status != "resolved" || d.outcome != models.OutcomeReferToEscrow || d.note == "" || d.by != nil || !d.resolved {
				t.Fatalf("dispute = %+v", d)
			}
			if after, _ := repos.OpenDisputeCount(ctx, f.pool); after != before-1 {
				t.Fatalf("open disputes went from %d to %d", before, after)
			}
			var audited int
			_ = f.pool.QueryRow(ctx, `SELECT count(*)::int FROM audit_log WHERE action = 'deal.dispute_resolved' AND entity_id = $1 AND actor_id IS NULL`,
				f.dealID.String()).Scan(&audited)
			if audited != 1 {
				t.Fatalf("audit rows = %d", audited)
			}
			// The staff page of a system resolution still loads.
			if got, err := f.admin.DisputeDetail(ctx, f.adminID, f.disputeID); err != nil || got.CanResolve {
				t.Fatalf("detail: %v canResolve=%v", err, got.CanResolve)
			}
		})
	}
}

// Disputes left open by deals that ended before that fix can be closed by staff.
func TestResolveDisputeOnEndedDeal(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct{ deal, asked, recorded string }{
		{models.DealCompleted, models.OutcomeResume, models.OutcomeReferToEscrow},
		{models.DealRefunded, models.OutcomeCancel, models.OutcomeReferToEscrow},
		{models.DealCancelled, models.OutcomeReferToEscrow, models.OutcomeCancel},
	} {
		t.Run(c.deal, func(t *testing.T) {
			f := openDispute(t, "Stuck"+c.deal)
			exec(t, f.pool, `UPDATE deals SET status = $2, completed_at = now() WHERE id = $1`, f.dealID, c.deal)
			_, listingBefore := f.status(t)
			if err := f.admin.ResolveDispute(ctx, f.adminID, f.disputeID, c.asked, "Already settled."); err != nil {
				t.Fatal(err)
			}
			d := f.dispute(t)
			if d.status != "resolved" || d.outcome != c.recorded || d.by == nil || *d.by != f.adminID || d.note != "Already settled." {
				t.Fatalf("dispute = %+v", d)
			}
			if deal, listing := f.status(t); deal != c.deal || listing != listingBefore {
				t.Fatalf("closing it moved the deal: deal=%s listing=%s", deal, listing)
			}
			var ended string
			_ = f.pool.QueryRow(ctx, `SELECT data->>'dealEnded' FROM deal_events WHERE deal_id = $1 AND kind = 'dispute_resolved'`, f.dealID).Scan(&ended)
			if ended != c.deal {
				t.Fatalf("event dealEnded = %q", ended)
			}
			wantCode(t, f.admin.ResolveDispute(ctx, f.adminID, f.disputeID, c.asked, "Again."), "CONFLICT")
		})
	}
}
