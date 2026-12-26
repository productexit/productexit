package repos

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// ConversationRow is a conversation with the parties needed to authorize access.
type ConversationRow struct {
	ID        uuid.UUID
	ListingID uuid.UUID
	BuyerID   uuid.UUID
	SellerID  uuid.UUID
}

// ListingForInquiry is the listing state an inquiry depends on.
type ListingForInquiry struct {
	ID       uuid.UUID
	SellerID uuid.UUID
	Status   string
}

// GetListingForInquiry loads a listing's seller and status.
func GetListingForInquiry(ctx context.Context, db DBTX, id uuid.UUID) (ListingForInquiry, error) {
	var l ListingForInquiry
	err := db.QueryRow(ctx, `
		SELECT l.id, p.owner_id, l.status FROM listings l JOIN products p ON p.id = l.product_id
		WHERE l.id = $1`, id).Scan(&l.ID, &l.SellerID, &l.Status)
	return l, translate(err)
}

// GetOrCreateConversation returns the buyer's thread on a listing, creating it if needed.
func GetOrCreateConversation(ctx context.Context, db DBTX, listingID, buyerID, sellerID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `
		INSERT INTO conversations (listing_id, buyer_id, seller_id) VALUES ($1, $2, $3)
		ON CONFLICT (listing_id, buyer_id) DO UPDATE SET listing_id = EXCLUDED.listing_id
		RETURNING id`, listingID, buyerID, sellerID).Scan(&id)
	return id, translate(err)
}

// GetConversationRow loads a conversation's parties.
func GetConversationRow(ctx context.Context, db DBTX, id uuid.UUID) (ConversationRow, error) {
	var c ConversationRow
	err := db.QueryRow(ctx,
		`SELECT id, listing_id, buyer_id, seller_id FROM conversations WHERE id = $1`, id).
		Scan(&c.ID, &c.ListingID, &c.BuyerID, &c.SellerID)
	return c, translate(err)
}

// CountRecentMessages counts the sender's messages since t, for rate limiting.
func CountRecentMessages(ctx context.Context, db DBTX, senderID uuid.UUID, since time.Time) (int, error) {
	var n int
	err := db.QueryRow(ctx,
		`SELECT count(*) FROM conversation_messages WHERE sender_id = $1 AND created_at > $2`, senderID, since).Scan(&n)
	return n, err
}

// NewAttachment is a file to store with a message.
type NewAttachment struct {
	Filename    string
	ContentType string
	Data        []byte
}

// AddChatMessage inserts a message with its files and bumps the thread. The
// sender has read their own message.
func AddChatMessage(ctx context.Context, db DBTX, conv ConversationRow, senderID uuid.UUID, body string, files []NewAttachment) (uuid.UUID, error) {
	var id uuid.UUID
	if err := db.QueryRow(ctx, `
		INSERT INTO conversation_messages (conversation_id, sender_id, body) VALUES ($1, $2, $3) RETURNING id`,
		conv.ID, senderID, body).Scan(&id); err != nil {
		return uuid.Nil, err
	}
	for _, f := range files {
		if _, err := db.Exec(ctx, `
			INSERT INTO message_attachments (message_id, filename, content_type, size_bytes, data)
			VALUES ($1, $2, $3, $4, $5)`, id, f.Filename, f.ContentType, len(f.Data), f.Data); err != nil {
			return uuid.Nil, err
		}
	}
	col := "seller_last_read_at"
	if senderID == conv.BuyerID {
		col = "buyer_last_read_at"
	}
	if _, err := db.Exec(ctx,
		`UPDATE conversations SET last_message_at = now(), `+col+` = now() WHERE id = $1`, conv.ID); err != nil {
		return uuid.Nil, err
	}
	return id, readConversationNotifications(ctx, db, conv.ID, senderID)
}

// MarkConversationRead records that the viewer has seen the thread.
func MarkConversationRead(ctx context.Context, db DBTX, conv ConversationRow, userID uuid.UUID) error {
	col := "seller_last_read_at"
	if userID == conv.BuyerID {
		col = "buyer_last_read_at"
	}
	if _, err := db.Exec(ctx, `UPDATE conversations SET `+col+` = now() WHERE id = $1`, conv.ID); err != nil {
		return err
	}
	return readConversationNotifications(ctx, db, conv.ID, userID)
}

// readConversationNotifications marks the user's bell notifications about the
// thread read, whenever their read mark on it moves: a message is counted once
// (as an unread conversation) and goes from the bell when the thread is read.
func readConversationNotifications(ctx context.Context, db DBTX, conversationID, userID uuid.UUID) error {
	_, err := db.Exec(ctx, `
		UPDATE notifications SET read_at = now()
		WHERE user_id = $1 AND read_at IS NULL AND link = '/messages/' || $2::text`, userID, conversationID)
	return err
}

// otherHiddenSQL is true when the other side of conversation c is a seller whose
// NDA still hides who they are from the user in placeholder viewer.
func otherHiddenSQL(viewer string) string {
	return `(c.buyer_id = ` + viewer + ` AND ` + sellerHiddenSQL(viewer) + `)`
}

// otherNameSQL is the name of o, the other side of conversation c, as the user
// in placeholder viewer may see it.
func otherNameSQL(viewer string) string {
	return `(CASE WHEN ` + otherHiddenSQL(viewer) + ` THEN '` + models.ConfidentialSeller + `' ELSE o.display_name END)`
}

// senderIDSQL is who sent message m of conversation c, for the user in
// placeholder viewer: the listing's id stands in for a hidden seller's.
func senderIDSQL(viewer string) string {
	return `(CASE WHEN m.sender_id = c.seller_id AND ` + otherHiddenSQL(viewer) + ` THEN c.listing_id ELSE m.sender_id END)`
}

// $1 is the viewer. The listing's name stays confidential until its NDA lets them see it.
var summarySelect = `
	SELECT c.id, c.listing_id, ` + listingNameSQL("$1") + `,
	       CASE WHEN c.buyer_id = $1 THEN 'buyer' ELSE 'seller' END,
	       CASE WHEN ` + otherHiddenSQL("$1") + ` THEN c.listing_id ELSE o.id END, ` + otherNameSQL("$1") + `,
	       CASE WHEN ` + otherHiddenSQL("$1") + ` THEN '' ELSE o.avatar_file END, o.updated_at,
	       COALESCE((SELECT ` + chatBodySQL("m") + ` FROM conversation_messages m WHERE m.conversation_id = c.id
	                 ORDER BY m.created_at DESC LIMIT 1), ''),
	       c.last_message_at,
	       (SELECT count(*) FROM conversation_messages m
	         WHERE m.conversation_id = c.id AND m.sender_id <> $1
	           AND m.created_at > CASE WHEN c.buyer_id = $1 THEN c.buyer_last_read_at ELSE c.seller_last_read_at END)
	FROM conversations c
	JOIN listings l ON l.id = c.listing_id
	JOIN products p ON p.id = l.product_id
	JOIN users o ON o.id = CASE WHEN c.buyer_id = $1 THEN c.seller_id ELSE c.buyer_id END`

type scanner interface{ Scan(...any) error }

func scanSummary(row scanner) (models.ConversationSummary, error) {
	var s models.ConversationSummary
	var avatarFile string
	var updated time.Time
	err := row.Scan(&s.ID, &s.ListingID, &s.ListingName, &s.Role,
		&s.Other.ID, &s.Other.DisplayName, &avatarFile, &updated,
		&s.LastMessage, &s.LastMessageAt, &s.UnreadCount)
	s.Other.AvatarURL = models.AvatarURL(s.Other.ID, avatarFile, updated)
	return s, err
}

// ConversationsForUser lists the user's threads, newest activity first.
func ConversationsForUser(ctx context.Context, db DBTX, userID uuid.UUID) ([]models.ConversationSummary, error) {
	rows, err := db.Query(ctx, summarySelect+`
		WHERE c.buyer_id = $1 OR c.seller_id = $1 ORDER BY c.last_message_at DESC LIMIT 200`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.ConversationSummary{}
	for rows.Next() {
		s, err := scanSummary(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// ConversationSummaryFor loads one thread from the viewer's side.
func ConversationSummaryFor(ctx context.Context, db DBTX, id, userID uuid.UUID) (models.ConversationSummary, error) {
	s, err := scanSummary(db.QueryRow(ctx, summarySelect+` WHERE c.id = $2`, userID, id))
	return s, translate(err)
}

// UnreadConversationCount counts threads with something the user hasn't read.
func UnreadConversationCount(ctx context.Context, db DBTX, userID uuid.UUID) (int, error) {
	var n int
	err := db.QueryRow(ctx, `
		SELECT count(*) FROM conversations c
		WHERE (c.buyer_id = $1 OR c.seller_id = $1) AND EXISTS (
		    SELECT 1 FROM conversation_messages m
		    WHERE m.conversation_id = c.id AND m.sender_id <> $1
		      AND m.created_at > CASE WHEN c.buyer_id = $1 THEN c.buyer_last_read_at ELSE c.seller_last_read_at END)`,
		userID).Scan(&n)
	return n, err
}

// ChatMessages loads the latest messages of a thread, oldest first, with the
// viewer's like and report state.
func ChatMessages(ctx context.Context, db DBTX, conversationID, viewerID uuid.UUID, limit int) ([]models.ChatMessage, error) {
	rows, err := db.Query(ctx, `
		SELECT * FROM (
		  SELECT m.id, `+senderIDSQL("$2")+`, `+chatBodySQL("m")+`, m.created_at,
		         (SELECT count(*) FROM message_likes ml WHERE ml.message_id = m.id),
		         EXISTS (SELECT 1 FROM message_likes ml WHERE ml.message_id = m.id AND ml.user_id = $2),
		         EXISTS (SELECT 1 FROM message_reports r WHERE r.message_id = m.id AND r.reporter_id = $2),
		         m.removed_at IS NOT NULL
		  FROM conversation_messages m
		  JOIN conversations c ON c.id = m.conversation_id
		  JOIN listings l ON l.id = c.listing_id
		  JOIN products p ON p.id = l.product_id
		  WHERE m.conversation_id = $1
		  ORDER BY m.created_at DESC LIMIT $3) t
		ORDER BY created_at`, conversationID, viewerID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.ChatMessage{}
	index := map[uuid.UUID]int{}
	for rows.Next() {
		var m models.ChatMessage
		if err := rows.Scan(&m.ID, &m.SenderID, &m.Body, &m.CreatedAt, &m.LikeCount, &m.LikedByMe, &m.ReportedByMe, &m.Removed); err != nil {
			return nil, err
		}
		m.Attachments = []models.Attachment{}
		index[m.ID] = len(out)
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	ids := make([]uuid.UUID, 0, len(out))
	for _, m := range out {
		ids = append(ids, m.ID)
	}
	arows, err := db.Query(ctx, `
		SELECT id, message_id, filename, content_type, size_bytes
		FROM message_attachments a WHERE message_id = ANY($1)
		  AND NOT EXISTS (SELECT 1 FROM conversation_messages rm WHERE rm.id = a.message_id AND rm.removed_at IS NOT NULL)
		ORDER BY created_at, filename`, ids)
	if err != nil {
		return nil, err
	}
	defer arows.Close()
	for arows.Next() {
		var a models.Attachment
		var msgID uuid.UUID
		if err := arows.Scan(&a.ID, &msgID, &a.Filename, &a.ContentType, &a.SizeBytes); err != nil {
			return nil, err
		}
		a.Previewable = models.PreviewableType(a.ContentType)
		i := index[msgID]
		out[i].Attachments = append(out[i].Attachments, a)
	}
	return out, arows.Err()
}

// ChatMessageConversation finds the thread a message belongs to.
func ChatMessageConversation(ctx context.Context, db DBTX, messageID uuid.UUID) (ConversationRow, uuid.UUID, error) {
	var c ConversationRow
	var sender uuid.UUID
	err := db.QueryRow(ctx, `
		SELECT c.id, c.listing_id, c.buyer_id, c.seller_id, m.sender_id
		FROM conversation_messages m JOIN conversations c ON c.id = m.conversation_id
		WHERE m.id = $1`, messageID).Scan(&c.ID, &c.ListingID, &c.BuyerID, &c.SellerID, &sender)
	return c, sender, translate(err)
}

// SetMessageLike adds or removes the user's like.
func SetMessageLike(ctx context.Context, db DBTX, messageID, userID uuid.UUID, liked bool) error {
	if liked {
		_, err := db.Exec(ctx,
			`INSERT INTO message_likes (message_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, messageID, userID)
		return err
	}
	_, err := db.Exec(ctx, `DELETE FROM message_likes WHERE message_id = $1 AND user_id = $2`, messageID, userID)
	return err
}

// ReportMessage files a report. A second report by the same user is a no-op.
func ReportMessage(ctx context.Context, db DBTX, messageID, reporterID uuid.UUID, reason, details string) error {
	_, err := db.Exec(ctx, `
		INSERT INTO message_reports (message_id, reporter_id, reason, details) VALUES ($1, $2, $3, $4)
		ON CONFLICT DO NOTHING`, messageID, reporterID, reason, details)
	return err
}

// AttachmentFile is a stored file with its bytes.
type AttachmentFile struct {
	Filename    string
	ContentType string
	Data        []byte
}

// GetAttachment loads a file if the user is a party to its conversation and
// staff haven't removed the message it came with.
func GetAttachment(ctx context.Context, db DBTX, id, userID uuid.UUID) (AttachmentFile, error) {
	var f AttachmentFile
	err := db.QueryRow(ctx, `
		SELECT a.filename, a.content_type, a.data
		FROM message_attachments a
		JOIN conversation_messages m ON m.id = a.message_id
		JOIN conversations c ON c.id = m.conversation_id
		WHERE a.id = $1 AND m.removed_at IS NULL AND (c.buyer_id = $2 OR c.seller_id = $2)`, id, userID).
		Scan(&f.Filename, &f.ContentType, &f.Data)
	return f, translate(err)
}

// removedBody replaces a message's text once staff have removed it.
const removedBody = "Removed by Product Exit"

// chatBodySQL is a message's body as its parties may read it: the original,
// or a notice once staff removed it. alias is the conversation_messages alias.
func chatBodySQL(alias string) string {
	return "CASE WHEN " + alias + ".removed_at IS NOT NULL THEN '" + removedBody + "' ELSE " + alias + ".body END"
}
