package repos

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// blockedSQL is true when either of two people has blocked the other. a and b
// are SQL expressions for their user ids.
func blockedSQL(a, b string) string {
	return `EXISTS (SELECT 1 FROM user_blocks ub
		WHERE (ub.blocker_id = ` + a + ` AND ub.blocked_id = ` + b + `)
		   OR (ub.blocker_id = ` + b + ` AND ub.blocked_id = ` + a + `))`
}

// Blocked reports whether either person has blocked the other.
func Blocked(ctx context.Context, db DBTX, a, b uuid.UUID) (bool, error) {
	var blocked bool
	err := db.QueryRow(ctx, `SELECT `+blockedSQL("$1::uuid", "$2::uuid"), a, b).Scan(&blocked)
	return blocked, err
}

// HasBlocked reports whether blocker has blocked the other person. It says
// nothing about the other direction, so its answer may be shown to blocker.
func HasBlocked(ctx context.Context, db DBTX, blocker, other uuid.UUID) (bool, error) {
	var blocked bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM user_blocks WHERE blocker_id = $1 AND blocked_id = $2)`,
		blocker, other).Scan(&blocked)
	return blocked, err
}

// Block records that blocker has blocked the other person. Blocking again
// changes nothing. ErrNotFound when there is no such account, or it was deleted.
func Block(ctx context.Context, db DBTX, blocker, other uuid.UUID) error {
	var found bool
	err := db.QueryRow(ctx, `
		WITH person AS (SELECT id FROM users WHERE id = $2 AND deleted_at IS NULL),
		     added AS (INSERT INTO user_blocks (blocker_id, blocked_id) SELECT $1, id FROM person ON CONFLICT DO NOTHING)
		SELECT EXISTS (SELECT 1 FROM person)`, blocker, other).Scan(&found)
	if err == nil && !found {
		return ErrNotFound
	}
	return err
}

// Unblock removes a block. Idempotent.
func Unblock(ctx context.Context, db DBTX, blocker, other uuid.UUID) error {
	_, err := db.Exec(ctx, `DELETE FROM user_blocks WHERE blocker_id = $1 AND blocked_id = $2`, blocker, other)
	return err
}

// BlockedPeople lists who the user has blocked, newest first.
func BlockedPeople(ctx context.Context, db DBTX, blocker uuid.UUID) ([]models.BlockedPerson, error) {
	rows, err := db.Query(ctx, `
		SELECT u.id, u.display_name, u.avatar_file, u.updated_at, b.created_at
		FROM user_blocks b JOIN users u ON u.id = b.blocked_id
		WHERE b.blocker_id = $1 ORDER BY b.created_at DESC, u.id`, blocker)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.BlockedPerson{}
	for rows.Next() {
		var p models.BlockedPerson
		var avatarFile string
		var updated time.Time
		if err := rows.Scan(&p.UserID, &p.DisplayName, &avatarFile, &updated, &p.CreatedAt); err != nil {
			return nil, err
		}
		p.AvatarURL = models.AvatarURL(p.UserID, avatarFile, updated)
		out = append(out, p)
	}
	return out, rows.Err()
}
