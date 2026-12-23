package repos

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

const adminDisputeSelect = `
	SELECT di.id, d.id, d.number, l.id, p.name, b.id, b.display_name, s.id, s.display_name,
	       d.amount_cents, d.currency, d.status, d.status_before_dispute, di.reason, o.display_name,
	       di.status, di.outcome, di.resolution_note, di.created_at, di.resolved_at,
	       (SELECT e.status FROM escrow_transactions e WHERE e.deal_id = d.id ORDER BY e.created_at DESC LIMIT 1)
	FROM disputes di
	JOIN deals d ON d.id = di.deal_id
	JOIN listings l ON l.id = d.listing_id
	JOIN products p ON p.id = l.product_id
	JOIN users b ON b.id = d.buyer_id
	JOIN users s ON s.id = d.seller_id
	JOIN users o ON o.id = di.opened_by`

func scanAdminDispute(row interface{ Scan(...any) error }, r *models.AdminDisputeRow) error {
	var number int64
	err := row.Scan(&r.ID, &r.DealID, &number, &r.ListingID, &r.ListingName, &r.Buyer.ID, &r.Buyer.DisplayName,
		&r.Seller.ID, &r.Seller.DisplayName, &r.AmountCents, &r.Currency, &r.DealStatus, &r.StatusBeforeDispute,
		&r.Reason, &r.OpenedByName, &r.Status, &r.Outcome, &r.ResolutionNote, &r.CreatedAt, &r.ResolvedAt, &r.EscrowStatus)
	r.DealReference = DealReference(number)
	r.Currency = strings.TrimSpace(r.Currency)
	return err
}

// AdminDisputes lists disputes, oldest first, optionally by status.
func AdminDisputes(ctx context.Context, db DBTX, status, cursor string, limit int) (models.AdminDisputePage, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	var conds []string
	var args []any
	if status != "" {
		args = append(args, status)
		conds = append(conds, fmt.Sprintf("di.status = $%d", len(args)))
	}
	if t, id, ok := decodeCursor(cursor); ok {
		args = append(args, t, id)
		conds = append(conds, fmt.Sprintf("(di.created_at, di.id) > ($%d, $%d)", len(args)-1, len(args)))
	}
	sql := adminDisputeSelect
	if len(conds) > 0 {
		sql += " WHERE " + strings.Join(conds, " AND ")
	}
	args = append(args, limit+1)
	sql += fmt.Sprintf(" ORDER BY di.created_at, di.id LIMIT $%d", len(args))
	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		return models.AdminDisputePage{}, err
	}
	defer rows.Close()
	page := models.AdminDisputePage{Disputes: []models.AdminDisputeRow{}}
	for rows.Next() {
		var r models.AdminDisputeRow
		if err := scanAdminDispute(rows, &r); err != nil {
			return page, err
		}
		page.Disputes = append(page.Disputes, r)
	}
	if err := rows.Err(); err != nil {
		return page, err
	}
	if len(page.Disputes) > limit {
		page.Disputes = page.Disputes[:limit]
		last := page.Disputes[limit-1]
		page.NextCursor = encodeCursor(last.CreatedAt, last.ID)
	}
	return page, nil
}

// AdminDispute loads one dispute.
func AdminDispute(ctx context.Context, db DBTX, id uuid.UUID) (models.AdminDisputeRow, error) {
	var r models.AdminDisputeRow
	err := scanAdminDispute(db.QueryRow(ctx, adminDisputeSelect+` WHERE di.id = $1`, id), &r)
	return r, translate(err)
}

// DisputeLock is a dispute row locked for resolution.
type DisputeLock struct {
	ID     uuid.UUID
	DealID uuid.UUID
	Status string
}

// DisputeDealID returns the deal a dispute is on, without locking anything.
// Everything that changes a dispute locks its deal first.
func DisputeDealID(ctx context.Context, db DBTX, id uuid.UUID) (uuid.UUID, error) {
	var dealID uuid.UUID
	err := db.QueryRow(ctx, `SELECT deal_id FROM disputes WHERE id = $1`, id).Scan(&dealID)
	return dealID, translate(err)
}

// CloseOpenDispute resolves a deal's open dispute, if it has one, with no
// acting user: the deal ended at Escrow.com. It returns the dispute's id, or
// uuid.Nil when none was open. The caller holds the deal's lock.
func CloseOpenDispute(ctx context.Context, db DBTX, dealID uuid.UUID, outcome, note string) (uuid.UUID, error) {
	var id uuid.UUID
	err := translate(db.QueryRow(ctx, `UPDATE disputes SET status = 'resolved', resolved_at = now(), outcome = $2, resolution_note = $3
		WHERE deal_id = $1 AND status = 'open' RETURNING id`, dealID, outcome, note).Scan(&id))
	if errors.Is(err, ErrNotFound) {
		return uuid.Nil, nil
	}
	return id, err
}

// HasOpenDispute reports whether staff still have to decide a dispute on the deal.
func HasOpenDispute(ctx context.Context, db DBTX, dealID uuid.UUID) (bool, error) {
	var open bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM disputes WHERE deal_id = $1 AND status = 'open')`, dealID).Scan(&open)
	return open, err
}

// LockDispute loads a dispute with a row lock. The caller already holds its
// deal's lock.
func LockDispute(ctx context.Context, db DBTX, id uuid.UUID) (DisputeLock, error) {
	var d DisputeLock
	err := db.QueryRow(ctx, `SELECT id, deal_id, status FROM disputes WHERE id = $1 FOR UPDATE`, id).Scan(&d.ID, &d.DealID, &d.Status)
	return d, translate(err)
}

// ResolveDispute records the resolution.
func ResolveDispute(ctx context.Context, db DBTX, id, staffID uuid.UUID, outcome, note string) error {
	_, err := db.Exec(ctx, `UPDATE disputes SET status = 'resolved', resolved_at = now(), resolved_by = $2, outcome = $3, resolution_note = $4
		WHERE id = $1`, id, staffID, outcome, note)
	return err
}

// DisputeNotes lists a dispute's notes, oldest first. partiesOnly hides internal ones.
func DisputeNotes(ctx context.Context, db DBTX, disputeID uuid.UUID) ([]models.DisputeNote, error) {
	rows, err := db.Query(ctx, `SELECT n.id, COALESCE(u.display_name, 'Staff'), n.body, n.visibility, n.created_at
		FROM dispute_notes n LEFT JOIN users u ON u.id = n.author_id WHERE n.dispute_id = $1 ORDER BY n.created_at, n.id`, disputeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.DisputeNote{}
	for rows.Next() {
		var n models.DisputeNote
		if err := rows.Scan(&n.ID, &n.AuthorName, &n.Body, &n.Visibility, &n.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// AddDisputeNote stores a note and returns its id.
func AddDisputeNote(ctx context.Context, db DBTX, disputeID, dealID, authorID uuid.UUID, body, visibility string) (int64, error) {
	var id int64
	err := db.QueryRow(ctx, `INSERT INTO dispute_notes (dispute_id, deal_id, author_id, body, visibility) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		disputeID, dealID, authorID, body, visibility).Scan(&id)
	return id, err
}

// PartyCheckFor loads the verification state shown to staff.
func PartyCheckFor(ctx context.Context, db DBTX, userID uuid.UUID) (models.PartyCheck, error) {
	var c models.PartyCheck
	err := db.QueryRow(ctx, `SELECT id, display_name, kyc_status, background_check_status FROM users WHERE id = $1`, userID).
		Scan(&c.ID, &c.DisplayName, &c.KYCStatus, &c.BackgroundCheckStatus)
	return c, translate(err)
}

// DealFundedAt reports whether the deal has been funded.
func DealFundedAt(ctx context.Context, db DBTX, dealID uuid.UUID) (*time.Time, error) {
	var t *time.Time
	err := db.QueryRow(ctx, `SELECT funded_at FROM deals WHERE id = $1`, dealID).Scan(&t)
	return t, translate(err)
}

// ---- reported messages ----

// ReportedMessageIDs lists messages with a report in the given state
// ("open" or "closed"), oldest report first.
func ReportedMessageIDs(ctx context.Context, db DBTX, status string, limit int) ([]uuid.UUID, error) {
	cond := "r.status = 'open'"
	if status == "closed" {
		cond = "r.status <> 'open'"
	}
	order := "first"
	if status == "closed" {
		order = "last DESC"
	}
	rows, err := db.Query(ctx, `SELECT message_id FROM (
		SELECT r.message_id, min(r.created_at) AS first, max(r.created_at) AS last FROM message_reports r WHERE `+cond+` GROUP BY r.message_id
	) t ORDER BY `+order+` LIMIT $1`, limit)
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

// ReportedMessage loads one message, its reports and the five messages either side.
func ReportedMessage(ctx context.Context, db DBTX, messageID uuid.UUID) (models.ReportedMessage, error) {
	var m models.ReportedMessage
	err := db.QueryRow(ctx, `
		SELECT m.id, m.conversation_id, p.name, `+chatBodySQL("m")+`, m.removed_at IS NOT NULL, m.created_at,
		       u.id, u.display_name, u.suspended_at IS NOT NULL,
		       CASE WHEN EXISTS (SELECT 1 FROM message_reports r WHERE r.message_id = m.id AND r.status = 'open') THEN 'open' ELSE 'closed' END
		FROM conversation_messages m
		JOIN conversations c ON c.id = m.conversation_id
		JOIN listings l ON l.id = c.listing_id
		JOIN products p ON p.id = l.product_id
		JOIN users u ON u.id = m.sender_id
		WHERE m.id = $1`, messageID).Scan(&m.MessageID, &m.ConversationID, &m.ListingName, &m.Body, &m.Removed, &m.SentAt,
		&m.Sender.ID, &m.Sender.DisplayName, &m.SenderSuspended, &m.Status)
	if err != nil {
		return m, translate(err)
	}
	m.Reports = []models.ReportEntry{}
	rows, err := db.Query(ctx, `SELECT u.display_name, r.reason, r.details, r.created_at
		FROM message_reports r JOIN users u ON u.id = r.reporter_id WHERE r.message_id = $1 ORDER BY r.created_at`, messageID)
	if err != nil {
		return m, err
	}
	for rows.Next() {
		var e models.ReportEntry
		if err := rows.Scan(&e.ReporterName, &e.Reason, &e.Details, &e.CreatedAt); err != nil {
			rows.Close()
			return m, err
		}
		m.Reports = append(m.Reports, e)
	}
	rows.Close()

	m.Context = []models.ContextMessage{}
	crows, err := db.Query(ctx, `
		SELECT id, name, body, created_at, reported FROM (
		  SELECT x.id, u.display_name AS name, `+chatBodySQL("x")+` AS body, x.created_at, (x.id = $2) AS reported,
		         row_number() OVER (ORDER BY x.created_at, x.id) AS rn,
		         (SELECT rn FROM (SELECT y.id, row_number() OVER (ORDER BY y.created_at, y.id) AS rn
		                          FROM conversation_messages y WHERE y.conversation_id = $1) q WHERE q.id = $2) AS target
		  FROM conversation_messages x JOIN users u ON u.id = x.sender_id WHERE x.conversation_id = $1
		) t WHERE rn BETWEEN target - 5 AND target + 5 ORDER BY rn`, m.ConversationID, messageID)
	if err != nil {
		return m, err
	}
	defer crows.Close()
	for crows.Next() {
		var c models.ContextMessage
		if err := crows.Scan(&c.ID, &c.SenderName, &c.Body, &c.SentAt, &c.Reported); err != nil {
			return m, err
		}
		m.Context = append(m.Context, c)
	}
	return m, crows.Err()
}

// RemoveChatMessage soft-deletes a message.
func RemoveChatMessage(ctx context.Context, db DBTX, messageID, staffID uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE conversation_messages SET removed_at = COALESCE(removed_at, now()), removed_by = COALESCE(removed_by, $2) WHERE id = $1`,
		messageID, staffID)
	return err
}

// CloseMessageReports resolves every open report on a message together and
// returns the reporters, so they can be told.
func CloseMessageReports(ctx context.Context, db DBTX, messageID, staffID uuid.UUID, action string) ([]uuid.UUID, error) {
	status := "reviewed"
	if action == models.ReportDismiss {
		status = "dismissed"
	}
	rows, err := db.Query(ctx, `UPDATE message_reports SET status = $3, resolved_by = $2, resolved_at = now(), action = $4
		WHERE message_id = $1 AND status = 'open' RETURNING reporter_id`, messageID, staffID, status, action)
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

// HasOpenMessageReports reports whether a message has a report to decide.
func HasOpenMessageReports(ctx context.Context, db DBTX, messageID uuid.UUID) (bool, error) {
	var open bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM message_reports WHERE message_id = $1 AND status = 'open')`, messageID).Scan(&open)
	return open, err
}

// ChatMessageSender returns the sender of a message and its listing name.
func ChatMessageSender(ctx context.Context, db DBTX, messageID uuid.UUID) (senderID uuid.UUID, listingName string, err error) {
	err = db.QueryRow(ctx, `SELECT m.sender_id, p.name FROM conversation_messages m
		JOIN conversations c ON c.id = m.conversation_id JOIN listings l ON l.id = c.listing_id JOIN products p ON p.id = l.product_id
		WHERE m.id = $1 FOR UPDATE OF m`, messageID).Scan(&senderID, &listingName)
	return senderID, listingName, translate(err)
}
