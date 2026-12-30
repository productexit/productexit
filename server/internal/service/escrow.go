package service

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/escrowcom"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/safego"
)

// escrowSyncBatch caps how many transactions one sync pass fetches.
const escrowSyncBatch = 50

// EscrowOptions configures Escrow.com funding.
type EscrowOptions struct {
	// WebBase is where parties view a transaction. Empty uses production.
	WebBase string
	// WebhookToken is the secret path segment of the webhook URL. Escrow.com
	// does not sign webhooks, so the token keeps strangers from triggering
	// syncs. The body is never trusted: every webhook re-fetches the
	// transaction from the API.
	WebhookToken string
	// PreviousWebhookToken is also accepted, so the token can be rotated
	// without refusing deliveries: set the new token, keep the old one here
	// until Escrow.com calls the new URL, then clear it.
	PreviousWebhookToken string
	// Production picks the production API when no base URL is set; anywhere
	// else the default is the sandbox, so a stray key can't move real money.
	// It also refuses webhooks without a token.
	Production bool
}

// EscrowService funds deals through Escrow.com. The buyer opens a transaction
// from the deal room; the buyer and seller then agree and pay on Escrow.com.
// Its state comes back by webhook, by a background sync, and when a party
// reopens the deal room, and moves the deal: funded → handover, released →
// completed, refunded → refunded.
type EscrowService struct {
	pool         *pgxpool.Pool
	client       *escrowcom.Client
	deals        *DealService
	webBase      string
	webhookToken string
	prevToken    string
	production   bool
	kick         chan struct{}
	settings     Settings
	clientCache  cachedClient[*escrowcom.Client]
}

// NewEscrowService creates an EscrowService. A nil client disables funding
// unless WithSettings supplies credentials. It tells deals whether funding is
// available.
func NewEscrowService(pool *pgxpool.Pool, client *escrowcom.Client, deals *DealService, opts EscrowOptions) *EscrowService {
	s := &EscrowService{
		pool:         pool,
		client:       client,
		deals:        deals,
		webBase:      opts.WebBase,
		webhookToken: opts.WebhookToken,
		prevToken:    opts.PreviousWebhookToken,
		production:   opts.Production,
		kick:         make(chan struct{}, 1),
	}
	if s.webBase == "" {
		s.webBase = escrowcom.ProductionWeb
	}
	if deals != nil {
		deals.withEscrow(s.availability)
	}
	return s
}

// WithSettings makes the Escrow.com credentials follow live settings
// (ESCROW_API_EMAIL, ESCROW_API_KEY, ESCROW_API_BASE, ESCROW_WEBHOOK_TOKEN,
// ESCROW_WEBHOOK_TOKEN_PREVIOUS),
// so an admin's change applies without a restart.
func (s *EscrowService) WithSettings(settings Settings) *EscrowService {
	s.settings = settings
	return s
}

// config returns the current client (nil when no API key is set), the site
// transactions link to, and the webhook token.
func (s *EscrowService) config() (client *escrowcom.Client, webBase, webhookToken string) {
	if s.settings == nil {
		return s.client, s.webBase, s.webhookToken
	}
	email, key := s.settings.Get("ESCROW_API_EMAIL"), s.settings.Get("ESCROW_API_KEY")
	base := s.settings.Get("ESCROW_API_BASE")
	if base == "" {
		base = escrowcom.SandboxAPI
		if s.production {
			base = escrowcom.ProductionAPI
		}
	}
	client = s.clientCache.get(email+"\x00"+key+"\x00"+base, email != "" && key != "", func() *escrowcom.Client {
		return escrowcom.New(email, key, base)
	})
	return client, escrowcom.WebBaseFor(base), s.settings.Get("ESCROW_WEBHOOK_TOKEN")
}

// previousWebhookToken is the token being rotated out, or "" when none is set.
func (s *EscrowService) previousWebhookToken() string {
	if s.settings == nil {
		return s.prevToken
	}
	return s.settings.Get("ESCROW_WEBHOOK_TOKEN_PREVIOUS")
}

// webhookTokenMatches compares the path token with the current and the
// previous token, each in constant time. Both comparisons always run, so the
// timing does not say which one matched. An empty previous token matches nothing.
func webhookTokenMatches(got, current, previous string) bool {
	cur := subtle.ConstantTimeCompare([]byte(got), []byte(current))
	prev := subtle.ConstantTimeCompare([]byte(got), []byte(previous))
	return cur == 1 || (previous != "" && prev == 1)
}

func (s *EscrowService) availability() (bool, string) {
	client, webBase, _ := s.config()
	return client != nil, webBase
}

// Start opens the Escrow.com transaction for a deal awaiting funding. Only
// the buyer can start it. Escrow.com then emails both parties.
func (s *EscrowService) Start(ctx context.Context, userID, dealID uuid.UUID) (models.Deal, error) {
	client, _, _ := s.config()
	if client == nil {
		return models.Deal{}, apierr.Unavailable("Escrow funding is not configured. Add Escrow.com API credentials to enable it.")
	}
	if err := requireVerifiedEmail(ctx, s.pool, userID); err != nil {
		return models.Deal{}, err
	}
	var refused *escrowRefusal
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		d, err := repos.LockDeal(ctx, tx, dealID)
		if errors.Is(err, repos.ErrNotFound) {
			return errDealNotFound
		}
		if err != nil {
			return err
		}
		role, ok := partyRole(d, userID)
		if !ok {
			return errDealNotFound
		}
		if role != "buyer" {
			return apierr.Forbidden("Only the buyer can fund escrow.")
		}
		if err := requireStepUp(ctx, tx, userID, moneyIn(d.AmountCents, d.Currency)); err != nil {
			return err
		}
		switch d.Status {
		case models.DealAwaitingFunding:
		case models.DealDisputed:
			return errDealPaused
		case models.DealAwaitingSignatures:
			return apierr.Conflict("Escrow opens once both parties sign every agreement.")
		default:
			return apierr.Conflict("This deal is past funding.")
		}
		if _, err := repos.LiveEscrow(ctx, tx, dealID); err == nil {
			return apierr.Conflict("An Escrow.com transaction is already open for this deal.")
		} else if !errors.Is(err, repos.ErrNotFound) {
			return err
		}
		// Deals opened before every agreement had text may hold signatures on nothing.
		if n, err := repos.EmptyAgreementCount(ctx, tx, dealID); err != nil {
			return err
		} else if n > 0 {
			return apierr.Conflict("Some agreements have no text, so escrow can't open. Reload the deal room to review and sign them.")
		}
		// Both parties sign a seller note before any money moves (epic 28.2).
		if n, ok, err := repos.GetSellerNote(ctx, tx, dealID); err != nil {
			return err
		} else if ok && n.Status == "accepted" && n.BuyerSignedAt == nil {
			return apierr.Conflict("The buyer has to countersign the seller note before escrow opens.")
		}
		if _, ok := escrowcom.Currency(d.Currency); !ok {
			return apierr.Conflict(fmt.Sprintf("Escrow.com doesn't accept %s.", d.Currency))
		}
		// Screened again before money moves: the list may have grown since the
		// deal opened.
		if err := screenDealParties(ctx, tx, s.pool, stageEscrowStart, d.ListingID, d.BuyerID, d.SellerID, &userID); err != nil {
			return err
		}

		attempts, err := repos.EscrowAttempts(ctx, tx, dealID)
		if err != nil {
			return err
		}
		buyerEmail, sellerEmail, err := repos.DealPartyEmails(ctx, tx, dealID)
		if err != nil {
			return err
		}
		feePayer := escrowcom.FeePayerBuyer
		if err := repos.GetSetting(ctx, tx, "escrow_fee_payer", &feePayer); err != nil && !errors.Is(err, repos.ErrNotFound) {
			return fmt.Errorf("escrow_fee_payer: %w", err)
		}
		items, err := repos.HandoverItems(ctx, tx, dealID)
		if err != nil {
			return err
		}
		fee, err := escrowFeeCents(ctx, tx, d)
		if err != nil {
			return err
		}

		// A transaction with this reference exists if an earlier attempt
		// reached Escrow.com but failed to commit here. Adopt it.
		// One that was cancelled there has used its reference up.
		reference := escrowReference(d.Reference, attempts)
		adopted := false
		t, err := client.GetByReference(ctx, reference)
		for skipped := 0; err == nil && t.IsCancelled && skipped < maxLostEscrows; skipped++ {
			attempts++
			reference = escrowReference(d.Reference, attempts)
			t, err = client.GetByReference(ctx, reference)
		}
		switch {
		case err == nil && !t.IsCancelled:
			adopted = true
		case err == nil, errors.Is(err, escrowcom.ErrNotFound):
			t, err = client.Create(ctx, escrowcom.NewTransaction{
				Reference:       reference,
				Description:     fmt.Sprintf("%s: sale of %s on Product Exit", d.Reference, d.ProductName),
				Currency:        d.Currency,
				BuyerEmail:      buyerEmail,
				SellerEmail:     sellerEmail,
				ItemTitle:       d.ProductName,
				ItemDescription: itemDescription(d, items),
				AmountCents:     d.EscrowCents(),
				BrokerFeeCents:  fee,
				InspectionDays:  d.InspectionDays,
				EscrowFeePayer:  feePayer,
			})
			if err != nil {
				return escrowFailure(ctx, "create", err)
			}
		default:
			return escrowFailure(ctx, "lookup", err)
		}

		st := t.State(buyerEmail, sellerEmail)
		// One found by its reference may not be ours: anybody can open a
		// transaction that names Product Exit as the broker. So its fee has to
		// match as well. On one just created, a wrong fee goes to staff (apply).
		problems := escrowProblems(st, d.EscrowCents(), d.Currency)
		if adopted {
			problems = append(problems, escrowFeeProblems(st, fee, d.Currency)...)
		}
		if len(problems) > 0 {
			metrics.EscrowSyncFailed()
			slog.ErrorContext(ctx, "escrow.com transaction does not match the deal",
				"deal", dealID, "transaction", t.ID, "adopted", adopted, "problems", strings.Join(problems, "; "))
			refused = &escrowRefusal{seller: d.SellerID, detail: fmt.Sprintf(
				"Escrow for deal %s can't open: Escrow.com transaction %s has its reference but doesn't match: %s. Cancel it on Escrow.com, then the buyer can try again.",
				d.Reference, t.IDString(), strings.Join(problems, "; "))}
			return apierr.New(http.StatusBadGateway, "BAD_GATEWAY", "Escrow.com returned a transaction that doesn't match this deal. We've told our support team.")
		}
		row := repos.EscrowTx{
			DealID:       dealID,
			Provider:     models.EscrowProviderEscrowCom,
			ProviderRef:  t.IDString(),
			Reference:    reference,
			Status:       models.EscrowPending,
			AmountCents:  d.EscrowCents(),
			FeeCents:     fee,
			Currency:     d.Currency,
			BuyerAgreed:  st.BuyerAgreed,
			SellerAgreed: st.SellerAgreed,
		}
		if err := repos.InsertEscrow(ctx, tx, row, userID); err != nil {
			if errors.Is(err, repos.ErrConflict) {
				return apierr.Conflict("An Escrow.com transaction is already open for this deal.")
			}
			return err
		}
		if err := repos.AddDealEvent(ctx, tx, dealID, &userID, models.EventEscrowStarted,
			map[string]any{"provider": models.EscrowProviderEscrowCom, "reference": reference}); err != nil {
			return err
		}
		if err := repos.AddAudit(ctx, tx, userID, "deal.escrow_started", "deal", dealID, map[string]any{
			"provider": models.EscrowProviderEscrowCom, "transaction": row.ProviderRef,
			"amountCents": row.AmountCents, "feeCents": row.FeeCents, "currency": row.Currency,
		}); err != nil {
			return err
		}
		// An adopted transaction may already be further along.
		saved, err := repos.LiveEscrow(ctx, tx, dealID)
		if err != nil {
			return err
		}
		return s.apply(ctx, tx, d, saved, st)
	})
	if refused != nil { // the transaction rolled back, so this is saved on its own
		if err := repos.InsertUserTaskOnce(ctx, s.pool, models.TaskEscrowMismatch, refused.seller, refused.detail); err != nil {
			metrics.Fail(ctx, err)
			slog.ErrorContext(ctx, "escrow mismatch task", "deal", dealID, "err", err)
		}
	}
	if err != nil {
		return models.Deal{}, err
	}
	return s.deals.Get(ctx, userID, dealID)
}

// escrowRefusal is what staff are told when a deal's transaction can't be used.
type escrowRefusal struct {
	seller uuid.UUID
	detail string
}

// maxLostEscrows bounds how many cancelled, unrecorded transactions Start
// steps over to find a free reference.
const maxLostEscrows = 10

// escrowReference is the deal's own reference, then -2, -3 and so on.
func escrowReference(deal string, attempts int) string {
	if attempts == 0 {
		return deal
	}
	return fmt.Sprintf("%s-%d", deal, attempts+1)
}

// Refresh re-reads the deal's open transaction from Escrow.com. The deal room
// calls it when a party comes back from Escrow.com, in case the webhook is
// late. Escrow.com being unreachable is not an error: the stored state stands.
func (s *EscrowService) Refresh(ctx context.Context, userID, dealID uuid.UUID) (models.Deal, error) {
	if _, err := s.deals.Get(ctx, userID, dealID); err != nil {
		return models.Deal{}, err // 404 for non-parties
	}
	if client, _, _ := s.config(); client != nil {
		e, err := repos.LatestEscrow(ctx, s.pool, dealID)
		switch {
		case errors.Is(err, repos.ErrNotFound):
		case err != nil:
			return models.Deal{}, err
		case e.Status == models.EscrowPending || e.Status == models.EscrowFunded:
			if err := s.sync(ctx, client, e); err != nil {
				countEscrowFailure(ctx, "refresh", err)
				logEscrowError(ctx, "refresh", err)
			}
		}
	}
	return s.deals.Get(ctx, userID, dealID)
}

// HandleWebhook syncs the transaction a webhook is about. The token in the
// URL must match; the body only says which transaction to fetch. When the
// transaction can't be told from the body, every open one is synced in the
// background.
func (s *EscrowService) HandleWebhook(ctx context.Context, token string, body []byte) error {
	client, _, want := s.config()
	if want == "" {
		if s.production {
			return apierr.Unauthorized("Escrow.com webhooks are not configured.")
		}
	} else if !webhookTokenMatches(token, want, s.previousWebhookToken()) {
		return apierr.Unauthorized("Invalid webhook token.")
	}
	if client == nil {
		return nil
	}
	id, ok := escrowcom.WebhookTransactionID(body)
	if !ok {
		s.Kick()
		return nil
	}
	e, err := repos.EscrowByProviderRef(ctx, s.pool, models.EscrowProviderEscrowCom, id)
	if errors.Is(err, repos.ErrNotFound) {
		return nil // not ours, or created before this server knew about it
	}
	if err != nil {
		return err
	}
	if e.Status != models.EscrowPending && e.Status != models.EscrowFunded {
		return nil
	}
	if err := s.sync(ctx, client, e); err != nil {
		countEscrowFailure(ctx, "webhook", err)
		logEscrowError(ctx, "webhook", err)
		return apierr.New(http.StatusBadGateway, "BAD_GATEWAY", "Couldn't read the transaction from Escrow.com.")
	}
	return nil
}

// Kick asks the background sync to run now.
func (s *EscrowService) Kick() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

// RunSyncer syncs open transactions every interval, and when kicked, until
// ctx is cancelled. It runs in every API instance; transitions are
// idempotent and made under the deal's row lock, so overlapping syncs agree.
func (s *EscrowService) RunSyncer(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	loop := metrics.NewLoop("escrow_syncer", every)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			loop.Run(ctx, func(ctx context.Context) {
				safego.Run(ctx, "escrow syncer", func() {
					s.SyncOpen(ctx, time.Now().Add(-every/2))
				})
			})
		case <-s.kick:
			loop.Run(ctx, func(ctx context.Context) {
				safego.Run(ctx, "escrow syncer kick", func() {
					s.SyncOpen(ctx, time.Now())
				})
			})
		}
	}
}

// SyncOpen syncs pending and funded transactions last synced before the given time.
func (s *EscrowService) SyncOpen(ctx context.Context, before time.Time) {
	client, _, _ := s.config()
	if client == nil {
		return
	}
	rows, err := repos.OpenEscrows(ctx, s.pool, before, escrowSyncBatch)
	if err != nil {
		metrics.EscrowSyncFailed()
		metrics.Fail(ctx, fmt.Errorf("escrow sync: list open transactions: %w", err))
		slog.ErrorContext(ctx, "escrow sync: list open transactions", "err", err)
		return
	}
	for _, e := range rows {
		if ctx.Err() != nil {
			return
		}
		if err := safego.Call(ctx, "escrow sync", func() error { return s.sync(ctx, client, e) }); err != nil {
			countEscrowFailure(ctx, "sync", err)
			logEscrowError(ctx, "sync", err)
			if err := repos.DeferEscrowSync(ctx, s.pool, e.ID); err != nil && ctx.Err() == nil {
				metrics.Fail(ctx, fmt.Errorf("escrow sync: defer: %w", err))
				slog.ErrorContext(ctx, "escrow sync: defer", "err", err)
			}
		}
	}
}

// sync fetches a transaction and applies it. The API call happens before the
// row locks are taken.
func (s *EscrowService) sync(ctx context.Context, client *escrowcom.Client, e repos.EscrowTx) error {
	t, err := client.Get(ctx, e.ProviderRef)
	if err != nil {
		return err
	}
	buyerEmail, sellerEmail, err := repos.DealPartyEmails(ctx, s.pool, e.DealID)
	if err != nil {
		return err
	}
	st := t.State(buyerEmail, sellerEmail)
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		d, err := repos.LockDeal(ctx, tx, e.DealID)
		if err != nil {
			return err
		}
		locked, err := repos.LockEscrow(ctx, tx, e.ID)
		if err != nil {
			return err
		}
		return s.apply(ctx, tx, d, locked, st)
	})
}

// apply moves the escrow row and the deal to match Escrow.com. Funding and
// release only count when the parties and amount still match the deal;
// cancellation and refunds always count.
func (s *EscrowService) apply(ctx context.Context, tx pgx.Tx, d models.Deal, e repos.EscrowTx, st escrowcom.State) error {
	switch e.Status {
	case models.EscrowPending, models.EscrowFunded:
	default:
		return nil // terminal
	}
	problems := escrowProblems(st, e.AmountCents, e.Currency)
	trusted := len(problems) == 0
	if !trusted && (st.Funded || st.Released) {
		metrics.EscrowSyncFailed()
		metrics.Fail(ctx, errors.New("escrow.com transaction no longer matches the deal"))
		slog.ErrorContext(ctx, "escrow.com transaction no longer matches the deal; not moving it",
			"deal", d.ID, "transaction", e.ProviderRef, "problems", strings.Join(problems, "; "))
	}
	// A wrong fee is between Product Exit and the seller. It never holds up the
	// buyer, whose money and purchase are real.
	if all := append(problems, escrowFeeProblems(st, e.FeeCents, e.Currency)...); len(all) > 0 && !st.Cancelled && !st.Refunded {
		held := ""
		if !trusted {
			held = " The deal won't move until it is put right."
		}
		if err := repos.InsertUserTaskOnce(ctx, tx, models.TaskEscrowMismatch, d.SellerID, fmt.Sprintf(
			"Escrow.com transaction %s for deal %s doesn't match the deal: %s.%s", e.ProviderRef, d.Reference, strings.Join(all, "; "), held)); err != nil {
			return err
		}
	}

	status := e.Status
	if status == models.EscrowPending {
		switch {
		case st.Refunded:
			status = models.EscrowRefunded
		case st.Funded && trusted:
			status = models.EscrowFunded
			if err := s.markFunded(ctx, tx, d, e); err != nil {
				return err
			}
		case st.Cancelled && !st.Funded:
			status = models.EscrowCancelled
			if err := repos.AddDealEvent(ctx, tx, d.ID, nil, models.EventEscrowCancelled,
				map[string]any{"reference": e.Reference}); err != nil {
				return err
			}
			if err := repos.AddSystemAudit(ctx, tx, "deal.escrow_cancelled", "deal", d.ID,
				map[string]any{"transaction": e.ProviderRef}); err != nil {
				return err
			}
			if err := reopenReferredDeal(ctx, tx, d, e); err != nil {
				return err
			}
		}
	}
	if status == models.EscrowFunded {
		switch {
		case st.Refunded:
			status = models.EscrowRefunded
		case st.Released && trusted:
			status = models.EscrowReleased
			// Rewards and invoices follow what was really collected. With no fee
			// shown at all the record stays, and staff have a task to check it.
			if st.BrokerFeeCents > 0 && st.BrokerFeeCents < e.FeeCents {
				e.FeeCents = st.BrokerFeeCents
				if err := repos.SetEscrowFee(ctx, tx, e.ID, e.FeeCents); err != nil {
					return err
				}
			}
			if err := s.markReleased(ctx, tx, d, e); err != nil {
				return err
			}
		}
	}
	if status == models.EscrowRefunded {
		if err := s.markRefunded(ctx, tx, d, e); err != nil {
			return err
		}
	}
	return repos.UpdateEscrow(ctx, tx, e.ID, status, st.BuyerAgreed, st.SellerAgreed)
}

// escrowProblems says how a transaction differs from what the deal needs. Any of
// these stops the deal from moving.
func escrowProblems(st escrowcom.State, amountCents int64, currency string) []string {
	var out []string
	if !st.PartiesMatch {
		out = append(out, "the buyer or seller is another account")
	}
	if !st.CurrencyIs(currency) {
		out = append(out, "it is not in "+currency)
	}
	if st.AmountCents != amountCents {
		out = append(out, "the amount is not "+moneyWithCents(amountCents, currency))
	}
	return out
}

// escrowFeeProblems says how the success fee on a transaction is wrong.
func escrowFeeProblems(st escrowcom.State, feeCents int64, currency string) []string {
	var out []string
	if st.BrokerFeeCents != feeCents {
		out = append(out, "the success fee is "+moneyWithCents(st.BrokerFeeCents, currency)+", not "+moneyWithCents(feeCents, currency))
	}
	if st.BrokerFeeCents > 0 && !st.BrokerFeeFromSeller {
		out = append(out, "the seller doesn't pay the success fee")
	}
	return out
}

// escrowFeeCents is the success fee Escrow.com collects at closing: all of it,
// also when part of the price is on a seller note. Notes agreed before that
// rule have the fee on the note recorded as a receivable, and keep that split.
func escrowFeeCents(ctx context.Context, db repos.DBTX, d models.Deal) (int64, error) {
	later, err := repos.FeeReceivableCents(ctx, db, d.ID)
	if err != nil {
		return 0, err
	}
	return feeCents(d.AmountCents, d.FeeBps) - later, nil
}

// reopenReferredDeal puts a deal staff referred to Escrow.com back where it was
// when Escrow.com cancels the transaction before anyone paid: it will never
// release or refund anything, so nothing else would end the pause. A dispute
// staff haven't decided yet stays with them.
func reopenReferredDeal(ctx context.Context, tx pgx.Tx, d models.Deal, e repos.EscrowTx) error {
	if d.Status != models.DealDisputed || d.StatusBeforeDispute == nil {
		return nil
	}
	open, err := repos.HasOpenDispute(ctx, tx, d.ID)
	if err != nil || open {
		return err
	}
	if err := repos.UpdateDeal(ctx, tx, d.ID, repos.DealUpdate{Status: *d.StatusBeforeDispute}); err != nil {
		return err
	}
	if err := repos.AddSystemAudit(ctx, tx, "deal.reopened", "deal", d.ID,
		map[string]any{"transaction": e.ProviderRef, "to": *d.StatusBeforeDispute}); err != nil {
		return err
	}
	const text = "Escrow.com cancelled the transaction before any payment, so the deal is no longer paused."
	return notifyDeal(ctx, tx, d.ID, dealNote{
		key: emailtpl.DealDisputeResolved, to: []string{"buyer", "seller"}, suffix: ":escrow:" + e.ID.String(),
		title: "The deal for {Listing} is open again", body: text,
		extra: map[string]string{"Outcome": text, "Note": "The buyer can start the payment again, or either of you can open a new issue."},
	})
}

func (s *EscrowService) markFunded(ctx context.Context, tx pgx.Tx, d models.Deal, e repos.EscrowTx) error {
	now := time.Now()
	u := repos.DealUpdate{Status: d.Status, FundedAt: &now}
	switch {
	case d.Status == models.DealAwaitingFunding:
		u.Status = models.DealHandover
	case d.Status == models.DealDisputed && d.StatusBeforeDispute != nil && *d.StatusBeforeDispute == models.DealAwaitingFunding:
		next := models.DealHandover // resumes in handover once the issue is resolved
		u.StatusBeforeDispute = &next
	}
	if err := repos.UpdateDeal(ctx, tx, d.ID, u); err != nil {
		return err
	}
	if err := repos.AddDealEvent(ctx, tx, d.ID, nil, models.EventFunded,
		map[string]any{"amountCents": e.AmountCents, "provider": e.Provider}); err != nil {
		return err
	}
	if err := repos.AddSystemAudit(ctx, tx, "deal.escrow_funded", "deal", d.ID, map[string]any{
		"transaction": e.ProviderRef, "amountCents": e.AmountCents, "currency": e.Currency, "from": d.Status,
	}); err != nil {
		return err
	}
	return notifyDeal(ctx, tx, d.ID, dealNote{
		key: emailtpl.DealFunded, to: []string{"buyer", "seller"},
		title: "Payment secured for {Listing}", body: "The money is held in escrow. The handover can start.",
		byRole: map[string]map[string]string{
			"buyer":  {"Next": "The seller will now transfer the assets. You'll confirm each one as it arrives."},
			"seller": {"Next": "Start the handover: transfer each asset and mark it as sent in the deal room."},
		},
	})
}

// markReleased completes the deal: Escrow.com paid the seller, either because
// the buyer accepted or because the inspection period ran out. The product
// moves to the buyer in the same transaction.
func (s *EscrowService) markReleased(ctx context.Context, tx pgx.Tx, d models.Deal, e repos.EscrowTx) error {
	// Lock the product before the listing so this cannot deadlock with a
	// Studio edit, which locks the product and then the listing.
	if err := repos.TransferProductOwnership(ctx, tx, d); err != nil {
		return err
	}
	now := time.Now()
	if err := repos.UpdateDeal(ctx, tx, d.ID, repos.DealUpdate{Status: models.DealCompleted, CompletedAt: &now}); err != nil {
		return err
	}
	if err := closeDisputeAtEscrow(ctx, tx, d.ID, "Closed automatically: Escrow.com released the payment to the seller."); err != nil {
		return err
	}
	// The referrer's share is earned now and held until the refund window passes.
	if err := repos.CreateRewardForDeal(ctx, tx, d.ID, now); err != nil {
		return err
	}
	// Earnout measurements start at close (epic 28.3).
	if err := repos.CreateEarnoutSchedule(ctx, tx, d.ID, now); err != nil {
		return err
	}
	// The sale's multiple is frozen from the listing's figures at close (epic 29.1).
	if err := repos.SnapshotSaleMRR(ctx, tx, d.ID); err != nil {
		return err
	}
	if err := repos.SetListingStatus(ctx, tx, d.ListingID, models.ListingSold); err != nil {
		return err
	}
	// An admin promotion ends with the sale.
	if _, err := repos.EndListingPromotion(ctx, tx, d.ListingID, nil, "sold"); err != nil {
		return err
	}
	// A boost still on the listing ends with the sale (32.B7).
	if err := boostsFollowListing(ctx, tx, d.ListingID, models.ListingSold); err != nil {
		return err
	}
	if err := notifyWatchers(ctx, tx, d.ListingID, WatchSold, "", "sold"); err != nil {
		return err
	}
	if err := repos.AddDealEvent(ctx, tx, d.ID, nil, models.EventEscrowReleased,
		map[string]any{"amountCents": e.AmountCents, "feeCents": e.FeeCents}); err != nil {
		return err
	}
	if err := repos.AddSystemAudit(ctx, tx, "deal.escrow_released", "deal", d.ID, map[string]any{
		"transaction": e.ProviderRef, "amountCents": e.AmountCents, "feeCents": e.FeeCents, "from": d.Status,
	}); err != nil {
		return err
	}
	if err := notifyDeal(ctx, tx, d.ID, dealNote{
		key: emailtpl.DealCompleted, to: []string{"buyer", "seller"},
		title: "The deal for {Listing} is complete", body: "Escrow released the payment.",
		byRole: map[string]map[string]string{
			"buyer":  {"Next": "The business is yours. Rotate any shared credentials."},
			"seller": {"Next": "Escrow.com is paying you out. Thanks for selling on Product Exit."},
		},
	}); err != nil {
		return err
	}
	// The seller is asked how the sale should appear on Recently sold (epic 29.1).
	if err := enqueue(ctx, tx, notice{
		userID: d.SellerID, key: emailtpl.SaleVisibilityAsk, dedupe: d.ID.String(),
		path: dealPath(d.ID), title: "Choose how the sale of " + d.ProductName + " appears on Recently sold",
		body: "Anonymous is the default. Full shows your name and price. Hidden leaves it off the public record.",
		data: map[string]string{"Listing": d.ProductName},
	}); err != nil {
		return err
	}
	if err := alertSuccessFee(ctx, tx, d.ID); err != nil {
		return err
	}
	return notifyReviewRequest(ctx, tx, d.ID, now)
}

// markRefunded closes the deal: Escrow.com returned the buyer's money. The
// listing comes off the market for the seller to edit and publish again (parts
// of the handover may have to be undone first), unless the seller was suspended
// meanwhile: then it is removed, as the suspension would have.
func (s *EscrowService) markRefunded(ctx context.Context, tx pgx.Tx, d models.Deal, e repos.EscrowTx) error {
	if err := repos.UpdateDeal(ctx, tx, d.ID, repos.DealUpdate{Status: models.DealRefunded}); err != nil {
		return err
	}
	if err := closeDisputeAtEscrow(ctx, tx, d.ID, "Closed automatically: Escrow.com refunded the buyer."); err != nil {
		return err
	}
	if err := repos.VoidRewardsForDeal(ctx, tx, d.ID, "deal refunded"); err != nil {
		return err
	}
	if err := listingAfterRefund(ctx, tx, d.ListingID); err != nil {
		return err
	}
	// A boost paused for the deal would otherwise wait forever.
	if err := boostsDealEnded(ctx, tx, d.ListingID); err != nil {
		return err
	}
	if err := repos.AddDealEvent(ctx, tx, d.ID, nil, models.EventEscrowRefunded,
		map[string]any{"amountCents": e.AmountCents}); err != nil {
		return err
	}
	if err := repos.AddSystemAudit(ctx, tx, "deal.escrow_refunded", "deal", d.ID, map[string]any{
		"transaction": e.ProviderRef, "amountCents": e.AmountCents, "from": d.Status,
	}); err != nil {
		return err
	}
	return notifyDeal(ctx, tx, d.ID, dealNote{
		key: emailtpl.DealRefunded, to: []string{"buyer", "seller"},
		title: "The payment for {Listing} was refunded", body: "Escrow returned the money to the buyer.",
	})
}

// closeDisputeAtEscrow resolves a dispute still open when Escrow.com releases or
// refunds the money: its process decided the deal. The timeline already says so
// (escrow_released, escrow_refunded) and both parties are emailed the deal's
// end, so only the dispute row and the audit log change.
func closeDisputeAtEscrow(ctx context.Context, tx pgx.Tx, dealID uuid.UUID, note string) error {
	id, err := repos.CloseOpenDispute(ctx, tx, dealID, models.OutcomeReferToEscrow, note)
	if err != nil || id == uuid.Nil {
		return err
	}
	return repos.AddSystemAudit(ctx, tx, "deal.dispute_resolved", "deal", dealID,
		map[string]any{"disputeId": id, "outcome": models.OutcomeReferToEscrow, "bySystem": true})
}

// itemDescription lists the assets on the handover checklist.
func itemDescription(d models.Deal, items []models.HandoverItem) string {
	titles := make([]string, 0, len(items))
	for _, it := range items {
		titles = append(titles, it.Title)
	}
	desc := fmt.Sprintf("Sale of %s and its assets (Product Exit deal %s).", d.ProductName, d.Reference)
	if len(titles) > 0 {
		desc += " Includes: " + strings.Join(titles, ", ") + "."
	}
	return desc
}

// countEscrowFailure records a transaction that could not be mirrored. An
// Escrow.com error response is not sent to error tracking whole: only its
// status, because the body can describe the parties.
func countEscrowFailure(ctx context.Context, op string, err error) {
	if ctx.Err() != nil {
		return
	}
	metrics.EscrowSyncFailed()
	var apiErr *escrowcom.APIError
	if errors.As(err, &apiErr) {
		err = fmt.Errorf("escrow.com answered %d", apiErr.Status)
	}
	metrics.Fail(ctx, fmt.Errorf("escrow %s: %w", op, err))
}

func logEscrowError(ctx context.Context, op string, err error) {
	var apiErr *escrowcom.APIError
	if errors.As(err, &apiErr) {
		body := apiErr.Body
		if len(body) > 300 {
			body = body[:300]
		}
		slog.ErrorContext(ctx, "escrow.com request failed", "op", op, "status", apiErr.Status, "body", body)
		return
	}
	slog.ErrorContext(ctx, "escrow.com request failed", "op", op, "err", err)
}

func escrowFailure(ctx context.Context, op string, err error) error {
	logEscrowError(ctx, op, err)
	return apierr.New(http.StatusBadGateway, "BAD_GATEWAY", "Escrow.com couldn't open the transaction. Try again shortly.")
}
