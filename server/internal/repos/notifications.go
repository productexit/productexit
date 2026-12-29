package repos

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// Outbox statuses.
const (
	OutboxPending = "pending"
	OutboxSent    = "sent"
	OutboxFailed  = "failed"
	OutboxSkipped = "skipped"
)

// preferenceColumn maps a notification category to its users column.
var preferenceColumn = map[string]string{
	"offers":      "notify_offers",
	"bids":        "notify_bids",
	"deals":       "notify_deals",
	"messages":    "notify_messages",
	"marketing":   "notify_marketing",
	"watchlist":   "notify_watchlist",
	"reports":     "notify_reports",
	"digest":      digestWantedSQL,
	"invitations": `COALESCE((SELECT bp.open_to_invitations FROM buyer_profiles bp WHERE bp.user_id = users.id), true)`,
}

// digestWantedSQL is whether the account (table users) gets the weekly digest:
// their own choice, or else yes for anyone who has acted as a buyer.
const digestWantedSQL = `COALESCE(users.notify_digest,
	EXISTS (SELECT 1 FROM buyer_profiles x WHERE x.user_id = users.id)
	OR EXISTS (SELECT 1 FROM saved_searches x WHERE x.user_id = users.id)
	OR EXISTS (SELECT 1 FROM watchlist x WHERE x.user_id = users.id)
	OR EXISTS (SELECT 1 FROM offers x WHERE x.buyer_id = users.id)
	OR EXISTS (SELECT 1 FROM bids x WHERE x.bidder_id = users.id))`

// UserWantsEmail reports whether the user's preference for category allows
// email. An unknown category is always allowed.
func UserWantsEmail(ctx context.Context, db DBTX, userID uuid.UUID, category string) (bool, error) {
	col, ok := preferenceColumn[category]
	if !ok {
		return true, nil
	}
	var want bool
	err := db.QueryRow(ctx, `SELECT `+col+` FROM users WHERE id = $1`, userID).Scan(&want)
	return want, translate(err)
}

// DisablePreference switches one email category off for the user.
func DisablePreference(ctx context.Context, db DBTX, userID uuid.UUID, category string) error {
	col, ok := preferenceColumn[category]
	if !ok {
		return fmt.Errorf("unknown notification category %q", category)
	}
	switch category {
	case "invitations":
		_, err := db.Exec(ctx, `UPDATE buyer_profiles SET open_to_invitations = FALSE, updated_at = now() WHERE user_id = $1`, userID)
		return err
	case "digest":
		if err := UnsubscribeAccountEmail(ctx, db, userID); err != nil {
			return err
		}
		col = "notify_digest"
	}
	_, err := db.Exec(ctx, `UPDATE users SET `+col+` = FALSE, updated_at = now() WHERE id = $1`, userID)
	return err
}

// NewEmail is an email to queue.
type NewEmail struct {
	UserID      uuid.UUID
	TemplateKey string
	Data        map[string]string
	DedupeKey   string
	Status      string // OutboxPending or OutboxSkipped
	// SendAfter delays the email; zero means now on the database's clock,
	// which is the clock ClaimDueEmail compares with (clock_timestamp, so
	// emails queued in one transaction keep the order they were queued in).
	SendAfter time.Time
}

// EnqueueEmail adds an email to the outbox. It reports false when the dedupe
// key was already used, so the same event never queues twice.
func EnqueueEmail(ctx context.Context, db DBTX, e NewEmail) (bool, error) {
	data, err := json.Marshal(e.Data)
	if err != nil {
		return false, err
	}
	if e.Status == "" {
		e.Status = OutboxPending
	}
	var sendAfter *time.Time
	if !e.SendAfter.IsZero() {
		sendAfter = &e.SendAfter
	}
	tag, err := db.Exec(ctx, `
		INSERT INTO email_outbox (user_id, template_key, data, dedupe_key, status, send_after)
		VALUES ($1, $2, $3, $4, $5, COALESCE($6::timestamptz, clock_timestamp()))
		ON CONFLICT (dedupe_key) DO NOTHING`,
		e.UserID, e.TemplateKey, data, e.DedupeKey, e.Status, sendAfter)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// OutboxEmail is a claimed outbox row with its recipient: an account, or a
// newsletter subscriber (SubscriberID set, UserID zero).
type OutboxEmail struct {
	ID           uuid.UUID
	UserID       uuid.UUID
	SubscriberID *uuid.UUID
	// SubscriberActive is true while the subscriber is confirmed and subscribed.
	SubscriberActive bool
	TemplateKey      string
	Data             map[string]string
	Attempts         int
	Email            string
	DisplayName      string
	Suspended        bool
}

// ClaimDueEmail locks the oldest pending email that is due. The lock lasts
// until the transaction ends, and rows other workers hold are skipped. With
// only set, it considers just those recipients (tests use this so they never
// send someone else's mail).
func ClaimDueEmail(ctx context.Context, db DBTX, only []uuid.UUID) (OutboxEmail, error) {
	var (
		o    OutboxEmail
		data []byte
	)
	var userID *uuid.UUID
	err := db.QueryRow(ctx, `
		SELECT o.id, o.user_id, o.subscriber_id, o.template_key, o.data, o.attempts,
		       COALESCE(u.email, s.email), COALESCE(u.display_name, 'there'), u.suspended_at IS NOT NULL,
		       COALESCE(s.confirmed_at IS NOT NULL AND s.unsubscribed_at IS NULL, false)
		FROM email_outbox o
		LEFT JOIN users u ON u.id = o.user_id
		LEFT JOIN newsletter_subscribers s ON s.id = o.subscriber_id
		WHERE o.status = 'pending' AND o.send_after <= now()
		  AND (COALESCE(cardinality($1::uuid[]), 0) = 0 OR o.user_id = ANY($1) OR o.subscriber_id = ANY($1))
		ORDER BY o.send_after
		LIMIT 1
		FOR UPDATE OF o SKIP LOCKED`, only).
		Scan(&o.ID, &userID, &o.SubscriberID, &o.TemplateKey, &data, &o.Attempts, &o.Email, &o.DisplayName, &o.Suspended, &o.SubscriberActive)
	if err != nil {
		return o, translate(err)
	}
	if userID != nil {
		o.UserID = *userID
	}
	o.Data = map[string]string{}
	if err := json.Unmarshal(data, &o.Data); err != nil {
		return o, fmt.Errorf("outbox %s data: %w", o.ID, err)
	}
	return o, nil
}

// MarkEmailSent records a delivery.
func MarkEmailSent(ctx context.Context, db DBTX, id uuid.UUID) error {
	_, err := db.Exec(ctx, `
		UPDATE email_outbox SET status = 'sent', attempts = attempts + 1, last_error = '', sent_at = now() WHERE id = $1`, id)
	return err
}

// MarkEmailSkipped records that the email no longer needed to go out.
func MarkEmailSkipped(ctx context.Context, db DBTX, id uuid.UUID, reason string) error {
	_, err := db.Exec(ctx, `UPDATE email_outbox SET status = 'skipped', last_error = $2 WHERE id = $1`, id, reason)
	return err
}

// MarkEmailFailed records a failed attempt: it retries at retryAt, or gives up
// when retryAt is nil.
func MarkEmailFailed(ctx context.Context, db DBTX, id uuid.UUID, errText string, retryAt *time.Time) error {
	if retryAt == nil {
		_, err := db.Exec(ctx, `
			UPDATE email_outbox SET status = 'failed', attempts = attempts + 1, last_error = $2 WHERE id = $1`, id, errText)
		return err
	}
	_, err := db.Exec(ctx, `
		UPDATE email_outbox SET attempts = attempts + 1, last_error = $2, send_after = $3 WHERE id = $1`, id, errText, *retryAt)
	return err
}

// RecentDeliveries lists the newest outbox rows, optionally for one template.
func RecentDeliveries(ctx context.Context, db DBTX, templateKey string, limit int) ([]models.EmailDelivery, error) {
	rows, err := db.Query(ctx, `
		SELECT o.id, o.template_key, COALESCE(u.email, s.email), o.status, o.attempts, o.last_error, o.send_after, o.sent_at, o.created_at
		FROM email_outbox o
		LEFT JOIN users u ON u.id = o.user_id
		LEFT JOIN newsletter_subscribers s ON s.id = o.subscriber_id
		WHERE ($1 = '' OR o.template_key = $1)
		ORDER BY o.created_at DESC, o.id DESC
		LIMIT $2`, templateKey, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.EmailDelivery{}
	for rows.Next() {
		var d models.EmailDelivery
		if err := rows.Scan(&d.ID, &d.TemplateKey, &d.Recipient, &d.Status, &d.Attempts, &d.LastError,
			&d.SendAfter, &d.SentAt, &d.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// NewNotification is an in-app notification to store.
type NewNotification struct {
	UserID                  uuid.UUID
	Kind, Title, Body, Link string
}

// InsertNotification adds an entry to the user's notification centre.
func InsertNotification(ctx context.Context, db DBTX, n NewNotification) error {
	_, err := db.Exec(ctx, `
		INSERT INTO notifications (user_id, kind, title, body, link) VALUES ($1, $2, $3, $4, $5)`,
		n.UserID, n.Kind, n.Title, n.Body, n.Link)
	return err
}

// ListNotifications returns up to limit notifications, newest first, older
// than the cursor position when one is given.
func ListNotifications(ctx context.Context, db DBTX, userID uuid.UUID, before *time.Time, beforeID uuid.UUID, limit int) ([]models.Notification, error) {
	rows, err := db.Query(ctx, `
		SELECT id, kind, title, body, link, read_at, created_at
		FROM notifications
		WHERE user_id = $1 AND ($2::timestamptz IS NULL OR (created_at, id) < ($2, $3))
		ORDER BY created_at DESC, id DESC
		LIMIT $4`, userID, before, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Notification{}
	for rows.Next() {
		var n models.Notification
		if err := rows.Scan(&n.ID, &n.Kind, &n.Title, &n.Body, &n.Link, &n.ReadAt, &n.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// UnreadNotificationCount counts the user's unread notifications.
func UnreadNotificationCount(ctx context.Context, db DBTX, userID uuid.UUID) (int, error) {
	var n int
	err := db.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE user_id = $1 AND read_at IS NULL`, userID).Scan(&n)
	return n, err
}

// MarkNotificationsRead marks the given notifications (or all of them) read.
// Only the user's own rows are touched.
func MarkNotificationsRead(ctx context.Context, db DBTX, userID uuid.UUID, ids []uuid.UUID, all bool) error {
	_, err := db.Exec(ctx, `
		UPDATE notifications SET read_at = now()
		WHERE user_id = $1 AND read_at IS NULL AND ($2 OR id = ANY($3))`, userID, all, ids)
	return err
}

// DeleteOldNotifications removes notifications created before cutoff.
func DeleteOldNotifications(ctx context.Context, db DBTX, cutoff time.Time) (int64, error) {
	tag, err := db.Exec(ctx, `DELETE FROM notifications WHERE created_at < $1`, cutoff)
	return tag.RowsAffected(), err
}

// UnreadMessages summarises what a user hasn't read in a conversation.
type UnreadMessages struct {
	Count      int
	FirstBody  string
	SenderName string // masked too, while the NDA hides the seller
	ListingID  uuid.UUID
	Listing    string // as the recipient may see it: masked while the NDA hides it
}

// UnreadMessagesFor reads the unread messages from the other party. Count is
// zero when the user has read everything.
func UnreadMessagesFor(ctx context.Context, db DBTX, conversationID, userID uuid.UUID) (UnreadMessages, error) {
	var u UnreadMessages
	err := db.QueryRow(ctx, `
		SELECT c.listing_id, `+listingNameSQL("$2")+`,
		       (SELECT count(*) FROM conversation_messages m
		         WHERE m.conversation_id = c.id AND m.sender_id <> $2
		           AND m.created_at > CASE WHEN c.buyer_id = $2 THEN c.buyer_last_read_at ELSE c.seller_last_read_at END),
		       COALESCE((SELECT `+chatBodySQL("m")+` FROM conversation_messages m
		         WHERE m.conversation_id = c.id AND m.sender_id <> $2
		           AND m.created_at > CASE WHEN c.buyer_id = $2 THEN c.buyer_last_read_at ELSE c.seller_last_read_at END
		         ORDER BY m.created_at LIMIT 1), ''),
		       `+otherNameSQL("$2")+`
		FROM conversations c
		JOIN listings l ON l.id = c.listing_id
		JOIN products p ON p.id = l.product_id
		JOIN users o ON o.id = CASE WHEN c.buyer_id = $2 THEN c.seller_id ELSE c.buyer_id END
		WHERE c.id = $1 AND (c.buyer_id = $2 OR c.seller_id = $2)`, conversationID, userID).
		Scan(&u.ListingID, &u.Listing, &u.Count, &u.FirstBody, &u.SenderName)
	return u, translate(err)
}

// ConversationReadMark identifies one run of unread messages: the user's
// last-read time as text (it can be -infinity), which only changes when they
// read the thread.
func ConversationReadMark(ctx context.Context, db DBTX, conv ConversationRow, userID uuid.UUID) (string, error) {
	col := "seller_last_read_at"
	if userID == conv.BuyerID {
		col = "buyer_last_read_at"
	}
	var mark string
	err := db.QueryRow(ctx, `SELECT `+col+`::text FROM conversations WHERE id = $1`, conv.ID).Scan(&mark)
	return mark, translate(err)
}
