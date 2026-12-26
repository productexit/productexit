package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/stripebilling"
)

// disputeChanged follows a card chargeback. While the bank decides, what the
// payment bought is suspended and its boost is ended, because the money is
// already gone. Winning restores the right; losing counts as a full refund.
// Stripe's events can arrive in any order, so each acts on the dispute's status.
func (s *BillingService) disputeChanged(ctx context.Context, tx pgx.Tx, typ string, d stripebilling.Dispute) error {
	purchases, err := repos.PurchasesOfPayment(ctx, tx, d.PaymentIntent)
	if err != nil {
		return err
	}
	if len(purchases) == 0 {
		if d.Status == "won" || d.Status == "warning_closed" {
			return repos.CloseDisputeTasks(ctx, tx, models.TaskPaymentDispute, d.ID, "Stripe closed the dispute in our favour.")
		}
		metrics.Fail(ctx, errors.New("a disputed payment matches no purchase"))
		slog.ErrorContext(ctx, "a disputed payment matches no purchase: check it in Stripe", "dispute", d.ID)
		return repos.InsertAdminTaskOnce(ctx, tx, models.TaskPaymentDispute, fmt.Sprintf(
			"A payment was disputed that we can't match to a purchase, so nothing was suspended. Look it up in Stripe and answer it before the deadline (dispute %s). The admin named here isn't involved.", d.ID))
	}
	buyer := purchases[0].UserID
	audit := func(action string) error {
		return repos.AddSystemAudit(ctx, tx, action, "dispute", uuid.NewSHA1(uuid.NameSpaceOID, []byte(d.ID)), map[string]any{
			"dispute": d.ID, "paymentIntent": d.PaymentIntent, "status": d.Status, "reason": d.Reason, "userId": buyer,
		})
	}

	switch {
	case d.Status == "won" || d.Status == "warning_closed":
		// Noted even when it was never suspended, so a late "created" event does nothing.
		if _, err := repos.MarkPurchasesDisputed(ctx, tx, d.PaymentIntent, d.ID); err != nil {
			return err
		}
		if err := repos.RestoreAfterDispute(ctx, tx, d.ID); err != nil {
			return err
		}
		if err := repos.CloseDisputeTasks(ctx, tx, models.TaskPaymentDispute, d.ID, "Stripe closed the dispute in our favour."); err != nil {
			return err
		}
		return audit("billing.dispute_won")

	case d.Status == "lost" || d.Status == "prevented": // prevented: settled by giving the money back
		if _, err := repos.MarkPurchasesDisputed(ctx, tx, d.PaymentIntent, d.ID); err != nil {
			return err
		}
		// The bank returned the money, so no refund is owed on a boost either.
		if err := boostCharged(ctx, tx, d.PaymentIntent, d.Amount, true); err != nil {
			return err
		}
		if _, err := repos.RefundPurchases(ctx, tx, d.PaymentIntent); err != nil {
			return err
		}
		if err := repos.CancelPaymentSubscriptions(ctx, tx, d.PaymentIntent); err != nil {
			return err
		}
		if err := repos.CloseDisputeTasks(ctx, tx, models.TaskPaymentDispute, d.ID, "The dispute was lost: the payment counts as refunded."); err != nil {
			return err
		}
		return audit("billing.dispute_lost")

	case strings.HasPrefix(d.Status, "warning_"):
		// An inquiry: no money has moved, but it can become a dispute.
		if typ != "charge.dispute.created" {
			return nil
		}
		return repos.InsertUserTask(ctx, tx, models.TaskPaymentDispute, buyer, fmt.Sprintf(
			"The bank is asking about a payment for %s. Answer it in Stripe before the deadline (dispute %s).", purchases[0].ProductKey, d.ID))
	}

	fresh, err := repos.MarkPurchasesDisputed(ctx, tx, d.PaymentIntent, d.ID)
	if err != nil || !fresh {
		return err
	}
	if err := repos.SuspendForDispute(ctx, tx, d.PaymentIntent, d.ID); err != nil {
		return err
	}
	detail := fmt.Sprintf("A payment for %s was disputed, so what it bought is suspended. Answer it in Stripe before the deadline (dispute %s).",
		purchases[0].ProductKey, d.ID)
	for _, p := range purchases {
		if p.EntitlementID == nil {
			continue
		}
		product, err := repos.GetBillingProduct(ctx, tx, p.ProductKey)
		if err != nil {
			return err
		}
		if product.IsBoost() {
			detail += " Its boost has ended and won't restart, even if the dispute is won."
		}
		if err := boostEntitlementRevoked(ctx, tx, *p.EntitlementID, nil); err != nil {
			return err
		}
	}
	if err := repos.InsertUserTask(ctx, tx, models.TaskPaymentDispute, buyer, detail); err != nil {
		return err
	}
	return audit("billing.dispute_opened")
}

// linkPayment finds the purchase a payment belongs to when it isn't on record:
// newer Stripe API versions leave the payment out of invoice events, so a
// subscription's purchases have only the invoice. It runs before the
// transaction opens. A refusal from Stripe leaves the payment unmatched.
func (s *BillingService) linkPayment(ctx context.Context, client *stripebilling.Client, paymentIntent string) error {
	if client == nil || paymentIntent == "" {
		return nil
	}
	if known, err := repos.PaymentKnown(ctx, s.pool, paymentIntent); err != nil || known {
		return err
	}
	invoice, err := client.InvoiceOfPayment(ctx, paymentIntent)
	var refused *stripebilling.APIError
	if errors.As(err, &refused) && refused.Status >= 400 && refused.Status < 500 && refused.Status != 429 {
		metrics.Fail(ctx, fmt.Errorf("look up a payment's invoice: %w", err))
		slog.ErrorContext(ctx, "look up a payment's invoice", "err", err)
		return nil
	}
	if err != nil {
		return billingStripeFailure(ctx, "find the invoice of a payment", err)
	}
	if invoice == "" {
		return nil
	}
	return repos.SetInvoicePayment(ctx, s.pool, invoice, paymentIntent)
}
