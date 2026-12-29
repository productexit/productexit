package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/mailer"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/safego"
	"github.com/productexit/productexit/server/internal/storage"
)

// Delivery limits.
const (
	maxEmailAttempts      = 6
	emailRetryBase        = time.Minute // doubles after each failure: 1, 2, 4, 8, 16 minutes
	sendBatchLimit        = 100
	messageEmailDelay     = 10 * time.Minute
	notificationRetention = 90 * 24 * time.Hour
	notificationPageSize  = 20
	maxNotificationPage   = 50
	previewChars          = 300
	// attachNDAKey is the outbox data key that names an NDA PDF to attach.
	attachNDAKey = "AttachNDADocument"
)

// NotificationService sends the outbox and serves the notification centre.
type NotificationService struct {
	documents storage.Store // executed copies attached to emails
	pool      *pgxpool.Pool
	logger    *slog.Logger
	mailer    *mailer.Mailer
	webOrigin string
	secret    []byte
}

// NewNotificationService creates the sender. secret signs unsubscribe links;
// webOrigin is the public site address used in every link.
func NewNotificationService(pool *pgxpool.Pool, logger *slog.Logger, m *mailer.Mailer, webOrigin, secret string) *NotificationService {
	if logger == nil {
		logger = slog.Default()
	}
	return &NotificationService{
		pool: pool, logger: logger, mailer: m, webOrigin: strings.TrimRight(webOrigin, "/"), secret: []byte(secret),
	}
}

// WithDocuments gives the sender the storage that executed copies are attached from.
func (s *NotificationService) WithDocuments(blobs storage.Store) *NotificationService {
	s.documents = blobs
	return s
}

// attachExecutedCopy loads the recipient's own copy of the document the email
// is about, at send time. The copy is looked up by the recipient, so an email
// can only ever carry that person's file.
func (s *NotificationService) attachExecutedCopy(ctx context.Context, tx repos.DBTX, userID, documentID uuid.UUID, data map[string]string) ([]mailer.Attachment, error) {
	c, err := repos.GetExecutedCopy(ctx, tx, documentID, userID)
	if err != nil {
		return nil, err
	}
	if c.SizeBytes > maxEmailedCopy {
		data["CopyNote"] = "The signed PDF is too large to attach, so download it with the link below."
		return nil, nil
	}
	if s.documents == nil {
		return nil, errors.New("no document storage is set")
	}
	file, err := readExecutedCopy(ctx, s.documents, c)
	if err != nil {
		return nil, err
	}
	data["CopyNote"] = "The signed PDF is attached to this email."
	return []mailer.Attachment{{Filename: file.Filename, ContentType: file.ContentType, Data: file.Data}}, nil
}

// RunSender delivers due emails and prunes old notifications until ctx is
// cancelled. It runs in every API instance: SKIP LOCKED keeps two instances
// from sending the same row.
func (s *NotificationService) RunSender(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	var lastPrune time.Time
	loop := metrics.NewLoop("email_sender", interval)
	for {
		loop.Run(ctx, func(ctx context.Context) {
			safego.Run(ctx, "email sender", func() {
				if n, err := s.SendDue(ctx); err != nil && ctx.Err() == nil {
					metrics.Fail(ctx, err)
					s.logger.ErrorContext(ctx, "send notification emails", "err", err)
				} else if n > 0 {
					s.logger.InfoContext(ctx, "sent notification emails", "count", n)
				}
			})
			safego.Run(ctx, "notification pruning", func() {
				if time.Since(lastPrune) > time.Hour {
					if n, err := repos.DeleteOldNotifications(ctx, s.pool, time.Now().Add(-notificationRetention)); err != nil {
						metrics.Fail(ctx, err)
						s.logger.ErrorContext(ctx, "prune notifications", "err", err)
					} else {
						lastPrune = time.Now()
						if n > 0 {
							s.logger.InfoContext(ctx, "pruned notifications", "count", n)
						}
					}
				}
			})
		})
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// SendDue sends every email that is due and returns how many went out. With
// no SMTP settings it leaves the queue alone, so mail sends once email is set
// up instead of burning its retries.
func (s *NotificationService) SendDue(ctx context.Context) (int, error) {
	return s.sendDueTo(ctx, nil)
}

// sendDueTo is SendDue limited to some recipients (all of them when empty).
func (s *NotificationService) sendDueTo(ctx context.Context, only []uuid.UUID) (int, error) {
	if s.mailer == nil || !s.mailer.Configured() {
		return 0, nil
	}
	sent := 0
	for i := 0; i < sendBatchLimit && ctx.Err() == nil; i++ {
		ok, delivered, err := s.sendNext(ctx, only)
		if err != nil {
			return sent, err
		}
		if !ok {
			break // nothing due
		}
		if delivered {
			sent++
		}
	}
	return sent, ctx.Err()
}

// sendNext claims one due row, delivers it and records the outcome in one
// transaction. The row lock is held while sending, so no other worker can pick
// it up; a crash before the commit leaves it pending to be tried again.
func (s *NotificationService) sendNext(ctx context.Context, only []uuid.UUID) (claimed, delivered bool, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		row, err := repos.ClaimDueEmail(ctx, tx, only)
		if errors.Is(err, repos.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		claimed = true
		delivered, err = s.deliverSafely(ctx, tx, row)
		return err
	})
	return claimed, delivered, err
}

// deliverSafely runs deliver in a savepoint. A row that panics is rolled back
// and retried or given up on like any failed send, so it can't hold up the queue.
func (s *NotificationService) deliverSafely(ctx context.Context, tx pgx.Tx, row repos.OutboxEmail) (delivered bool, err error) {
	failure := safego.Call(ctx, "send email "+row.TemplateKey, func() error {
		return pgx.BeginFunc(ctx, tx, func(sp pgx.Tx) error {
			delivered, err = s.deliver(ctx, sp, row)
			return err
		})
	})
	if failure == nil || err != nil { // otherwise deliver panicked
		return delivered, failure
	}
	return s.failEmail(ctx, tx, row, failure)
}

// failEmail schedules a retry, or gives up after the last attempt.
func (s *NotificationService) failEmail(ctx context.Context, tx pgx.Tx, row repos.OutboxEmail, err error) (bool, error) {
	msg := truncate(err.Error(), 500)
	var retryAt *time.Time
	if row.Attempts+1 < maxEmailAttempts {
		at := time.Now().Add(emailRetryBase << row.Attempts)
		retryAt = &at
		metrics.EmailFailed(metrics.EmailRetry)
	} else {
		metrics.EmailFailed(metrics.EmailGaveUp)
		metrics.Fail(ctx, fmt.Errorf("giving up on email %s: %w", row.TemplateKey, err))
		s.logger.ErrorContext(ctx, "giving up on email", "template", row.TemplateKey, "outbox_id", row.ID, "err", err)
	}
	return false, repos.MarkEmailFailed(ctx, tx, row.ID, msg, retryAt)
}

func (s *NotificationService) deliver(ctx context.Context, tx pgx.Tx, row repos.OutboxEmail) (bool, error) {
	skip := func(reason string) (bool, error) { return false, repos.MarkEmailSkipped(ctx, tx, row.ID, reason) }
	fail := func(err error) (bool, error) { return s.failEmail(ctx, tx, row, err) }

	def, ok := emailtpl.Lookup(row.TemplateKey)
	if !ok {
		return fail(fmt.Errorf("unknown email template %q", row.TemplateKey))
	}
	if row.Suspended {
		return skip("The account is suspended.")
	}
	// Hard bounces and spam complaints suppress the address. Every outbox email
	// stops, including ones marked always. Password reset, address confirmation
	// and suspension notices are sent directly and are not in this queue.
	if on, err := repos.AddressSuppressed(ctx, tx, row.Email); err != nil {
		return false, err
	} else if on {
		return skip(emailSuppressedSkip)
	}
	// The preference may have changed while the email waited (a message is held
	// for ten minutes, and an unsubscribe link works at any time).
	if row.SubscriberID != nil {
		if !row.SubscriberActive {
			return skip("The address is no longer subscribed.")
		}
	} else if !def.Always && def.Category != "" {
		want, err := repos.UserWantsEmail(ctx, tx, row.UserID, def.Category)
		if err != nil {
			return false, err
		}
		if !want {
			return skip("The recipient turned this category off.")
		}
	}

	data := maps.Clone(row.Data)
	data["Name"] = row.DisplayName
	data["URL"] = s.webOrigin + data["Path"]
	if row.TemplateKey == emailtpl.NewMessage {
		reason, err := s.fillMessage(ctx, tx, row, data)
		if err != nil {
			return false, err
		}
		if reason != "" {
			return skip(reason)
		}
	}
	var files []mailer.Attachment
	if id, err := uuid.Parse(data[attachNDAKey]); err == nil {
		doc, err := repos.GetNDADocument(ctx, tx, id)
		if err != nil {
			return fail(fmt.Errorf("load the NDA attachment: %w", err))
		}
		files = append(files, mailer.Attachment{Filename: doc.Filename, ContentType: doc.ContentType, Data: doc.Data})
	}
	if id, err := uuid.Parse(data[attachExecutedKey]); err == nil {
		copies, err := s.attachExecutedCopy(ctx, tx, row.UserID, id, data)
		if err != nil {
			return fail(fmt.Errorf("load the signed copy: %w", err))
		}
		files = append(files, copies...)
	}

	subject, body, err := renderEmail(ctx, tx, row.TemplateKey, data)
	if err != nil {
		return fail(fmt.Errorf("render: %w", err))
	}
	footer, headers := s.footer(def, row.UserID)
	if row.SubscriberID != nil {
		footer, headers = s.subscriberFooter(*row.SubscriberID)
	}
	err = s.mailer.SendMessage(ctx, mailer.Message{
		To: row.Email, Subject: subject, Body: strings.TrimRight(body, "\n") + "\n" + footer, Files: files, Headers: headers,
		HTML: emailtpl.HTML(subject, body, footer, data["URL"]),
	})
	switch {
	case errors.Is(err, mailer.ErrNotConfigured):
		return false, err // settings were cleared mid-batch: roll back and leave it pending
	case err != nil:
		return fail(err)
	}
	return true, repos.MarkEmailSent(ctx, tx, row.ID)
}

// sendTest emails a user one template with data, laid out as the real one is
// (footer, HTML part, unsubscribe headers) and marked [Test]. It is sent at
// once, not through the outbox, so a mail server problem comes back to the caller.
func (s *NotificationService) sendTest(ctx context.Context, userID uuid.UUID, key string, data map[string]string) (string, error) {
	def, ok := emailtpl.Lookup(key)
	if !ok {
		return "", fmt.Errorf("unknown email template %q", key)
	}
	if s.mailer == nil || !s.mailer.Configured() {
		return "", apierr.Unavailable(emailFailureMessage(mailer.ErrNotConfigured))
	}
	u, err := repos.GetUserByID(ctx, s.pool, userID)
	if err != nil {
		return "", err
	}
	if skip, err := skipSuppressed(ctx, s.pool, u.Email, ""); err != nil {
		return "", err
	} else if skip {
		return "", apierr.Unavailable(emailFailureMessage(ErrSuppressedAddress))
	}
	data = maps.Clone(data)
	data["Name"], data["URL"] = u.DisplayName, s.webOrigin+data["Path"]
	subject, body, err := renderEmail(ctx, s.pool, key, data)
	if err != nil {
		return "", fmt.Errorf("render: %w", err)
	}
	subject = "[Test] " + subject
	footer, headers := s.footer(def, u.ID)
	if err := s.mailer.SendMessage(ctx, mailer.Message{
		To: u.Email, Subject: subject, Body: strings.TrimRight(body, "\n") + "\n" + footer, Headers: headers,
		HTML: emailtpl.HTML(subject, body, footer, data["URL"]),
	}); err != nil {
		s.logger.WarnContext(ctx, "test email failed", "template", key, "err", err)
		return "", apierr.Unavailable(emailFailureMessage(err))
	}
	return u.Email, nil
}

// fillMessage adds what a new_message email shows, read at send time so it
// reflects what is still unread. It returns a reason to skip when the
// recipient has caught up, or when either person blocked the other while the
// email waited.
func (s *NotificationService) fillMessage(ctx context.Context, tx repos.DBTX, row repos.OutboxEmail, data map[string]string) (string, error) {
	convID, err := uuid.Parse(data["ConversationID"])
	if err != nil {
		return "The conversation is unknown.", nil
	}
	u, err := repos.UnreadMessagesFor(ctx, tx, convID, row.UserID)
	if errors.Is(err, repos.ErrNotFound) {
		return "The conversation is gone.", nil
	}
	if err != nil {
		return "", err
	}
	if u.Count == 0 {
		return "The recipient already read the conversation.", nil
	}
	conv, err := repos.GetConversationRow(ctx, tx, convID)
	if err != nil {
		return "", err
	}
	blocked, err := repos.Blocked(ctx, tx, conv.BuyerID, conv.SellerID)
	if err != nil {
		return "", err
	}
	if blocked {
		return "One of the two people has blocked the other.", nil
	}
	preview := plainPreview(u.FirstBody, previewChars)
	if preview == "" {
		preview = "(attachment)"
	}
	data["Sender"], data["Listing"], data["Preview"], data["Count"] = u.SenderName, u.Listing, preview, strconv.Itoa(u.Count)
	return "", nil
}

// footer is appended to every email: a link to the settings page and, for an
// email that respects a preference, a one-click unsubscribe for its category.
func (s *NotificationService) footer(def emailtpl.Def, userID uuid.UUID) (string, map[string]string) {
	manage := s.webOrigin + "/studio/settings"
	if def.Always || def.Category == "" {
		return "\n--\nThis email is about activity that needs your attention, so it is always sent.\n" +
			"Manage your other emails: " + manage + "\n", nil
	}
	unsub := s.UnsubscribeURL(userID, def.Category)
	return "\n--\nUnsubscribe from " + emailtpl.CategoryLabel(def.Category) + " emails: " + unsub + "\n" +
		"Manage your emails: " + manage + "\n", oneClickHeaders(unsub)
}

// subscriberFooter is the footer for a newsletter subscriber, who has no
// settings page: only the one-click unsubscribe.
func (s *NotificationService) subscriberFooter(subscriberID uuid.UUID) (string, map[string]string) {
	unsub := s.UnsubscribeURL(subscriberID, emailtpl.CategoryNewsletter)
	return "\n--\nYou asked for this weekly email. Unsubscribe: " + unsub + "\n", oneClickHeaders(unsub)
}

func oneClickHeaders(unsub string) map[string]string {
	return map[string]string{
		"List-Unsubscribe":      "<" + unsub + ">",
		"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
	}
}

// UnsubscribeURL is the confirmation link for one category and one person,
// without signing in. Opening it does not change preferences; the POST from
// that page, or a mail client's one-click POST, does. It never expires, so
// it keeps working in old emails.
func (s *NotificationService) UnsubscribeURL(userID uuid.UUID, category string) string {
	return s.webOrigin + "/api/v1/email/unsubscribe?token=" + s.unsubscribeToken(userID, category)
}

func (s *NotificationService) sign(payload string) []byte {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte("productexit/email-unsubscribe\n" + payload))
	return mac.Sum(nil)
}

func (s *NotificationService) unsubscribeToken(userID uuid.UUID, category string) string {
	payload := userID.String() + "|" + category
	return base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + base64.RawURLEncoding.EncodeToString(s.sign(payload))
}

var errBadUnsubscribe = apierr.Validation("This unsubscribe link isn't valid.")

// ParseUnsubscribe checks a signed unsubscribe token and returns its category.
// It does not change a preference, so prefetching the link is safe. A
// newsletter token names a subscriber, not a user.
func (s *NotificationService) ParseUnsubscribe(token string) (string, error) {
	_, category, err := s.parseUnsubscribe(token)
	return category, err
}

// parseUnsubscribe checks the signature and returns the subject and category.
func (s *NotificationService) parseUnsubscribe(token string) (uuid.UUID, string, error) {
	p, sig, ok := strings.Cut(token, ".")
	if !ok {
		return uuid.Nil, "", errBadUnsubscribe
	}
	raw, err := base64.RawURLEncoding.DecodeString(p)
	if err != nil {
		return uuid.Nil, "", errBadUnsubscribe
	}
	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !hmac.Equal(got, s.sign(string(raw))) {
		return uuid.Nil, "", errBadUnsubscribe
	}
	id, category, ok := strings.Cut(string(raw), "|")
	userID, perr := uuid.Parse(id)
	if !ok || perr != nil || !emailtpl.ValidCategory(category) {
		return uuid.Nil, "", errBadUnsubscribe
	}
	return userID, category, nil
}

// Unsubscribe switches off the category named by a signed token and returns it.
// Running it again is harmless. Callers that only display the link must use
// ParseUnsubscribe instead: this writes.
func (s *NotificationService) Unsubscribe(ctx context.Context, token string) (string, error) {
	userID, category, err := s.parseUnsubscribe(token)
	if err != nil {
		return "", err
	}
	if category == emailtpl.CategoryNewsletter {
		// The id in the token is a subscriber, not a user.
		return category, repos.UnsubscribeSubscriber(ctx, s.pool, userID)
	}
	if err := repos.DisablePreference(ctx, s.pool, userID, category); err != nil {
		return "", err
	}
	return category, nil
}

// List returns a page of the user's notifications, newest first.
func (s *NotificationService) List(ctx context.Context, userID uuid.UUID, cursor string, limit int) (models.NotificationPage, error) {
	if limit <= 0 {
		limit = notificationPageSize
	}
	limit = min(limit, maxNotificationPage)
	var before *time.Time
	var beforeID uuid.UUID
	if cursor != "" {
		at, id, err := decodeNotificationCursor(cursor)
		if err != nil {
			return models.NotificationPage{}, apierr.Validation("That cursor isn't valid.")
		}
		before, beforeID = &at, id
	}
	rows, err := repos.ListNotifications(ctx, s.pool, userID, before, beforeID, limit+1)
	if err != nil {
		return models.NotificationPage{}, err
	}
	page := models.NotificationPage{Notifications: rows}
	if len(rows) > limit {
		page.Notifications = rows[:limit]
		last := page.Notifications[limit-1]
		page.NextCursor = encodeNotificationCursor(last.CreatedAt, last.ID)
	}
	return page, nil
}

func encodeNotificationCursor(at time.Time, id uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString([]byte(at.UTC().Format(time.RFC3339Nano) + "|" + id.String()))
}

func decodeNotificationCursor(c string) (time.Time, uuid.UUID, error) {
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	ts, id, ok := strings.Cut(string(raw), "|")
	if !ok {
		return time.Time{}, uuid.Nil, errors.New("bad cursor")
	}
	at, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	uid, err := uuid.Parse(id)
	return at, uid, err
}

// UnreadCount is the bell's badge.
func (s *NotificationService) UnreadCount(ctx context.Context, userID uuid.UUID) (int, error) {
	return repos.UnreadNotificationCount(ctx, s.pool, userID)
}

// MarkRead marks some of the user's notifications, or all of them, as read.
func (s *NotificationService) MarkRead(ctx context.Context, userID uuid.UUID, ids []uuid.UUID, all bool) error {
	if !all && len(ids) == 0 {
		return apierr.Validation("Choose which notifications to mark as read.")
	}
	if len(ids) > 200 {
		return apierr.Validation("Mark at most 200 notifications at a time.")
	}
	return repos.MarkNotificationsRead(ctx, s.pool, userID, ids, all)
}
