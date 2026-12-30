package repos

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// PushDevice is a live device token of an account.
type PushDevice struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	Token       string
	Environment string
	App         string // AppMarketplace or AppAdmin
}

// The apps a device token can belong to.
const (
	AppMarketplace = "marketplace"
	AppAdmin       = "admin"
)

// deviceAppSQL is true when account u may use the app device d belongs to:
// anyone the marketplace's, only staff the admin one.
const deviceAppSQL = `(d.app = 'marketplace' OR (` + staffAlertableSQL + `))`

// PushNotification is a notification the push sender claimed.
type PushNotification struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	Kind      string
	Link      string
	CreatedAt time.Time
}

// pushScopeSQL limits the sender to some users ($1, NULL for everyone), so
// tests never push other people's rows from the shared database.
const pushScopeSQL = `($1::uuid[] IS NULL OR n.user_id = ANY($1))`

// pushableUserSQL is true for an account (table u) that may get pushes: not
// suspended, deleted or waiting for deletion, and still signed in somewhere (a
// refresh token neither revoked nor expired). A session that ended on the
// server (expiry, a replayed token, a logout the app made offline) stops the
// pushes until the person signs in again.
const pushableUserSQL = `u.suspended_at IS NULL AND u.deleted_at IS NULL AND u.deletion_scheduled_for IS NULL
	AND EXISTS (SELECT 1 FROM refresh_tokens r WHERE r.user_id = u.id AND r.revoked_at IS NULL AND r.expires_at > now())`

// RegisterPushDevice stores a device token for the user. A token another
// account had moves to this one, and a disabled token is live again. The user
// keeps at most max devices for each app: beyond that, disabled ones go first, then the
// least recently used; the device being registered always stays.
// Run it in a transaction (the cap is kept under a per-user lock).
func RegisterPushDevice(ctx context.Context, db DBTX, userID uuid.UUID, token, environment, app string, max int) error {
	if _, err := db.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('push_devices:' || $1::text))`, userID); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `
		INSERT INTO push_devices (user_id, token, environment, app, last_used_at) VALUES ($1, $2, $3, $4, now())
		ON CONFLICT (token) DO UPDATE SET
		    user_id = EXCLUDED.user_id,
		    environment = EXCLUDED.environment,
		    app = EXCLUDED.app,
		    created_at = CASE WHEN push_devices.user_id = EXCLUDED.user_id THEN push_devices.created_at ELSE now() END,
		    last_used_at = now(),
		    disabled_at = NULL`, userID, token, environment, app)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		DELETE FROM push_devices WHERE id IN (
		    SELECT id FROM push_devices WHERE user_id = $1 AND app = $4
		    ORDER BY token = $3 DESC, disabled_at IS NULL DESC, last_used_at DESC NULLS LAST, created_at DESC, id
		    OFFSET $2)`, userID, max, token, app)
	return err
}

// DeletePushDevice removes the user's own device. Someone else's token, or an
// unknown one, is left alone.
func DeletePushDevice(ctx context.Context, db DBTX, userID uuid.UUID, token string) error {
	_, err := db.Exec(ctx, `DELETE FROM push_devices WHERE user_id = $1 AND token = $2`, userID, token)
	return err
}

// DeleteUserPushDevices removes every device of the user. Call it in the
// transaction that ends their sessions or account for good.
func DeleteUserPushDevices(ctx context.Context, db DBTX, userID uuid.UUID) error {
	_, err := db.Exec(ctx, `DELETE FROM push_devices WHERE user_id = $1`, userID)
	return err
}

// MarkUnpushableNotifications marks, without sending, unhandled notifications
// that won't be pushed: created before staleBefore, already read, or for an
// account with no live device or that may not get pushes. Rows another sender
// holds are skipped.
func MarkUnpushableNotifications(ctx context.Context, db DBTX, only []uuid.UUID, staleBefore time.Time, limit int) (int64, error) {
	tag, err := db.Exec(ctx, `
		UPDATE notifications SET pushed_at = now()
		WHERE id IN (
		    SELECT n.id FROM notifications n
		    WHERE n.pushed_at IS NULL AND `+pushScopeSQL+`
		      AND (n.created_at < $2 OR n.read_at IS NOT NULL OR NOT EXISTS (
		          SELECT 1 FROM push_devices d JOIN users u ON u.id = d.user_id
		          WHERE d.user_id = n.user_id AND d.app = 'marketplace' AND d.disabled_at IS NULL AND `+pushableUserSQL+`))
		    LIMIT $3
		    FOR UPDATE OF n SKIP LOCKED)`, nullableIDs(only), staleBefore, limit)
	return tag.RowsAffected(), err
}

// ClaimPushNotifications takes up to limit unhandled notifications, oldest
// first, and marks them handled in the same statement, so no transaction is
// open while they are sent and no other sender takes them.
func ClaimPushNotifications(ctx context.Context, db DBTX, only []uuid.UUID, limit int) ([]PushNotification, error) {
	rows, err := db.Query(ctx, `
		UPDATE notifications t SET pushed_at = now()
		FROM (
		    SELECT n.id FROM notifications n
		    WHERE n.pushed_at IS NULL AND `+pushScopeSQL+`
		    ORDER BY n.created_at, n.id
		    LIMIT $2
		    FOR UPDATE OF n SKIP LOCKED
		) c
		WHERE t.id = c.id
		RETURNING t.id, t.user_id, t.kind, t.link, t.created_at`, nullableIDs(only), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PushNotification
	for rows.Next() {
		var n PushNotification
		if err := rows.Scan(&n.ID, &n.UserID, &n.Kind, &n.Link, &n.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// ReleasePushNotifications hands claimed notifications back to the sender,
// for a tick that stopped before reaching them.
func ReleasePushNotifications(ctx context.Context, db DBTX, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := db.Exec(ctx, `UPDATE notifications SET pushed_at = NULL WHERE id = ANY($1)`, ids)
	return err
}

// LivePushDevices returns the users' live devices with this app, for those who
// may get pushes there.
func LivePushDevices(ctx context.Context, db DBTX, users []uuid.UUID, app string) (map[uuid.UUID][]PushDevice, error) {
	rows, err := db.Query(ctx, `
		SELECT d.id, d.user_id, d.token, d.environment, d.app
		FROM push_devices d JOIN users u ON u.id = d.user_id
		WHERE d.user_id = ANY($1) AND d.app = $2 AND d.disabled_at IS NULL AND `+pushableUserSQL+` AND `+deviceAppSQL+`
		ORDER BY d.created_at, d.id`, users, app)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID][]PushDevice{}
	for rows.Next() {
		var d PushDevice
		if err := rows.Scan(&d.ID, &d.UserID, &d.Token, &d.Environment, &d.App); err != nil {
			return nil, err
		}
		out[d.UserID] = append(out[d.UserID], d)
	}
	return out, rows.Err()
}

// PushDeviceStillLive reports whether the device still belongs to the user, is
// live and the account may get pushes: checked just before each send, because
// a phone can sign in to another account after the devices were read.
func PushDeviceStillLive(ctx context.Context, db DBTX, deviceID, userID uuid.UUID) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM push_devices d JOIN users u ON u.id = d.user_id
		               WHERE d.id = $1 AND d.user_id = $2 AND d.disabled_at IS NULL AND `+pushableUserSQL+` AND `+deviceAppSQL+`)`,
		deviceID, userID).Scan(&ok)
	return ok, err
}

// DisablePushDevice stops sending to a device whose token APNs says is gone.
// It touches only the row still owned by userID, so a token that just moved to
// another account stays live for it.
func DisablePushDevice(ctx context.Context, db DBTX, deviceID, userID uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE push_devices SET disabled_at = now() WHERE id = $1 AND user_id = $2 AND disabled_at IS NULL`, deviceID, userID)
	return err
}

// TouchPushDevice records a successful send.
func TouchPushDevice(ctx context.Context, db DBTX, deviceID uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE push_devices SET last_used_at = now() WHERE id = $1`, deviceID)
	return err
}

// nullableIDs is nil (SQL NULL, everyone) for an empty list.
func nullableIDs(ids []uuid.UUID) []uuid.UUID {
	if len(ids) == 0 {
		return nil
	}
	return ids
}
