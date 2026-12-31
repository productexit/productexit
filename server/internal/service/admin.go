package service

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/integrations"
	"github.com/productexit/productexit/server/internal/mailer"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/storage"
)

const (
	adminPageSize    = 50
	adminPageMax     = 100
	auditPageMax     = 50
	maxAdminQueryLen = 100
)

// AdminService grants platform roles. Every account starts as user.
type AdminService struct {
	pool         *pgxpool.Pool
	store        *integrations.Store
	dedicatedKey bool
	mailer       *mailer.Mailer
	images       *storage.Images // pictures in emails
	webOrigin    string
	deals        *DealService
	documents    storage.Store  // executed copies, for disputes
	alerts       sync.WaitGroup // security notices being sent (tests wait on it)
}

// NewAdminService creates an AdminService.
func NewAdminService(pool *pgxpool.Pool) *AdminService {
	return &AdminService{pool: pool}
}

// Authorize allows the request only when userID is an admin.
func (s *AdminService) Authorize(ctx context.Context, userID uuid.UUID) error {
	user, err := repos.GetUserByID(ctx, s.pool, userID)
	if errors.Is(err, repos.ErrNotFound) {
		return apierr.Unauthorized("Your session has expired. Please log in again.")
	}
	if err != nil {
		return err
	}
	if user.PlatformRole != models.RoleAdmin {
		return apierr.Forbidden("You need the admin role to do that.")
	}
	return nil
}

// ListUsers returns a page of accounts. Only an admin may call it.
func (s *AdminService) ListUsers(ctx context.Context, actorID uuid.UUID, query string, limit, offset int) (models.AdminUserList, error) {
	return s.SearchUsers(ctx, actorID, repos.AdminUserFilter{Query: query}, limit, offset)
}

// SetRole grants user, support, or admin. It refuses to remove the last admin.
// Support and admin use the same eligibility as an environment promotion
// (adminIneligibility): a confirmed address, and not suspended, deleted, or
// pending deletion. Demoting to user does not, so a bad grant can be removed.
func (s *AdminService) SetRole(ctx context.Context, actorID, targetID uuid.UUID, role string) (models.AdminUser, error) {
	if !models.ValidPlatformRole(role) {
		return models.AdminUser{}, apierr.Validation("Role must be user, support, or admin.")
	}
	var out models.AdminUser
	var from string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		actor, err := repos.LockUser(ctx, tx, actorID)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.Unauthorized("Your session has expired. Please log in again.")
		}
		if err != nil {
			return err
		}
		if actor.PlatformRole != models.RoleAdmin {
			return apierr.Forbidden("You need the admin role to do that.")
		}

		target := actor
		if targetID != actorID {
			target, err = repos.LockUser(ctx, tx, targetID)
			if errors.Is(err, repos.ErrNotFound) {
				return apierr.NotFound("No account with that id.")
			}
			if err != nil {
				return err
			}
		}
		if target.PlatformRole == role {
			out = models.AdminUserFrom(target)
			return nil
		}
		if target.PlatformRole == models.RoleAdmin && role != models.RoleAdmin {
			n, err := repos.CountOtherAdmins(ctx, tx, targetID)
			if err != nil {
				return err
			}
			if n == 0 {
				return apierr.Conflict("Product Exit needs at least one admin.")
			}
		}
		if role != models.RoleUser {
			if reason := adminIneligibility(target); reason != "" {
				return apierr.Validation("That account cannot hold a staff role: " + reason + ".")
			}
		}
		out, err = repos.SetPlatformRole(ctx, tx, targetID, role)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.NotFound("No account with that id.")
		}
		if err != nil {
			return err
		}
		from = target.PlatformRole
		return repos.AddAudit(ctx, tx, actorID, "user.role_changed", "user", targetID, map[string]any{
			"from": target.PlatformRole,
			"to":   role,
		})
	})
	if err == nil && from != "" {
		s.alertAdminsAsync(ctx, actorID, "changed the role of "+out.Email+" from "+from+" to "+role)
	}
	return out, err
}

// EnsureFirstAdmin promotes email to admin when nobody is an admin yet.
// A missing or ineligible account is not an error: the person may sign up or
// confirm their email later, and the next startup tries again. promoted is
// false then, and when an admin already exists.
func (s *AdminService) EnsureFirstAdmin(ctx context.Context, email string) (bool, error) {
	email = normalizeEmail(email)
	if email == "" {
		return false, nil
	}
	var promoted bool
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		user, previous, err := repos.PromoteFirstAdmin(ctx, tx, email)
		if errors.Is(err, repos.ErrNotFound) {
			existing, lookupErr := repos.GetUserByEmail(ctx, tx, email)
			if errors.Is(lookupErr, repos.ErrNotFound) {
				return nil
			}
			if lookupErr != nil {
				return lookupErr
			}
			warnIneligibleAdmin(ctx, "BOOTSTRAP_ADMIN_EMAIL", existing)
			return nil
		}
		if err != nil {
			return err
		}
		promoted = true
		return repos.AddAudit(ctx, tx, user.ID, "user.role_changed", "user", user.ID, map[string]any{
			"from":      previous,
			"to":        models.RoleAdmin,
			"bootstrap": true,
		})
	})
	return promoted, err
}

// Results from GrantAdmin.
const (
	AdminGrantSkipped   = "skipped"
	AdminGrantMissing   = "missing"
	AdminGrantUnchanged = "unchanged"
	AdminGrantPromoted  = "promoted"
	// AdminGrantIneligible is an account that exists but may not be promoted.
	AdminGrantIneligible = "ineligible"
)

// adminIneligibility says why an account may not be promoted from the
// environment, or "" when it may. It mirrors the conditions in repos.promoteAdmin.
func adminIneligibility(u models.User) string {
	switch {
	case u.DeletedAt != nil:
		return "the account was deleted"
	case u.SuspendedAt != nil:
		return "the account is suspended"
	case u.DeletionScheduledFor != nil:
		return "the account is scheduled for deletion"
	case u.EmailVerifiedAt == nil:
		return "the email address is not confirmed"
	}
	return ""
}

// warnIneligibleAdmin logs why an address named in setting was passed over. It
// reports false, and logs nothing, for an admin or an eligible account.
func warnIneligibleAdmin(ctx context.Context, setting string, u models.User) bool {
	reason := adminIneligibility(u)
	if u.PlatformRole == models.RoleAdmin || reason == "" {
		return false
	}
	slog.WarnContext(ctx, "account not promoted to admin", "setting", setting, "email", u.Email, "reason", reason)
	return true
}

// GrantAdmin gives email the admin role. Another admin may already exist.
// A missing account is AdminGrantMissing, and one that is unconfirmed,
// suspended, deleted or pending deletion is AdminGrantIneligible. Neither is an
// error: the next startup tries again.
func (s *AdminService) GrantAdmin(ctx context.Context, email string) (string, error) {
	email = normalizeEmail(email)
	if email == "" {
		return AdminGrantSkipped, nil
	}
	var result string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		user, previous, err := repos.GrantAdminByEmail(ctx, tx, email)
		if errors.Is(err, repos.ErrNotFound) {
			existing, lookupErr := repos.GetUserByEmail(ctx, tx, email)
			if errors.Is(lookupErr, repos.ErrNotFound) {
				result = AdminGrantMissing
				return nil
			}
			if lookupErr != nil {
				return lookupErr
			}
			if warnIneligibleAdmin(ctx, "ADMIN_EMAIL", existing) {
				result = AdminGrantIneligible
				return nil
			}
			result = AdminGrantUnchanged
			return nil
		}
		if err != nil {
			return err
		}
		result = AdminGrantPromoted
		return repos.AddAudit(ctx, tx, user.ID, "user.role_changed", "user", user.ID, map[string]any{
			"from":   previous,
			"to":     models.RoleAdmin,
			"source": "ADMIN_EMAIL",
		})
	})
	return result, err
}
