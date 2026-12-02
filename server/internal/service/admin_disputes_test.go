package service

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/models"
)

type disputeFixture struct {
	pool                 *pgxpool.Pool
	admin                *AdminService
	deals                *DealService
	seller, buyer        uuid.UUID
	adminID, supportID   uuid.UUID
	productID, listingID uuid.UUID
	dealID, disputeID    uuid.UUID
}

// openDispute builds a deal that the buyer then disputes.
func openDispute(t *testing.T, name string) disputeFixture {
	t.Helper()
	pool := newTestPool(t)
	ctx := context.Background()
	f := disputeFixture{pool: pool, deals: NewDealService(pool)}
	f.admin = NewAdminService(pool).WithDeals(f.deals)
	f.seller, f.buyer = newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	exec(t, pool, `UPDATE users SET kyc_status = 'verified' WHERE id = $1`, f.buyer) // offers of $10,000+ need it
	cleanupUsers(t, pool, f.seller, f.buyer)
	f.adminID, f.supportID = newStaff(t, pool, models.RoleAdmin), newStaff(t, pool, models.RoleSupport)

	studio, offers := NewStudioService(pool), NewOfferService(pool)
	p := readyDraft(t, pool, f.seller, name)
	p, err := studio.Publish(ctx, f.seller, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	f.productID, f.listingID = p.ID, p.Listing.ID
	ref, err := offers.MakeOffer(ctx, f.buyer, f.listingID, MakeOfferInput{AmountCents: 4_000_000})
	if err != nil {
		t.Fatal(err)
	}
	if f.dealID, err = offers.Accept(ctx, f.seller, ref.ID, AcceptOfferInput{Signing: esigned("Seller")}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.deals.RaiseIssue(ctx, f.buyer, f.dealID, "The seller stopped replying."); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM disputes WHERE deal_id = $1`, f.dealID).Scan(&f.disputeID); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f disputeFixture) status(t *testing.T) (deal, listing string) {
	t.Helper()
	_ = f.pool.QueryRow(context.Background(), `SELECT status FROM deals WHERE id = $1`, f.dealID).Scan(&deal)
	_ = f.pool.QueryRow(context.Background(), `SELECT status FROM listings WHERE id = $1`, f.listingID).Scan(&listing)
	return deal, listing
}

func TestDisputeQueueNotesAndResume(t *testing.T) {
	f := openDispute(t, "Disputeone")
	ctx := context.Background()

	page, err := f.admin.Disputes(ctx, f.supportID, "open", "")
	if err != nil {
		t.Fatal(err)
	}
	var row *models.AdminDisputeRow
	for i := range page.Disputes {
		if page.Disputes[i].ID == f.disputeID {
			row = &page.Disputes[i]
		}
	}
	if row == nil || row.ListingName != "Disputeone" || row.AmountCents != 4_000_000 ||
		row.StatusBeforeDispute == nil || *row.StatusBeforeDispute != models.DealAwaitingSignatures {
		t.Fatalf("queue row = %+v", row)
	}
	_, err = f.admin.Disputes(ctx, f.buyer, "open", "")
	wantCode(t, err, "FORBIDDEN")

	// Opening the dispute is a staff view of the deal room, and it's audited.
	d, err := f.admin.DisputeDetail(ctx, f.supportID, f.disputeID)
	if err != nil || d.Deal.ViewerRole != "staff" || d.CanResolve || len(d.Deal.Agreements) == 0 {
		t.Fatalf("detail: %v %+v", err, d.Deal.ViewerRole)
	}
	var views int
	_ = f.pool.QueryRow(ctx, `SELECT count(*)::int FROM audit_log WHERE action = 'deal.staff_viewed' AND entity_id = $1`, f.dealID.String()).Scan(&views)
	if views != 1 {
		t.Fatalf("staff views audited = %d", views)
	}

	// Internal notes stay private; notes to the parties reach the deal room and both inboxes.
	if err := f.admin.AddDisputeNote(ctx, f.supportID, f.disputeID, "Seller has history of this.", models.NoteInternal); err != nil {
		t.Fatal(err)
	}
	if err := f.admin.AddDisputeNote(ctx, f.supportID, f.disputeID, "Please reply within 48 hours.", models.NoteParties); err != nil {
		t.Fatal(err)
	}
	wantCode(t, f.admin.AddDisputeNote(ctx, f.supportID, f.disputeID, "x", "everyone"), "VALIDATION_FAILED")
	room, err := f.deals.Get(ctx, f.buyer, f.dealID)
	if err != nil {
		t.Fatal(err)
	}
	support, leaked := 0, false
	for _, a := range room.Activity {
		if a.Kind == "support" && a.Body == "Please reply within 48 hours." && a.ActorName != nil && *a.ActorName == "Product Exit support" {
			support++
		}
		if a.Body == "Seller has history of this." {
			leaked = true
		}
	}
	if support != 1 || leaked {
		t.Fatalf("deal room timeline: support=%d leaked=%v", support, leaked)
	}
	for _, u := range []uuid.UUID{f.buyer, f.seller} {
		if rows := outboxRows(t, f.pool, u, "deal_support_message"); len(rows) != 1 {
			t.Fatalf("support emails for %s = %v", u, rows)
		}
	}
	if d, _ = f.admin.DisputeDetail(ctx, f.adminID, f.disputeID); len(d.Notes) != 2 || !d.CanResolve {
		t.Fatalf("staff notes = %d canResolve=%v", len(d.Notes), d.CanResolve)
	}

	// Only an admin resolves; the deal goes back to where it was.
	wantCode(t, f.admin.ResolveDispute(ctx, f.supportID, f.disputeID, models.OutcomeResume, "ok"), "FORBIDDEN")
	wantCode(t, f.admin.ResolveDispute(ctx, f.adminID, f.disputeID, "bogus", "ok"), "VALIDATION_FAILED")
	wantCode(t, f.admin.ResolveDispute(ctx, f.adminID, f.disputeID, models.OutcomeResume, " "), "VALIDATION_FAILED")
	if err := f.admin.ResolveDispute(ctx, f.adminID, f.disputeID, models.OutcomeResume, "Both parties are back in touch."); err != nil {
		t.Fatal(err)
	}
	if deal, _ := f.status(t); deal != models.DealAwaitingSignatures {
		t.Fatalf("deal status = %s", deal)
	}
	wantCode(t, f.admin.ResolveDispute(ctx, f.adminID, f.disputeID, models.OutcomeResume, "again"), "CONFLICT")
	for _, u := range []uuid.UUID{f.buyer, f.seller} {
		if rows := outboxRows(t, f.pool, u, "deal_dispute_resolved"); len(rows) != 1 {
			t.Fatalf("resolution emails for %s = %v", u, rows)
		}
	}
	var by *uuid.UUID
	var outcome string
	_ = f.pool.QueryRow(ctx, `SELECT resolved_by, outcome FROM disputes WHERE id = $1`, f.disputeID).Scan(&by, &outcome)
	if by == nil || *by != f.adminID || outcome != models.OutcomeResume {
		t.Fatalf("dispute row: by=%v outcome=%s", by, outcome)
	}
	// The party can raise a new issue afterwards.
	if _, err := f.deals.RaiseIssue(ctx, f.seller, f.dealID, "Buyer is unresponsive."); err != nil {
		t.Fatalf("a resolved dispute shouldn't block a new one: %v", err)
	}
}

func TestDisputeCancelAndEscrowReferral(t *testing.T) {
	f := openDispute(t, "Disputetwo")
	ctx := context.Background()

	// Money is held: it can't be cancelled here, and Escrow.com decides it.
	exec(t, f.pool, `UPDATE deals SET funded_at = now() WHERE id = $1`, f.dealID)
	wantCode(t, f.admin.ResolveDispute(ctx, f.adminID, f.disputeID, models.OutcomeCancel, "cancel"), "CONFLICT")
	if err := f.admin.ResolveDispute(ctx, f.adminID, f.disputeID, models.OutcomeReferToEscrow, "Use Escrow.com's process."); err != nil {
		t.Fatal(err)
	}
	if deal, _ := f.status(t); deal != models.DealDisputed {
		t.Fatalf("a referred deal stays disputed, got %s", deal)
	}
	// The escrow syncer later refunds: nothing in the dispute flow blocks it.
	exec(t, f.pool, `UPDATE deals SET funded_at = NULL WHERE id = $1`, f.dealID)

	g := openDispute(t, "Disputethree")
	wantCode(t, g.admin.ResolveDispute(ctx, g.adminID, g.disputeID, models.OutcomeReferToEscrow, "nothing held"), "CONFLICT")
	if err := g.admin.ResolveDispute(ctx, g.adminID, g.disputeID, models.OutcomeCancel, "Seller withdrew."); err != nil {
		t.Fatal(err)
	}
	deal, listing := g.status(t)
	if deal != models.DealCancelled || listing != models.ListingPublished {
		t.Fatalf("after cancel: deal=%s listing=%s", deal, listing)
	}
}

func TestMessageReportReview(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	msgs := NewMessageService(pool)
	admin := NewAdminService(pool)
	seller, buyer, other := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer"), newUser(t, pool, "Other")
	cleanupUsers(t, pool, seller, buyer, other)
	adminID, support := newStaff(t, pool, models.RoleAdmin), newStaff(t, pool, models.RoleSupport)
	listing := publishedListing(t, pool, seller, "published")

	first, err := msgs.Inquire(ctx, buyer, listing, "Hello, interested.", nil)
	if err != nil {
		t.Fatal(err)
	}
	bad, err := msgs.Reply(ctx, seller, first.ConversationID, "Send money to my private account.", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := msgs.Report(ctx, buyer, bad.MessageID, "scam", "Asked for off-platform payment"); err != nil {
		t.Fatal(err)
	}

	reports, err := admin.MessageReports(ctx, support, "open")
	if err != nil {
		t.Fatal(err)
	}
	var got *models.ReportedMessage
	for i := range reports {
		if reports[i].MessageID == bad.MessageID {
			got = &reports[i]
		}
	}
	if got == nil || got.Sender.ID != seller || len(got.Reports) != 1 || len(got.Context) != 2 || got.Body != "Send money to my private account." {
		t.Fatalf("report = %+v", got)
	}
	wantCode(t, admin.ResolveMessageReport(ctx, support, bad.MessageID, models.ReportDismiss, ""), "FORBIDDEN")
	wantCode(t, admin.ResolveMessageReport(ctx, adminID, bad.MessageID, "banish", ""), "VALIDATION_FAILED")
	wantCode(t, admin.ResolveMessageReport(ctx, adminID, bad.MessageID, models.ReportSuspendSender, " "), "VALIDATION_FAILED")

	if err := admin.ResolveMessageReport(ctx, adminID, bad.MessageID, models.ReportRemoveMessage, ""); err != nil {
		t.Fatal(err)
	}
	conv, err := msgs.Conversation(ctx, buyer, first.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	last := conv.Messages[len(conv.Messages)-1]
	if last.Body != "Removed by Product Exit" || !last.Removed {
		t.Fatalf("both parties see the notice: %+v", last)
	}
	var original string
	_ = pool.QueryRow(ctx, `SELECT body FROM conversation_messages WHERE id = $1`, bad.MessageID).Scan(&original)
	if original != "Send money to my private account." {
		t.Fatalf("the original is kept for audit, got %q", original)
	}
	var notified int
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM notifications WHERE user_id = $1 AND kind = 'report_actioned'`, buyer).Scan(&notified)
	if notified != 1 {
		t.Fatalf("reporter notifications = %d", notified)
	}
	wantCode(t, admin.ResolveMessageReport(ctx, adminID, bad.MessageID, models.ReportDismiss, ""), "CONFLICT")
	if open, _ := admin.MessageReports(ctx, adminID, "open"); len(open) != 0 {
		for _, r := range open {
			if r.MessageID == bad.MessageID {
				t.Fatal("a closed report must leave the open queue")
			}
		}
	}

	// Suspending the sender goes through the normal suspension flow.
	bad2, _ := msgs.Reply(ctx, seller, first.ConversationID, "Another one.", nil)
	if err := msgs.Report(ctx, buyer, bad2.MessageID, "harassment", ""); err != nil {
		t.Fatal(err)
	}
	if err := admin.ResolveMessageReport(ctx, adminID, bad2.MessageID, models.ReportSuspendSender, "Repeated scam messages."); err != nil {
		t.Fatal(err)
	}
	var suspended bool
	_ = pool.QueryRow(ctx, `SELECT suspended_at IS NOT NULL FROM users WHERE id = $1`, seller).Scan(&suspended)
	if !suspended {
		t.Fatal("the sender should be suspended")
	}
	_ = pool.QueryRow(ctx, `UPDATE users SET suspended_at = NULL WHERE id = $1 RETURNING true`, seller).Scan(&suspended)
	exec(t, pool, `DELETE FROM audit_log WHERE entity_id = ANY($1)`, []string{seller.String(), bad.MessageID.String(), bad2.MessageID.String()})
}
