package repos

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/sellbility/sellbility/server/internal/models"
)

const adminUserColumns = `id, email, display_name, platform_role, created_at`

func scanAdminUser(row interface{ Scan(...any) error }) (models.AdminUser, error) {
	var u models.AdminUser
	err := row.Scan(&u.ID, &u.Email, &u.DisplayName, &u.PlatformRole, &u.CreatedAt)
	return u, translate(err)
}

// likeContains turns a search box value into a LIKE pattern. %, _ and \ in
// the text match themselves.
func likeContains(q string) string {
	q = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
	return "%" + q + "%"
}

// ListAdminUsers returns accounts matching name or email, plus the full match
// count. An empty query matches every account.
func ListAdminUsers(ctx context.Context, db DBTX, query string, limit, offset int) (models.AdminUserList, error) {
	pattern := likeContains(query)
	rows, err := db.Query(ctx, `
		WITH matched AS (
			SELECT `+adminUserColumns+`
			FROM users
			WHERE $1 = '' OR email ILIKE $2 ESCAPE '\' OR display_name ILIKE $2 ESCAPE '\'
		)
		SELECT id, email, display_name, platform_role, created_at,
		       (SELECT count(*) FROM matched)
		FROM matched
		ORDER BY lower(display_name), email
		LIMIT $3 OFFSET $4`, query, pattern, limit, offset)
	if err != nil {
		return models.AdminUserList{}, translate(err)
	}
	defer rows.Close()

	out := models.AdminUserList{Users: []models.AdminUser{}}
	for rows.Next() {
		var u models.AdminUser
		if err := rows.Scan(&u.ID, &u.Email, &u.DisplayName, &u.PlatformRole, &u.CreatedAt, &out.Total); err != nil {
			return models.AdminUserList{}, translate(err)
		}
		out.Users = append(out.Users, u)
	}
	if err := rows.Err(); err != nil {
		return models.AdminUserList{}, translate(err)
	}
	if len(out.Users) == 0 {
		// The page is empty, so the window count above never ran. Count directly.
		err := db.QueryRow(ctx, `
			SELECT count(*) FROM users
			WHERE $1 = '' OR email ILIKE $2 ESCAPE '\' OR display_name ILIKE $2 ESCAPE '\'`,
			query, pattern).Scan(&out.Total)
		if err != nil {
			return models.AdminUserList{}, translate(err)
		}
	}
	return out, nil
}

// CountAdmins returns how many accounts currently have the admin role.
func CountAdmins(ctx context.Context, db DBTX) (int, error) {
	var n int
	err := db.QueryRow(ctx, `SELECT count(*) FROM users WHERE platform_role = 'admin'`).Scan(&n)
	return n, err
}

// SetPlatformRole stores a new platform role. ErrNotFound if the account is gone.
func SetPlatformRole(ctx context.Context, db DBTX, id uuid.UUID, role string) (models.AdminUser, error) {
	return scanAdminUser(db.QueryRow(ctx, `
		UPDATE users SET platform_role = $2, updated_at = now()
		WHERE id = $1
		RETURNING `+adminUserColumns, id, role))
}

// GrantAdminByEmail sets email to admin. ErrNotFound when that account is
// missing or already an admin.
func GrantAdminByEmail(ctx context.Context, db DBTX, email string) (models.AdminUser, string, error) {
	return promoteAdmin(ctx, db, email, false)
}

// PromoteFirstAdmin sets email to admin when the platform has none.
// ErrNotFound when that account is missing or an admin already exists.
func PromoteFirstAdmin(ctx context.Context, db DBTX, email string) (models.AdminUser, string, error) {
	return promoteAdmin(ctx, db, email, true)
}

func promoteAdmin(ctx context.Context, db DBTX, email string, onlyFirst bool) (models.AdminUser, string, error) {
	var u models.AdminUser
	var previous string
	err := db.QueryRow(ctx, `
		WITH candidate AS (
			SELECT id, platform_role AS previous
			FROM users
			WHERE email = $1
			  AND platform_role <> 'admin'
			  AND ($2 = false OR NOT EXISTS (SELECT 1 FROM users WHERE platform_role = 'admin'))
			FOR UPDATE
		),
		updated AS (
			UPDATE users SET platform_role = 'admin', updated_at = now()
			WHERE id IN (SELECT id FROM candidate)
			RETURNING `+adminUserColumns+`
		)
		SELECT updated.id, updated.email, updated.display_name, updated.platform_role, updated.created_at,
		       candidate.previous
		FROM updated
		JOIN candidate ON candidate.id = updated.id`, email, onlyFirst).
		Scan(&u.ID, &u.Email, &u.DisplayName, &u.PlatformRole, &u.CreatedAt, &previous)
	return u, previous, translate(err)
}
