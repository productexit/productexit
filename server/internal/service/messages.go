package service

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// Message limits.
const (
	MaxMessageChars    = 4000
	MaxAttachments     = 5
	MaxAttachmentBytes = 10 << 20
	maxMessagesPerMin  = 20
	threadPageSize     = 200
)

var errConversationNotFound = apierr.NotFound("Conversation not found.")

// MessageService handles listing inquiries between buyers and sellers.
type MessageService struct {
	pool *pgxpool.Pool
}

// NewMessageService creates a MessageService.
func NewMessageService(pool *pgxpool.Pool) *MessageService { return &MessageService{pool: pool} }

// UploadedFile is a file the client sent with a message.
type UploadedFile struct {
	Filename string
	Data     []byte
}

// SentMessage says where a message landed.
type SentMessage struct {
	ConversationID uuid.UUID `json:"conversationId"`
	MessageID      uuid.UUID `json:"messageId"`
}

// Inquire sends the first (or next) message from a buyer to a listing's seller.
// A buyer has one thread per listing, so asking again continues it.
func (s *MessageService) Inquire(ctx context.Context, buyerID, listingID uuid.UUID, body string, files []UploadedFile) (SentMessage, error) {
	if err := requireVerifiedEmail(ctx, s.pool, buyerID); err != nil {
		return SentMessage{}, err
	}
	body, stored, err := prepareMessage(body, files)
	if err != nil {
		return SentMessage{}, err
	}
	var out SentMessage
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		listing, err := repos.GetListingForInquiry(ctx, tx, listingID)
		if errors.Is(err, repos.ErrNotFound) || (err == nil && listing.Status != models.ListingPublished && listing.Status != models.ListingUnderOffer) {
			return errListingNotFound
		}
		if err != nil {
			return err
		}
		if listing.SellerID == buyerID {
			return apierr.Forbidden("You can't message yourself about your own listing.")
		}
		if err := requireNotBlocked(ctx, tx, buyerID, listing.SellerID); err != nil {
			return err
		}
		if err := checkRate(ctx, tx, buyerID); err != nil {
			return err
		}
		convID, err := repos.GetOrCreateConversation(ctx, tx, listingID, buyerID, listing.SellerID)
		if err != nil {
			return err
		}
		conv := repos.ConversationRow{ID: convID, ListingID: listingID, BuyerID: buyerID, SellerID: listing.SellerID}
		msgID, err := repos.AddChatMessage(ctx, tx, conv, buyerID, body, stored)
		if err != nil {
			return err
		}
		out = SentMessage{ConversationID: convID, MessageID: msgID}
		return notifyMessage(ctx, tx, conv, buyerID, body)
	})
	return out, err
}

// Reply adds a message to a thread the caller is part of.
func (s *MessageService) Reply(ctx context.Context, userID, conversationID uuid.UUID, body string, files []UploadedFile) (SentMessage, error) {
	if err := requireVerifiedEmail(ctx, s.pool, userID); err != nil {
		return SentMessage{}, err
	}
	body, stored, err := prepareMessage(body, files)
	if err != nil {
		return SentMessage{}, err
	}
	var out SentMessage
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		conv, err := partyConversation(ctx, tx, conversationID, userID)
		if err != nil {
			return err
		}
		if err := requireNotBlocked(ctx, tx, conv.BuyerID, conv.SellerID); err != nil {
			return err
		}
		if err := checkRate(ctx, tx, userID); err != nil {
			return err
		}
		msgID, err := repos.AddChatMessage(ctx, tx, conv, userID, body, stored)
		if err != nil {
			return err
		}
		out = SentMessage{ConversationID: conversationID, MessageID: msgID}
		return notifyMessage(ctx, tx, conv, userID, body)
	})
	return out, err
}

// Conversations lists the user's inbox.
func (s *MessageService) Conversations(ctx context.Context, userID uuid.UUID) ([]models.ConversationSummary, error) {
	return repos.ConversationsForUser(ctx, s.pool, userID)
}

// UnreadCount is how many threads have something new for the user. It drives
// the notification badge.
func (s *MessageService) UnreadCount(ctx context.Context, userID uuid.UUID) (int, error) {
	return repos.UnreadConversationCount(ctx, s.pool, userID)
}

// Conversation loads a thread. Non-parties get a 404 so IDs reveal nothing.
func (s *MessageService) Conversation(ctx context.Context, userID, id uuid.UUID) (models.Conversation, error) {
	row, err := partyConversation(ctx, s.pool, id, userID)
	if err != nil {
		return models.Conversation{}, err
	}
	sum, err := repos.ConversationSummaryFor(ctx, s.pool, id, userID)
	if err != nil {
		return models.Conversation{}, err
	}
	msgs, err := repos.ChatMessages(ctx, s.pool, id, userID, threadPageSize)
	if err != nil {
		return models.Conversation{}, err
	}
	other := row.SellerID // sum.Other.ID isn't the account's while the NDA hides the seller
	if userID == row.SellerID {
		other = row.BuyerID
	}
	blockedByMe, err := repos.HasBlocked(ctx, s.pool, userID, other)
	if err != nil {
		return models.Conversation{}, err
	}
	conv := models.Conversation{ConversationSummary: sum, Messages: msgs, BlockedByMe: blockedByMe}
	if sum.Role == "seller" {
		cards, err := repos.BuyerSummaries(ctx, s.pool, []uuid.UUID{sum.Other.ID})
		if err != nil {
			return models.Conversation{}, err
		}
		card := cards[sum.Other.ID]
		conv.Buyer = &card
	}
	return conv, nil
}

// MarkRead clears the user's unread count on a thread.
func (s *MessageService) MarkRead(ctx context.Context, userID, id uuid.UUID) error {
	conv, err := partyConversation(ctx, s.pool, id, userID)
	if err != nil {
		return err
	}
	// With the thread's bell notifications, in one transaction.
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return repos.MarkConversationRead(ctx, tx, conv, userID) })
}

// SetLike likes or unlikes someone else's message.
func (s *MessageService) SetLike(ctx context.Context, userID, messageID uuid.UUID, liked bool) error {
	if err := s.otherPartyMessage(ctx, userID, messageID, "like"); err != nil {
		return err
	}
	return repos.SetMessageLike(ctx, s.pool, messageID, userID, liked)
}

// Report flags someone else's message for review.
func (s *MessageService) Report(ctx context.Context, userID, messageID uuid.UUID, reason, details string) error {
	if !models.ValidReportReason(reason) {
		return apierr.Validation("Choose a reason for the report.")
	}
	details = strings.TrimSpace(details)
	if err := checkLen("Details", details, 0, 500); err != nil {
		return err
	}
	if err := s.otherPartyMessage(ctx, userID, messageID, "report"); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := repos.ReportMessage(ctx, tx, messageID, userID, reason, details); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, userID, "message.reported", "conversation_message", messageID,
			map[string]any{"reason": reason})
	})
}

// Attachment returns a file to a party of its conversation.
func (s *MessageService) Attachment(ctx context.Context, userID, id uuid.UUID) (repos.AttachmentFile, error) {
	f, err := repos.GetAttachment(ctx, s.pool, id, userID)
	if errors.Is(err, repos.ErrNotFound) {
		return f, apierr.NotFound("File not found.")
	}
	return f, err
}

// otherPartyMessage checks the message is in the user's thread and isn't theirs.
func (s *MessageService) otherPartyMessage(ctx context.Context, userID, messageID uuid.UUID, verb string) error {
	conv, sender, err := repos.ChatMessageConversation(ctx, s.pool, messageID)
	if errors.Is(err, repos.ErrNotFound) || (err == nil && conv.BuyerID != userID && conv.SellerID != userID) {
		return apierr.NotFound("Message not found.")
	}
	if err != nil {
		return err
	}
	if sender == userID {
		return apierr.Forbidden("You can't " + verb + " your own message.")
	}
	return nil
}

func partyConversation(ctx context.Context, db repos.DBTX, id, userID uuid.UUID) (repos.ConversationRow, error) {
	conv, err := repos.GetConversationRow(ctx, db, id)
	if errors.Is(err, repos.ErrNotFound) || (err == nil && conv.BuyerID != userID && conv.SellerID != userID) {
		return conv, errConversationNotFound
	}
	return conv, err
}

func checkRate(ctx context.Context, db repos.DBTX, userID uuid.UUID) error {
	n, err := repos.CountRecentMessages(ctx, db, userID, time.Now().Add(-time.Minute))
	if err != nil {
		return err
	}
	if n >= maxMessagesPerMin {
		return apierr.New(http.StatusTooManyRequests, "RATE_LIMITED", "You're sending messages too quickly. Try again in a minute.")
	}
	return nil
}

// prepareMessage validates the text and files. Content types come from the
// bytes, never from what the client claims.
func prepareMessage(body string, files []UploadedFile) (string, []repos.NewAttachment, error) {
	body = strings.TrimSpace(body)
	if body == "" && len(files) == 0 {
		return "", nil, apierr.Validation("Write a message or attach a file.")
	}
	if utf8.RuneCountInString(body) > MaxMessageChars {
		return "", nil, apierr.Validation("Message must be 4,000 characters or fewer.")
	}
	if err := requireCleanText(body); err != nil {
		return "", nil, err
	}
	if len(files) > MaxAttachments {
		return "", nil, apierr.Validation("Attach at most 5 files per message.")
	}
	stored := make([]repos.NewAttachment, 0, len(files))
	for _, f := range files {
		if len(f.Data) == 0 {
			return "", nil, apierr.Validation("\"" + cleanFilename(f.Filename) + "\" is empty.")
		}
		if len(f.Data) > MaxAttachmentBytes {
			return "", nil, apierr.Validation("\"" + cleanFilename(f.Filename) + "\" is larger than 10 MB.")
		}
		ct, _, _ := strings.Cut(http.DetectContentType(f.Data), ";")
		stored = append(stored, repos.NewAttachment{Filename: cleanFilename(f.Filename), ContentType: ct, Data: f.Data})
	}
	return body, stored, nil
}

// cleanFilename keeps only the base name, without control characters.
func cleanFilename(name string) string {
	name = strings.ReplaceAll(name, `\`, "/")
	name = filepath.Base(name)
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '"' {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == "/" {
		name = "file"
	}
	if r := []rune(name); len(r) > 200 {
		name = string(r[:200])
	}
	return name
}

// notifyMessage tells the other side of a conversation about a new message.
// The bell entry is immediate. The email waits ten minutes and is skipped if
// they read the thread first; one email covers every message until they do,
// because its dedupe key is the recipient's last-read mark.
func notifyMessage(ctx context.Context, tx repos.DBTX, conv repos.ConversationRow, senderID uuid.UUID, body string) error {
	recipient := conv.SellerID
	if senderID == conv.SellerID {
		recipient = conv.BuyerID
	}
	// The thread as the recipient sees it, so a seller their NDA hides isn't named.
	thread, err := repos.ConversationSummaryFor(ctx, tx, conv.ID, recipient)
	if err != nil {
		return err
	}
	mark, err := repos.ConversationReadMark(ctx, tx, conv, recipient)
	if err != nil {
		return err
	}
	preview := plainPreview(body, 140)
	if preview == "" {
		preview = "Sent an attachment."
	}
	return enqueue(ctx, tx, notice{
		userID: recipient, key: emailtpl.NewMessage, dedupe: conv.ID.String() + ":" + recipient.String() + ":" + mark,
		path: "/messages/" + conv.ID.String(), title: "New message from " + thread.Other.DisplayName, body: preview,
		data:      map[string]string{"ConversationID": conv.ID.String()},
		sendAfter: time.Now().Add(messageEmailDelay),
	})
}
