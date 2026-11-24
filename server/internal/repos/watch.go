package repos

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// Watch adds a listing to a user's watchlist. Idempotent.
func Watch(ctx context.Context, db DBTX, userID, listingID uuid.UUID) error {
	_, err := db.Exec(ctx, `INSERT INTO watchlist (user_id, listing_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, userID, listingID)
	return err
}

// Unwatch removes it. Idempotent.
func Unwatch(ctx context.Context, db DBTX, userID, listingID uuid.UUID) error {
	_, err := db.Exec(ctx, `DELETE FROM watchlist WHERE user_id = $1 AND listing_id = $2`, userID, listingID)
	return err
}

// IsWatching reports whether the user watches the listing.
func IsWatching(ctx context.Context, db DBTX, userID, listingID uuid.UUID) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM watchlist WHERE user_id = $1 AND listing_id = $2)`, userID, listingID).Scan(&ok)
	return ok, err
}

// WatchedListings returns the user's watchlist, newest first, in any status.
// Cards are masked like search results.
func WatchedListings(ctx context.Context, db DBTX, userID uuid.UUID) ([]models.ListingSummary, error) {
	rows, err := db.Query(ctx, summarySelectSQL()+` JOIN watchlist w ON w.listing_id = l.id AND w.user_id = $1 ORDER BY w.created_at DESC, l.id LIMIT 200`, userID)
	if err != nil {
		return nil, err
	}
	return scanListingSummaries(rows)
}

// Watchers lists the active users watching a listing.
func Watchers(ctx context.Context, db DBTX, listingID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := db.Query(ctx, `SELECT w.user_id FROM watchlist w JOIN users u ON u.id = w.user_id
		WHERE w.listing_id = $1 AND u.suspended_at IS NULL`, listingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// InsertWatchEvent records an event for a watcher. It returns false when the
// same event was already recorded.
func InsertWatchEvent(ctx context.Context, db DBTX, userID, listingID uuid.UUID, kind, detail, key string) (bool, error) {
	tag, err := db.Exec(ctx, `INSERT INTO watch_events (user_id, listing_id, kind, detail, event_key) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (user_id, event_key) DO NOTHING`, userID, listingID, kind, detail, key)
	return tag.RowsAffected() == 1, err
}

// WatchEvent is an event waiting to go into an email.
type WatchEvent struct {
	ID        int64
	ListingID uuid.UUID
	Kind      string
	Detail    string
	CreatedAt time.Time
}

// UsersWithUnsentWatchEvents lists users who have events not yet emailed.
func UsersWithUnsentWatchEvents(ctx context.Context, db DBTX) ([]uuid.UUID, error) {
	rows, err := db.Query(ctx, `SELECT DISTINCT user_id FROM watch_events WHERE emailed_at IS NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// UnsentWatchEvents returns a user's events not yet emailed, oldest first, locked.
func UnsentWatchEvents(ctx context.Context, db DBTX, userID uuid.UUID, limit int) ([]WatchEvent, error) {
	rows, err := db.Query(ctx, `SELECT id, listing_id, kind, detail, created_at FROM watch_events
		WHERE user_id = $1 AND emailed_at IS NULL ORDER BY created_at, id LIMIT $2 FOR UPDATE SKIP LOCKED`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WatchEvent
	for rows.Next() {
		var e WatchEvent
		if err := rows.Scan(&e.ID, &e.ListingID, &e.Kind, &e.Detail, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// MarkWatchEventsEmailed stamps events once they are in an email.
func MarkWatchEventsEmailed(ctx context.Context, db DBTX, ids []int64) error {
	_, err := db.Exec(ctx, `UPDATE watch_events SET emailed_at = now() WHERE id = ANY($1)`, ids)
	return err
}

// WatchEmailSince reports whether a watchlist email was queued for the user after t.
func WatchEmailSince(ctx context.Context, db DBTX, userID uuid.UUID, t time.Time) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM email_outbox WHERE user_id = $1 AND template_key = 'watchlist_update' AND created_at > $2)`,
		userID, t).Scan(&ok)
	return ok, err
}

// AuctionsEndingWithin lists published auctions that end within d (and haven't ended).
func AuctionsEndingWithin(ctx context.Context, db DBTX, d time.Duration) ([]uuid.UUID, error) {
	rows, err := db.Query(ctx, `SELECT id FROM listings WHERE listing_type = 'auction' AND status = 'published'
		AND ends_at > now() AND ends_at <= now() + make_interval(secs => $1)`, d.Seconds())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ---- saved searches ----

// SavedSearchRow is a stored search.
type SavedSearchRow struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	Name           string
	Query          json.RawMessage
	AlertFrequency string
	LastAlertedAt  *time.Time
	CreatedAt      time.Time
	// Member is set by AlertingSearches: the owner is a Pro buyer.
	Member bool
}

const savedCols = `id, user_id, name, query, alert_frequency, last_alerted_at, created_at`

func scanSaved(row interface{ Scan(...any) error }) (SavedSearchRow, error) {
	var r SavedSearchRow
	err := row.Scan(&r.ID, &r.UserID, &r.Name, &r.Query, &r.AlertFrequency, &r.LastAlertedAt, &r.CreatedAt)
	return r, err
}

// SavedSearchesFor lists a user's saved searches, newest first.
func SavedSearchesFor(ctx context.Context, db DBTX, userID uuid.UUID) ([]SavedSearchRow, error) {
	rows, err := db.Query(ctx, `SELECT `+savedCols+` FROM saved_searches WHERE user_id = $1 ORDER BY created_at DESC, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SavedSearchRow
	for rows.Next() {
		r, err := scanSaved(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CountSavedSearches counts a user's saved searches.
func CountSavedSearches(ctx context.Context, db DBTX, userID uuid.UUID) (int, error) {
	var n int
	err := db.QueryRow(ctx, `SELECT count(*)::int FROM saved_searches WHERE user_id = $1`, userID).Scan(&n)
	return n, err
}

// InsertSavedSearch stores a search.
func InsertSavedSearch(ctx context.Context, db DBTX, userID uuid.UUID, name string, query json.RawMessage, freq string) (SavedSearchRow, error) {
	r, err := scanSaved(db.QueryRow(ctx, `INSERT INTO saved_searches (user_id, name, query, alert_frequency) VALUES ($1, $2, $3, $4)
		RETURNING `+savedCols, userID, name, query, freq))
	return r, translate(err)
}

// UpdateSavedSearch edits one of the user's searches. Nil fields stay as they are.
func UpdateSavedSearch(ctx context.Context, db DBTX, userID, id uuid.UUID, name *string, query json.RawMessage, freq *string) (SavedSearchRow, error) {
	r, err := scanSaved(db.QueryRow(ctx, `UPDATE saved_searches SET name = COALESCE($3, name), query = COALESCE($4, query),
		alert_frequency = COALESCE($5, alert_frequency) WHERE id = $2 AND user_id = $1 RETURNING `+savedCols, userID, id, name, query, freq))
	return r, translate(err)
}

// DeleteSavedSearch removes one of the user's searches.
func DeleteSavedSearch(ctx context.Context, db DBTX, userID, id uuid.UUID) error {
	tag, err := db.Exec(ctx, `DELETE FROM saved_searches WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// AlertingSearches lists every saved search with alerts on, whose owner can be
// emailed. Without the membership, only the owner's oldest freeLimit searches
// run; the rest are paused.
func AlertingSearches(ctx context.Context, db DBTX, freeLimit int, membership string) ([]SavedSearchRow, error) {
	rows, err := db.Query(ctx, `
		WITH ranked AS (
			SELECT s.*, row_number() OVER (PARTITION BY s.user_id ORDER BY s.created_at, s.id) AS n,
			       EXISTS (SELECT 1 FROM entitlements e WHERE e.user_id = s.user_id AND e.subject_type = 'user'
			         AND e.subject_id = s.user_id AND `+grantsSQL("$2")+` AND `+activeEntitlementSQL+`) AS member
			FROM saved_searches s JOIN users u ON u.id = s.user_id WHERE u.suspended_at IS NULL
		)
		SELECT `+savedCols+`, member FROM ranked
		WHERE alert_frequency <> 'off' AND (member OR n <= $1) ORDER BY created_at`, freeLimit, membership)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SavedSearchRow
	for rows.Next() {
		var r SavedSearchRow
		if err := rows.Scan(&r.ID, &r.UserID, &r.Name, &r.Query, &r.AlertFrequency, &r.LastAlertedAt, &r.CreatedAt, &r.Member); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// InsertSearchHit records that a listing matched a search for a user. It
// returns false when the person was already alerted about the listing.
func InsertSearchHit(ctx context.Context, db DBTX, searchID, userID, listingID uuid.UUID, alertedNow bool) (bool, error) {
	tag, err := db.Exec(ctx, `INSERT INTO saved_search_hits (saved_search_id, user_id, listing_id, alerted_at)
		VALUES ($1, $2, $3, CASE WHEN $4 THEN now() END) ON CONFLICT DO NOTHING`, searchID, userID, listingID, alertedNow)
	return tag.RowsAffected() == 1, err
}

// PendingDigestHit is a match waiting for a digest.
type PendingDigestHit struct {
	SearchID   uuid.UUID
	SearchName string
	Frequency  string
	ListingID  uuid.UUID
	CreatedAt  time.Time
}

// UsersWithPendingHits lists users who have matches waiting for a digest.
func UsersWithPendingHits(ctx context.Context, db DBTX) ([]uuid.UUID, error) {
	rows, err := db.Query(ctx, `SELECT DISTINCT h.user_id FROM saved_search_hits h JOIN saved_searches s ON s.id = h.saved_search_id
		WHERE h.alerted_at IS NULL AND s.alert_frequency IN ('instant', 'daily', 'weekly')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// PendingHitsFor returns a user's matches waiting for a digest, oldest first.
func PendingHitsFor(ctx context.Context, db DBTX, userID uuid.UUID, frequencies []string) ([]PendingDigestHit, error) {
	rows, err := db.Query(ctx, `SELECT s.id, s.name, s.alert_frequency, h.listing_id, h.created_at
		FROM saved_search_hits h JOIN saved_searches s ON s.id = h.saved_search_id
		JOIN listings l ON l.id = h.listing_id
		WHERE h.user_id = $1 AND h.alerted_at IS NULL AND s.alert_frequency = ANY($2) AND l.status = 'published'
		ORDER BY h.created_at, h.listing_id FOR UPDATE OF h SKIP LOCKED`, userID, frequencies)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PendingDigestHit
	for rows.Next() {
		var h PendingDigestHit
		if err := rows.Scan(&h.SearchID, &h.SearchName, &h.Frequency, &h.ListingID, &h.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// MarkHitsAlerted stamps the matches of a user that a digest covered, and the searches.
func MarkHitsAlerted(ctx context.Context, db DBTX, userID uuid.UUID, frequencies []string) error {
	if _, err := db.Exec(ctx, `UPDATE saved_search_hits h SET alerted_at = now() FROM saved_searches s
		WHERE s.id = h.saved_search_id AND h.user_id = $1 AND h.alerted_at IS NULL AND s.alert_frequency = ANY($2)`, userID, frequencies); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `UPDATE saved_searches SET last_alerted_at = now() WHERE user_id = $1 AND alert_frequency = ANY($2)`, userID, frequencies)
	return err
}

// UserTimezone returns the zone name a user's digests are timed in.
func UserTimezone(ctx context.Context, db DBTX, userID uuid.UUID) (string, error) {
	var tz string
	err := db.QueryRow(ctx, `SELECT timezone FROM users WHERE id = $1`, userID).Scan(&tz)
	return tz, translate(err)
}

// DigestSentOn reports whether a digest was queued for the user under the key.
func DigestSentOn(ctx context.Context, db DBTX, key string) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM email_outbox WHERE dedupe_key = $1)`, key).Scan(&ok)
	return ok, err
}
