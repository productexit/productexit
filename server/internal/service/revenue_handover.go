package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// F-19: after a sale the seller's revenue links serve only a pending earnout.
// RetireSellerSources disconnects the ones nothing needs any more, tells the
// seller to revoke the access at the provider, and asks the new owner to
// connect their own account. Every instance may run it: the row lock and the
// outbox dedupe keep a link from being retired or announced twice.

const revenueRetireBatch = 50

// RetireSellerSources retires due seller links and returns how many it did.
func (s *RevenueService) RetireSellerSources(ctx context.Context) int {
	due, err := repos.SellerSourcesToRetire(ctx, s.pool, revenueRetireBatch)
	if err != nil {
		metrics.Fail(ctx, err)
		s.logger.ErrorContext(ctx, "revenue handover: listing seller links failed", "err", err)
		return 0
	}
	n := 0
	for _, src := range due {
		ok, err := s.retireSellerSource(ctx, src)
		if err != nil {
			metrics.Fail(ctx, fmt.Errorf("revenue handover %s: %w", src.Kind, err))
			s.logger.ErrorContext(ctx, "revenue handover: retire failed", "product", src.ProductID, "source", src.Kind, "err", err)
			continue
		}
		if ok {
			n++
		}
	}
	return n
}

func (s *RevenueService) retireSellerSource(ctx context.Context, src repos.RetirableSource) (bool, error) {
	keyLink := src.Kind == "stripe" && s.stripeKeyLink(src.SourceRow)
	if src.Kind == "stripe" && !keyLink && src.ExternalRef != "" {
		// Revoke our platform's access on Stripe too. A failure is logged and
		// the token is wiped locally either way, as with a manual disconnect.
		if err := s.client.Deauthorize(ctx, src.ExternalRef); err != nil {
			s.logger.WarnContext(ctx, "revenue handover: stripe revoke failed; disconnecting locally", "err", err)
		}
	}
	var retired bool
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		ok, err := repos.RetireSellerSource(ctx, tx, src.ID)
		if err != nil || !ok {
			return err
		}
		retired = true
		if err := repos.AddSystemAudit(ctx, tx, "product.revenue_retired", "product", src.ProductID,
			map[string]any{"source": src.Kind, "seller": src.SellerID}); err != nil {
			return err
		}
		provider := providerName(src.Kind)
		dedupe := src.ProductID.String() + ":" + src.Kind + ":" + fmt.Sprint(src.ID)
		if err := enqueue(ctx, tx, notice{
			userID: src.SellerID, key: emailtpl.RevenueSourceRetired, dedupe: dedupe,
			path:  "/studio/archive/" + src.ProductID.String(),
			title: provider + " disconnected from " + src.ProductName,
			body:  "No earnout needs it any more. Revoke Product Exit's access in " + provider + " too.",
			data:  map[string]string{"Product": src.ProductName, "Provider": provider, "RevokeHint": revokeHint(src.Kind, keyLink)},
		}); err != nil {
			return err
		}
		hasOwn, err := ownerHasRevenueSource(ctx, tx, src.ProductID)
		if err != nil || hasOwn {
			return err
		}
		return enqueue(ctx, tx, notice{
			userID: src.OwnerID, key: emailtpl.RevenueConnectPrompt, dedupe: dedupe,
			path:  "/studio/listings/" + src.ProductID.String(),
			title: "Connect your revenue account for " + src.ProductName,
			body:  "The seller's " + provider + " connection has ended. Connect your own account to keep revenue up to date.",
			data:  map[string]string{"Product": src.ProductName, "Provider": provider},
		})
	})
	return retired, err
}

// revokeHint tells the seller where to remove Product Exit's access. stripeKey
// means a Stripe link made with a pasted key rather than OAuth.
func revokeHint(kind string, stripeKey bool) string {
	if kind == "stripe" && stripeKey {
		return "We can't delete a Stripe API key for you: in Stripe, open Developers > API keys and delete the key you gave us."
	}
	switch kind {
	case "paddle":
		return "We can't delete a Paddle API key for you: in Paddle, open Developer tools > Authentication and revoke the key you gave us."
	case "lemon_squeezy":
		return "We can't delete a Lemon Squeezy API key for you: in Lemon Squeezy, open Settings > API and delete the key you gave us."
	case "dodo_payments":
		return "We can't delete a Dodo Payments API key for you: in Dodo Payments, open Developer > API Keys and delete the key you gave us."
	default:
		return "We asked Stripe to remove our access. To be sure, open Settings > Connected apps in Stripe and remove Product Exit if it is still listed."
	}
}

func ownerHasRevenueSource(ctx context.Context, db repos.DBTX, productID uuid.UUID) (bool, error) {
	h, err := repos.RevenueHandoverFor(ctx, db, productID)
	if err != nil || h == nil {
		return false, err
	}
	return !h.ConnectPrompt, nil
}

// sourcesForViewer splits a sold product's revenue and traffic links: the seller's archive
// shows only theirs, and the new owner sees only their own (F-19). Other
// kinds (GitHub, domain) belong to the product and are shown to the owner.
func sourcesForViewer(in []models.Source, archive bool) []models.Source {
	out := make([]models.Source, 0, len(in))
	for _, src := range in {
		switch src.Kind {
		case "stripe", "paddle", "lemon_squeezy", "dodo_payments", trafficKindPlausible:
			if src.SellerHeld == archive {
				out = append(out, src)
			}
		default:
			out = append(out, src)
		}
	}
	return out
}

// sourceDisconnectAllowed checks who may disconnect a product's link of the
// given kind: before a sale the owner; after it, the seller only their own
// link and the new owner only theirs. Anyone else gets 404.
func sourceDisconnectAllowed(ctx context.Context, db repos.DBTX, userID, productID uuid.UUID, kind string) error {
	own, err := repos.LockProductOwnership(ctx, db, productID)
	if errors.Is(err, repos.ErrNotFound) {
		return errProductNotFound
	}
	if err != nil {
		return err
	}
	if own.FormerOwnerID == uuid.Nil {
		if userID != own.OwnerID {
			return errProductNotFound
		}
		return nil
	}
	if userID != own.OwnerID && userID != own.FormerOwnerID {
		return errProductNotFound
	}
	held, err := repos.SourceSellerHeld(ctx, db, productID, kind)
	if err != nil {
		return err
	}
	if held != (userID == own.FormerOwnerID) {
		return errNotConnected(kind)
	}
	return nil
}

func errNotConnected(kind string) error {
	return apierr.NotFound(providerName(kind) + " isn't connected to this product.")
}
