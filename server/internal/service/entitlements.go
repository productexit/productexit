package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// Subject is what an entitlement applies to: a listing (identified by its
// Studio product id) or the user.
type Subject struct {
	Type string
	ID   uuid.UUID
}

// ListingSubject is the subject for a paid upgrade of one listing.
func ListingSubject(productID uuid.UUID) Subject { return Subject{models.SubjectListing, productID} }

// UserSubject is the subject for a membership or other account-wide right.
// Its id is filled in from the user being checked.
func UserSubject() Subject { return Subject{Type: models.SubjectUser} }

// EntitlementService is how features ask "did this user pay for that?". They
// call Has and never look at Stripe or at purchases.
type EntitlementService struct {
	pool   *pgxpool.Pool
	boosts *BoostService
}

// NewEntitlementService creates an EntitlementService.
func NewEntitlementService(pool *pgxpool.Pool) *EntitlementService {
	return &EntitlementService{pool: pool}
}

// WithBoosts sets the service that turns a granted boost into a boost row.
func (s *EntitlementService) WithBoosts(b *BoostService) *EntitlementService {
	s.boosts = b
	return s
}

// Has reports whether the user holds an active entitlement for key on subject.
// Active means not revoked, started, and not past its end or grace period. A
// key also matches catalog entries whose metadata.grants names it. For
// buyer_pro on the user, a covered seat on a Pro buyer's team counts too.
func (s *EntitlementService) Has(ctx context.Context, userID uuid.UUID, key string, subject Subject) (bool, error) {
	return hasEntitlement(ctx, s.pool, userID, key, subject)
}

// hasEntitlement is Has for services that check inside their own transaction.
func hasEntitlement(ctx context.Context, db repos.DBTX, userID uuid.UUID, key string, subject Subject) (bool, error) {
	id := subject.ID
	switch subject.Type {
	case models.SubjectUser:
		// A covered seat on a Pro buyer's team counts as the membership.
		return repos.HasUserRight(ctx, db, userID, key)
	case models.SubjectListing:
	default:
		return false, nil
	}
	return repos.HasEntitlement(ctx, db, userID, key, subject.Type, id)
}

// GrantInput is an admin's manual grant.
type GrantInput struct {
	UserID      uuid.UUID
	ProductKey  string
	SubjectType string
	SubjectID   uuid.UUID // a Studio product id for a listing; ignored for a user subject
	EndsAt      *time.Time
}

// Grant gives a user an entitlement without a payment. Admin only; audited.
func (s *EntitlementService) Grant(ctx context.Context, actorID uuid.UUID, in GrantInput) (models.Entitlement, error) {
	product, err := repos.GetBillingProduct(ctx, s.pool, in.ProductKey)
	if errors.Is(err, repos.ErrNotFound) {
		return models.Entitlement{}, apierr.Validation("That product is not in the catalog.")
	} else if err != nil {
		return models.Entitlement{}, err
	}
	if _, err := repos.GetUserByID(ctx, s.pool, in.UserID); errors.Is(err, repos.ErrNotFound) {
		return models.Entitlement{}, apierr.NotFound("User not found.")
	} else if err != nil {
		return models.Entitlement{}, err
	}
	if product.IsBoost() && in.SubjectType != models.SubjectListing {
		return models.Entitlement{}, apierr.Validation("A boost is granted on a listing: choose the listing's product.")
	}
	switch in.SubjectType {
	case models.SubjectUser:
		in.SubjectID = in.UserID
	case models.SubjectListing:
		if ok, err := repos.OwnsProduct(ctx, s.pool, in.UserID, in.SubjectID); err != nil {
			return models.Entitlement{}, err
		} else if !ok {
			return models.Entitlement{}, apierr.Validation("That user has no listing with this product id.")
		}
	default:
		return models.Entitlement{}, apierr.Validation("subjectType must be listing or user.")
	}
	now := time.Now()
	if in.EndsAt != nil && !in.EndsAt.After(now) {
		return models.Entitlement{}, apierr.Validation("The end date must be in the future.")
	}
	var out models.Entitlement
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		ent := models.Entitlement{
			UserID: in.UserID, ProductKey: in.ProductKey, SubjectType: in.SubjectType, SubjectID: in.SubjectID,
			StartsAt: now, EndsAt: in.EndsAt, Source: models.EntitlementAdmin,
		}
		// A featured promo with no end date runs for the product's usual length.
		if product.IsBoost() {
			ent.EndsAt = nil // a boost's days run on the boost itself
		} else if in.EndsAt == nil {
			if err := scheduleFeatured(ctx, tx, &ent, product, now); err != nil {
				return err
			}
		}
		id, err := repos.InsertEntitlement(ctx, tx, ent, "")
		if err != nil {
			return err
		}
		if err := listingPlanGranted(ctx, tx, ent, id, product); err != nil {
			return err
		}
		// A comped boost: refused when the listing can't be boosted now.
		boosts := s.boosts
		if boosts == nil {
			boosts = NewBoostService(s.pool, nil, nil, nil, "", nil)
		}
		if err := boosts.granted(ctx, tx, ent, id, product, 0, true); err != nil {
			return err
		}
		if out, err = repos.GetEntitlement(ctx, tx, id); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "billing.entitlement_granted", "entitlement", id, map[string]any{
			"userId": in.UserID, "productKey": in.ProductKey, "subjectType": in.SubjectType, "subjectId": in.SubjectID,
		})
	})
	return out, err
}

// Revoke ends an entitlement now. Admin only; audited.
func (s *EntitlementService) Revoke(ctx context.Context, actorID, entitlementID uuid.UUID) (models.Entitlement, error) {
	var out models.Entitlement
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		owner, err := repos.EntitlementExists(ctx, tx, entitlementID)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.NotFound("Entitlement not found.")
		}
		if err != nil {
			return err
		}
		changed, err := repos.RevokeEntitlement(ctx, tx, entitlementID)
		if err != nil {
			return err
		}
		if !changed {
			return apierr.Conflict("That entitlement is already revoked.")
		}
		if out, err = repos.GetEntitlement(ctx, tx, entitlementID); err != nil {
			return err
		}
		// A boost it paid for stops too (Meta through its desired status).
		if err := boostEntitlementRevoked(ctx, tx, entitlementID, &actorID); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "billing.entitlement_revoked", "entitlement", entitlementID, map[string]any{"userId": owner})
	})
	return out, err
}

// ForUser lists a user's entitlements, including ended ones. Admin only.
func (s *EntitlementService) ForUser(ctx context.Context, userID uuid.UUID) ([]models.Entitlement, error) {
	return repos.ListEntitlements(ctx, s.pool, userID, false)
}
