package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/stripebilling"
)

// brokerFeeStartKey records when broker-fee invoicing first ran. Only deals
// completed after it are invoiced, so switching the feature on never backfills
// invoices for deals completed before anyone decided how their tax applies.
const brokerFeeStartKey = "broker_fee_invoicing_from"

// billBrokerFees issues each completed deal's success fee as a separate Product
// Exit invoice. The fee was already collected through Escrow.com, so the
// invoice is issued as paid: it is a compliant document, not a second charge.
// Does nothing unless platform_settings.broker_fee_invoicing is on and Stripe
// is configured. Each step uses an idempotency key derived from the deal.
func (s *DealStructuresService) billBrokerFees(ctx context.Context) {
	if s.billing == nil {
		return
	}
	var enabled bool
	if err := repos.GetSetting(ctx, s.pool, "broker_fee_invoicing", &enabled); err != nil || !enabled {
		scheduleFailed(ctx, "broker fee billing", err)
		return
	}
	client, _ := s.billing.stripeConfig()
	if client == nil {
		return
	}
	now := s.now().UTC()
	if _, err := repos.SetSettingIfMissing(ctx, s.pool, brokerFeeStartKey, now.Format(time.RFC3339)); err != nil {
		metrics.Fail(ctx, fmt.Errorf("broker fee invoicing start: %w", err))
		slog.ErrorContext(ctx, "broker fee invoicing start", "err", err)
		return
	}
	var fromText string
	if err := repos.GetSetting(ctx, s.pool, brokerFeeStartKey, &fromText); err != nil {
		scheduleFailed(ctx, "broker fee billing", err)
		return
	}
	since, err := time.Parse(time.RFC3339, fromText)
	if err != nil {
		metrics.Fail(ctx, errors.New("broker fee invoicing start is not a time"))
		slog.ErrorContext(ctx, "broker fee invoicing start is not a time", "value", fromText)
		return
	}
	due, err := repos.DueBrokerFees(ctx, s.pool, since, 50)
	if err != nil {
		scheduleFailed(ctx, "broker fee billing", err)
		return
	}
	for _, f := range due {
		if err := s.issueBrokerFee(ctx, client, f); err != nil {
			metrics.Fail(ctx, fmt.Errorf("broker fee invoice: %w", err))
			slog.ErrorContext(ctx, "broker fee invoice failed", "deal", f.DealID, "err", err)
		}
	}
}

func (s *DealStructuresService) issueBrokerFee(ctx context.Context, client *stripebilling.Client, f repos.BrokerFeeRow) error {
	fee := feeCents(f.AmountCents, f.FeeBps)
	if fee <= 0 {
		return nil
	}
	customerID, err := s.billing.ensureCustomer(ctx, client, f.SellerID)
	if err != nil {
		return err
	}
	c, err := repos.DealLegalFor(ctx, s.pool, f.DealID)
	if err != nil {
		return err
	}
	autoTax, err := s.billing.automaticTax(ctx)
	if err != nil {
		return err
	}
	currency := strings.ToLower(f.Currency)
	key := f.DealID.String()
	invoiceID, err := client.CreateInvoice(ctx, customerID, currency, feeInvoiceDays, autoTax,
		map[string]string{"deal_id": key, "kind": "broker_fee"}, "broker-fee-invoice-"+key)
	if err != nil {
		return billingStripeFailure(ctx, "create broker fee invoice", err)
	}
	if err := client.CreateInvoiceItem(ctx, customerID, invoiceID, fee, currency,
		"Product Exit success fee, deal "+c.Reference, "broker-fee-item-"+key); err != nil {
		return billingStripeFailure(ctx, "create broker fee invoice item", err)
	}
	if err := client.FinalizeInvoice(ctx, invoiceID, "broker-fee-finalize-"+key); err != nil {
		return billingStripeFailure(ctx, "finalise broker fee invoice", err)
	}
	if err := client.PayInvoiceOutOfBand(ctx, invoiceID, "broker-fee-paid-"+key); err != nil {
		return billingStripeFailure(ctx, "mark broker fee invoice paid", err)
	}
	return repos.MarkBrokerFeeInvoiced(ctx, s.pool, f.DealID, invoiceID)
}
