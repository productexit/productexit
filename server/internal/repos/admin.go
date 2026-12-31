package repos

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/models"
)

const adminUserColumns = `id, email, display_name, platform_role, kyc_status, suspended_at, suspension_reason, created_at`

func adminUserDest(u *models.AdminUser) []any {
	return []any{&u.ID, &u.Email, &u.DisplayName, &u.PlatformRole, &u.KYCStatus, &u.SuspendedAt, &u.SuspensionReason, &u.CreatedAt}
}

func scanAdminUser(row interface{ Scan(...any) error }) (models.AdminUser, error) {
	var u models.AdminUser
	err := row.Scan(adminUserDest(&u)...)
	return u, translate(err)
}

// likeContains turns a search box value into a LIKE pattern. %, _ and \ in
// the text match themselves.
func likeContains(q string) string {
	q = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
	return "%" + q + "%"
}

// AdminUserFilter narrows an account search.
type AdminUserFilter struct {
	Query string // name, email, or exact account id
	Role  string // empty = any
	// Status is "", "active" or "suspended".
	Status string
	Sort   AdminSort // zero = by name
}

const adminUserWhere = `
	($1 = '' OR email ILIKE $2 ESCAPE '\' OR display_name ILIKE $2 ESCAPE '\' OR id::text = lower($1))
	AND ($3 = '' OR platform_role = $3)
	AND ($4 = '' OR ($4 = 'suspended' AND suspended_at IS NOT NULL) OR ($4 = 'active' AND suspended_at IS NULL AND deleted_at IS NULL))`

// ListAdminUsers returns accounts matching the filter, plus the full match
// count. An empty filter matches every account.
func ListAdminUsers(ctx context.Context, db DBTX, f AdminUserFilter, limit, offset int) (models.AdminUserList, error) {
	pattern := likeContains(f.Query)
	out := models.AdminUserList{Users: []models.AdminUser{}}
	if err := db.QueryRow(ctx, `SELECT count(*) FROM users WHERE `+adminUserWhere,
		f.Query, pattern, f.Role, f.Status).Scan(&out.Total); err != nil {
		return models.AdminUserList{}, translate(err)
	}
	rows, err := db.Query(ctx, `
		SELECT `+adminUserColumns+`
		FROM users
		WHERE `+adminUserWhere+`
		ORDER BY `+f.Sort.orderBy(adminUserSorts, "lower(display_name), email")+`
		LIMIT $5 OFFSET $6`, f.Query, pattern, f.Role, f.Status, limit, offset)
	if err != nil {
		return models.AdminUserList{}, translate(err)
	}
	defer rows.Close()
	for rows.Next() {
		var u models.AdminUser
		if err := rows.Scan(adminUserDest(&u)...); err != nil {
			return models.AdminUserList{}, translate(err)
		}
		out.Users = append(out.Users, u)
	}
	return out, translate(rows.Err())
}

// GetAdminUserDetail loads the lookup view of one account.
// SetSuccessFeeWaived waives (or restores) the success fee on deals opened on
// this seller's listings from now on, returning the previous value.
func SetSuccessFeeWaived(ctx context.Context, db DBTX, userID uuid.UUID, waived bool) (bool, error) {
	var before bool
	err := db.QueryRow(ctx, `
		UPDATE users u SET success_fee_waived = $2, updated_at = now()
		  FROM (SELECT success_fee_waived FROM users WHERE id = $1) prev
		 WHERE u.id = $1
		RETURNING prev.success_fee_waived`, userID, waived).Scan(&before)
	return before, translate(err)
}

func GetAdminUserDetail(ctx context.Context, db DBTX, id uuid.UUID) (models.AdminUserDetail, error) {
	var d models.AdminUserDetail
	dest := append(adminUserDest(&d.AdminUser), &d.FirstName, &d.LastName, &d.BackgroundCheckStatus, &d.IdentityVerifiedAt,
		&d.LastSignInAt, &d.ListingCount, &d.OffersMade, &d.DealsAsBuyer, &d.DealsAsSeller,
		&d.EmailSuppressedAt, &d.EmailSuppressedReason, &d.ReferralRewardBps, &d.SuccessFeeWaived)
	err := db.QueryRow(ctx, `
		SELECT `+adminUserColumns+`, first_name, last_name, background_check_status, identity_verified_at,
		       (SELECT max(created_at) FROM refresh_tokens WHERE user_id = users.id),
		       (SELECT count(*) FROM products WHERE owner_id = users.id),
		       (SELECT count(*) FROM offers WHERE buyer_id = users.id),
		       (SELECT count(*) FROM deals WHERE buyer_id = users.id),
		       (SELECT count(*) FROM deals WHERE seller_id = users.id),
		       email_suppressed_at, email_suppressed_reason, referral_reward_bps, success_fee_waived
		FROM users WHERE id = $1`, id).Scan(dest...)
	if err != nil {
		return models.AdminUserDetail{}, translate(err)
	}

	rows, err := db.Query(ctx, `
		SELECT a.id, a.action, coalesce(u.display_name, 'System'), a.data, a.created_at
		FROM audit_log a
		LEFT JOIN users u ON u.id = a.actor_id
		WHERE a.entity = 'user' AND a.entity_id = $1
		ORDER BY a.id DESC
		LIMIT 25`, id.String())
	if err != nil {
		return models.AdminUserDetail{}, translate(err)
	}
	defer rows.Close()
	d.Activity = []models.AdminAuditEntry{}
	for rows.Next() {
		var e models.AdminAuditEntry
		var raw []byte
		if err := rows.Scan(&e.ID, &e.Action, &e.ActorName, &raw, &e.CreatedAt); err != nil {
			return models.AdminUserDetail{}, translate(err)
		}
		e.Data = map[string]any{}
		_ = json.Unmarshal(raw, &e.Data)
		d.Activity = append(d.Activity, e)
	}
	return d, translate(rows.Err())
}

// SetSuspension suspends (reason set) or reinstates (suspended false) an account.
func SetSuspension(ctx context.Context, db DBTX, id uuid.UUID, suspended bool, reason string) (models.AdminUser, error) {
	return scanAdminUser(db.QueryRow(ctx, `
		UPDATE users
		SET suspended_at = CASE WHEN $2 THEN now() END,
		    suspension_reason = CASE WHEN $2 THEN $3 ELSE '' END,
		    updated_at = now()
		WHERE id = $1
		RETURNING `+adminUserColumns, id, suspended, reason))
}

// EmailTemplate is a stored override of a built-in email.
type EmailTemplate struct {
	Key       string
	Subject   string
	Body      string
	Blocks    []byte // JSON; nil when the layout follows from Body
	UpdatedAt time.Time
}

// ListEmailTemplates returns every stored override.
func ListEmailTemplates(ctx context.Context, db DBTX) (map[string]EmailTemplate, error) {
	rows, err := db.Query(ctx, `SELECT key, subject, body, blocks, updated_at FROM email_templates`)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()
	out := map[string]EmailTemplate{}
	for rows.Next() {
		var t EmailTemplate
		if err := rows.Scan(&t.Key, &t.Subject, &t.Body, &t.Blocks, &t.UpdatedAt); err != nil {
			return nil, translate(err)
		}
		out[t.Key] = t
	}
	return out, translate(rows.Err())
}

// GetEmailTemplate returns one stored override, or ErrNotFound.
func GetEmailTemplate(ctx context.Context, db DBTX, key string) (EmailTemplate, error) {
	var t EmailTemplate
	err := db.QueryRow(ctx, `SELECT key, subject, body, blocks, updated_at FROM email_templates WHERE key = $1`, key).
		Scan(&t.Key, &t.Subject, &t.Body, &t.Blocks, &t.UpdatedAt)
	return t, translate(err)
}

// SaveEmailTemplate stores an override.
func SaveEmailTemplate(ctx context.Context, db DBTX, actorID uuid.UUID, key, subject, body string, blocks []byte) error {
	_, err := db.Exec(ctx, `
		INSERT INTO email_templates (key, subject, body, updated_by, blocks, updated_at)
		VALUES ($1, $2, $3, $4, $5, now())
		ON CONFLICT (key) DO UPDATE SET subject = $2, body = $3, updated_by = $4, blocks = $5, updated_at = now()`,
		key, subject, body, actorID, blocks)
	return err
}

// DeleteEmailTemplate removes an override so the built-in default applies.
func DeleteEmailTemplate(ctx context.Context, db DBTX, key string) error {
	_, err := db.Exec(ctx, `DELETE FROM email_templates WHERE key = $1`, key)
	return err
}

// CountOtherAdmins returns how many admins would be left without one account:
// live ones, neither suspended nor on their way out. It holds a lock until the
// transaction ends, so two admins leaving at once can't each count the other.
// Call it after locking the account's own row, as every caller does.
func CountOtherAdmins(ctx context.Context, tx DBTX, except uuid.UUID) (int, error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('productexit.last_admin', 0))`); err != nil {
		return 0, err
	}
	var n int
	err := tx.QueryRow(ctx, `SELECT count(*)::int FROM users WHERE platform_role = 'admin' AND id <> $1
		AND deleted_at IS NULL AND suspended_at IS NULL AND deletion_scheduled_for IS NULL`, except).Scan(&n)
	return n, err
}

// LiveAdmins returns the admins who can sign in.
func LiveAdmins(ctx context.Context, db DBTX) ([]models.User, error) {
	rows, err := db.Query(ctx, `SELECT id, email, display_name FROM users WHERE platform_role = 'admin'
		AND deleted_at IS NULL AND suspended_at IS NULL ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.User, error) {
		var u models.User
		err := row.Scan(&u.ID, &u.Email, &u.DisplayName)
		return u, err
	})
}

// SetPlatformRole stores a new platform role. ErrNotFound if the account is gone.
func SetPlatformRole(ctx context.Context, db DBTX, id uuid.UUID, role string) (models.AdminUser, error) {
	return scanAdminUser(db.QueryRow(ctx, `
		UPDATE users SET platform_role = $2, updated_at = now()
		WHERE id = $1
		RETURNING `+adminUserColumns, id, role))
}

// GrantAdminByEmail sets email to admin. ErrNotFound when that account is
// missing, already an admin, or not eligible (see promoteAdmin).
func GrantAdminByEmail(ctx context.Context, db DBTX, email string) (models.AdminUser, string, error) {
	return promoteAdmin(ctx, db, email, false)
}

// PromoteFirstAdmin sets email to admin when the platform has none.
// ErrNotFound when that account is missing or not eligible (see promoteAdmin),
// or an admin already exists. An anonymised account doesn't count as one.
func PromoteFirstAdmin(ctx context.Context, db DBTX, email string) (models.AdminUser, string, error) {
	return promoteAdmin(ctx, db, email, true)
}

// promoteAdmin only takes an account whose owner has proved they control the
// address: signup is open, so anyone can register an address first. Suspended,
// anonymised and pending-deletion accounts are refused too. Keep the conditions
// in step with service.adminIneligibility.
func promoteAdmin(ctx context.Context, db DBTX, email string, onlyFirst bool) (models.AdminUser, string, error) {
	var u models.AdminUser
	var previous string
	err := db.QueryRow(ctx, `
		WITH candidate AS (
			SELECT id, platform_role AS previous
			FROM users
			WHERE email = $1
			  AND platform_role <> 'admin'
			  AND email_verified_at IS NOT NULL
			  AND suspended_at IS NULL
			  AND deleted_at IS NULL
			  AND deletion_scheduled_for IS NULL
			  AND ($2 = false OR NOT EXISTS (SELECT 1 FROM users WHERE platform_role = 'admin' AND deleted_at IS NULL))
			FOR UPDATE
		),
		updated AS (
			UPDATE users SET platform_role = 'admin', updated_at = now()
			WHERE id IN (SELECT id FROM candidate)
			RETURNING `+adminUserColumns+`
		)
		SELECT updated.id, updated.email, updated.display_name, updated.platform_role, updated.kyc_status,
		       updated.suspended_at, updated.suspension_reason, updated.created_at, candidate.previous
		FROM updated
		JOIN candidate ON candidate.id = updated.id`, email, onlyFirst).
		Scan(append(adminUserDest(&u), &previous)...)
	return u, previous, translate(err)
}
