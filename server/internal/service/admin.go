package service

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sellbility/sellbility/server/internal/apierr"
	"github.com/sellbility/sellbility/server/internal/models"
	"github.com/sellbility/sellbility/server/internal/repos"
)

const (
	adminPageSize    = 50
	adminPageMax     = 100
	maxAdminQueryLen = 100
)

// AdminService grants platform roles. Every account starts as user.
type AdminService struct {
	pool *pgxpool.Pool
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
	if err := s.Authorize(ctx, actorID); err != nil {
		return models.AdminUserList{}, err
	}
	query = strings.TrimSpace(query)
	if utf8.RuneCountInString(query) > maxAdminQueryLen {
		return models.AdminUserList{}, apierr.Validation("Search must be 100 characters or fewer.")
	}
	if limit <= 0 {
		limit = adminPageSize
	}
	if limit > adminPageMax {
		limit = adminPageMax
	}
	if offset < 0 {
		return models.AdminUserList{}, apierr.Validation("offset must be a non-negative whole number.")
	}
	return repos.ListAdminUsers(ctx, s.pool, query, limit, offset)
}

// SetRole grants user, support, or admin. It refuses to remove the last admin.
func (s *AdminService) SetRole(ctx context.Context, actorID, targetID uuid.UUID, role string) (models.AdminUser, error) {
	if !models.ValidPlatformRole(role) {
		return models.AdminUser{}, apierr.Validation("Role must be user, support, or admin.")
	}
	var out models.AdminUser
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
			n, err := repos.CountAdmins(ctx, tx)
			if err != nil {
				return err
			}
			if n <= 1 {
				return apierr.Conflict("Sellbility needs at least one admin.")
			}
		}
		out, err = repos.SetPlatformRole(ctx, tx, targetID, role)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.NotFound("No account with that id.")
		}
		if err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "user.role_changed", "user", targetID, map[string]any{
			"from": target.PlatformRole,
			"to":   role,
		})
	})
	return out, err
}

// EnsureFirstAdmin promotes email to admin when nobody is an admin yet.
// A missing account is not an error: the person may sign up later.
// promoted is false when an admin already exists or the account is missing.
func (s *AdminService) EnsureFirstAdmin(ctx context.Context, email string) (bool, error) {
	email = normalizeEmail(email)
	if email == "" {
		return false, nil
	}
	var promoted bool
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		user, previous, err := repos.PromoteFirstAdmin(ctx, tx, email)
		if errors.Is(err, repos.ErrNotFound) {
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
)

// GrantAdmin gives email the admin role. Another admin may already exist.
// A missing account is AdminGrantMissing, not an error: they may sign up later.
func (s *AdminService) GrantAdmin(ctx context.Context, email string) (string, error) {
	email = normalizeEmail(email)
	if email == "" {
		return AdminGrantSkipped, nil
	}
	var result string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		user, previous, err := repos.GrantAdminByEmail(ctx, tx, email)
		if errors.Is(err, repos.ErrNotFound) {
			_, lookupErr := repos.GetUserByEmail(ctx, tx, email)
			if errors.Is(lookupErr, repos.ErrNotFound) {
				result = AdminGrantMissing
				return nil
			}
			if lookupErr != nil {
				return lookupErr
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
