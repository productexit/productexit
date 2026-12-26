package repos

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/models"
)

// userSecretColumns are left out of the profile export: credentials and the
// third-party identifiers or single-use links the app keeps for a user.
var userSecretColumns = []string{
	"password_hash", "stripe_identity_session_id", "checkr_invitation_url",
	"checkr_candidate_id", "checkr_invitation_id", "checkr_report_id",
	"deletion_scheduled_for",
}

// ScheduleDeletion sets the time after which the account is anonymised.
func ScheduleDeletion(ctx context.Context, db DBTX, userID uuid.UUID, at time.Time) error {
	_, err := db.Exec(ctx,
		`UPDATE users SET deletion_scheduled_for = $2, updated_at = now() WHERE id = $1 AND deleted_at IS NULL`,
		userID, at)
	return err
}

// CancelDeletion clears a scheduled deletion (the owner logged in again).
func CancelDeletion(ctx context.Context, db DBTX, userID uuid.UUID) error {
	_, err := db.Exec(ctx,
		`UPDATE users SET deletion_scheduled_for = NULL, updated_at = now() WHERE id = $1 AND deletion_scheduled_for IS NOT NULL`,
		userID)
	return err
}

// ClaimDueDeletion locks one account whose grace period has passed, leaving
// out the ones in skip (they failed in this pass). found is false when none is
// due. Other instances skip locked rows.
func ClaimDueDeletion(ctx context.Context, db DBTX, skip []uuid.UUID) (uuid.UUID, bool, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `
		SELECT id FROM users
		 WHERE deletion_scheduled_for IS NOT NULL AND deletion_scheduled_for <= now() AND deleted_at IS NULL
		   AND NOT id = ANY(COALESCE($1, '{}'::uuid[]))
		 ORDER BY deletion_scheduled_for
		 LIMIT 1
		 FOR UPDATE SKIP LOCKED`, skip).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	return id, err == nil, err
}

// AnonymiseUser replaces the personal fields of an account and keeps the row,
// so deals, agreements and messages still point at something. Messages and
// deals show "Deleted user" from the display name. The platform role returns
// to user so a deleted admin is not counted by CountOtherAdmins.
func AnonymiseUser(ctx context.Context, db DBTX, userID uuid.UUID, placeholderEmail string) error {
	_, err := db.Exec(ctx, `
		UPDATE users SET
		    email = $2,
		    password_hash = '',
		    display_name = 'Deleted user',
		    first_name = '', last_name = '', headline = '', about = '',
		    expertise = '{}', avatar_file = '',
		    residence_country = NULL,
		    platform_role = 'user',
		    deletion_scheduled_for = NULL,
		    deleted_at = now(),
		    updated_at = now()
		 WHERE id = $1`, userID, placeholderEmail)
	return err
}

// ClearPersonalRecords removes the things that are the owner's alone: saved
// searches, watchlist, buyer profile, proof of funds, channel revenue exports,
// notifications, push devices and open verification or reset links. Blocks go in both directions: a deleted account
// can't contact anyone. Deal, agreement and message rows stay.
func ClearPersonalRecords(ctx context.Context, db DBTX, userID uuid.UUID) error {
	stmts := []string{
		`DELETE FROM watchlist WHERE user_id = $1`,
		`DELETE FROM newsletter_subscribers WHERE email = (SELECT lower(email) FROM users WHERE id = $1)`,
		`DELETE FROM listing_buyer_matches WHERE buyer_id = $1`,
		`DELETE FROM listing_invitations WHERE buyer_id = $1`,
		`DELETE FROM saved_search_hits WHERE user_id = $1`,
		`DELETE FROM saved_searches WHERE user_id = $1`,
		`DELETE FROM buyer_profiles WHERE user_id = $1`,
		`DELETE FROM proof_of_funds WHERE user_id = $1`,
		`DELETE FROM proof_documents WHERE user_id = $1`,
		`DELETE FROM notifications WHERE user_id = $1`,
		`DELETE FROM push_devices WHERE user_id = $1`,
		`DELETE FROM email_verification_tokens WHERE user_id = $1`,
		`DELETE FROM password_reset_tokens WHERE user_id = $1`,
		`DELETE FROM user_blocks WHERE blocker_id = $1 OR blocked_id = $1`,
		`DELETE FROM buyer_team_members WHERE user_id = $1`,
		`DELETE FROM buyer_teams WHERE owner_id = $1`,
		// Their revenue exports, also for a channel they sold. The review rows
		// stay as the record of a decision; one still waiting has nothing to show.
		`DELETE FROM channel_revenue_files f USING channel_revenue_reviews rr, products p
		  WHERE rr.id = f.review_id AND p.id = rr.product_id AND ` + channelReviewSellerSQL + ` = $1`,
		`UPDATE channel_revenue_reviews rr SET status = 'withdrawn' FROM products p
		  WHERE p.id = rr.product_id AND rr.status = 'pending' AND ` + channelReviewSellerSQL + ` = $1`,
	}
	for _, sql := range stmts {
		if _, err := db.Exec(ctx, sql, userID); err != nil {
			return err
		}
	}
	return RevokeAllRefreshTokens(ctx, db, userID)
}

// draftOnRecordSQL is true for a draft listing l that is part of someone
// else's record and stays: a boost is a payment, and a listing restored after a
// removal, or taken off the market, can have buyers' offers, bids, cancelled
// deals, messages and NDA signatures.
const draftOnRecordSQL = `(` + listingOnRecordSQL + `
	OR EXISTS (SELECT 1 FROM boost_campaigns b WHERE b.listing_id = l.id)
	OR EXISTS (SELECT 1 FROM offers o WHERE o.listing_id = l.id)
	OR EXISTS (SELECT 1 FROM bids b WHERE b.listing_id = l.id)
	OR EXISTS (SELECT 1 FROM deals d WHERE d.listing_id = l.id))`

// productOnRecordSQL is the same for a product p with no listing left: a boost
// or a paid valuation report keeps it.
const productOnRecordSQL = `(EXISTS (SELECT 1 FROM boost_campaigns b WHERE b.product_id = p.id)
	OR EXISTS (SELECT 1 FROM valuation_reports v WHERE v.product_id = p.id))`

// DeleteDrafts removes the owner's draft listings and any product that has
// never been listed. A product with a live or past listing stays.
func DeleteDrafts(ctx context.Context, db DBTX, userID uuid.UUID) error {
	stmts := []string{
		`DELETE FROM listings l WHERE l.status = 'draft' AND l.product_id IN (SELECT id FROM products WHERE owner_id = $1)
		   AND NOT ` + draftOnRecordSQL,
		`DELETE FROM products p WHERE p.owner_id = $1 AND NOT EXISTS (SELECT 1 FROM listings l WHERE l.product_id = p.id)
		   AND NOT ` + productOnRecordSQL,
	}
	for _, sql := range stmts {
		if _, err := db.Exec(ctx, sql, userID); err != nil {
			return err
		}
	}
	return nil
}

// DeletionBlockers lists what stops the owner deleting the account now.
// Each string is a sentence the owner can act on. An empty result means the
// account can go.
func DeletionBlockers(ctx context.Context, db DBTX, userID uuid.UUID) ([]string, error) {
	type check struct {
		sql, msg string
	}
	checks := []check{
		{`SELECT EXISTS (SELECT 1 FROM listings l JOIN products p ON p.id = l.product_id
		   WHERE p.owner_id = $1 AND l.status IN ('published', 'under_offer'))`,
			"Withdraw your live listing before you delete the account."},
		{`SELECT EXISTS (SELECT 1 FROM deals WHERE (buyer_id = $1 OR seller_id = $1)
		   AND status NOT IN ('completed', 'cancelled', 'refunded'))`,
			"Finish or cancel your open deals before you delete the account."},
		{`SELECT EXISTS (SELECT 1 FROM offers WHERE buyer_id = $1 AND status = 'pending')`,
			"Withdraw your pending offers before you delete the account."},
		{`SELECT EXISTS (SELECT 1 FROM listings l JOIN bids b ON b.listing_id = l.id
		   WHERE b.bidder_id = $1 AND l.status = 'published' AND b.voided_at IS NULL
		     AND b.amount_cents = (SELECT max(x.amount_cents) FROM bids x WHERE x.listing_id = l.id AND x.voided_at IS NULL))`,
			"You are the leading bidder on an auction. Let it close or ask support to step in before you delete the account."},
	}
	var out []string
	for _, c := range checks {
		var hit bool
		if err := db.QueryRow(ctx, c.sql, userID).Scan(&hit); err != nil {
			return nil, err
		}
		if hit {
			out = append(out, c.msg)
		}
	}
	return out, nil
}

// listedBySQL is who put listing l of product p on the market. A sale moves
// the product to the buyer, but its earlier listings stay the seller's: their
// reserve price and the other buyers' offers are never the new owner's to see.
const listedBySQL = `(CASE WHEN p.former_owner_id IS NOT NULL AND l.created_at <= COALESCE(p.ownership_transferred_at, 'infinity')
	THEN p.former_owner_id ELSE p.owner_id END)`

// ExportSections returns the account's data as JSON arrays, keyed by file name.
// Counterparties appear by id and display name only, never by email address.
// A row both parties can see leaves out what the app doesn't show this one
// (who hid a review, who leads an auction, when the other person last read a
// thread), so a new column on these tables needs the same thought.
func ExportSections(ctx context.Context, db DBTX, userID uuid.UUID) (map[string][]byte, error) {
	secret := ""
	for _, c := range userSecretColumns {
		secret += " - '" + c + "'"
	}
	sections := map[string]string{
		"profile.json":  `SELECT to_jsonb(u)` + secret + ` AS doc FROM users u WHERE u.id = $1`,
		"products.json": `SELECT to_jsonb(p) AS doc FROM products p WHERE p.owner_id = $1 ORDER BY p.created_at`,
		// What the seller wrote about a channel. Its buyer owns it after a sale.
		"channels.json": `SELECT to_jsonb(c) AS doc FROM channel_details c JOIN products p ON p.id = c.product_id
		                    WHERE $1 IN (p.owner_id, p.former_owner_id) ORDER BY p.created_at`,
		// Only the reviews the owner sent, and never which staff member decided.
		"channel_reviews.json": `SELECT to_jsonb(rr) - 'decided_by' || jsonb_build_object('files', COALESCE((
		                              SELECT jsonb_agg(jsonb_build_object('id', f.id, 'fileName', f.file_name, 'contentType', f.content_type,
		                                       'sizeBytes', f.size_bytes) ORDER BY f.created_at, f.id)
		                                FROM channel_revenue_files f WHERE f.review_id = rr.id), '[]'::jsonb)) AS doc
		                           FROM channel_revenue_reviews rr JOIN products p ON p.id = rr.product_id
		                           WHERE ` + channelReviewSellerSQL + ` = $1 ORDER BY rr.submitted_at`,
		// A seller sees bidders only as "Bidder 1", and never which staff member acted.
		"listings.json": `SELECT to_jsonb(l) - 'high_bidder_id' - 'removed_by' - 'broker_id' AS doc
		                    FROM listings l JOIN products p ON p.id = l.product_id
		                    WHERE ` + listedBySQL + ` = $1 ORDER BY l.created_at`,
		"offers.json": `SELECT to_jsonb(o) AS doc FROM offers o WHERE o.buyer_id = $1
		                    OR o.listing_id IN (SELECT l.id FROM listings l JOIN products p ON p.id = l.product_id WHERE ` + listedBySQL + ` = $1)
		                  ORDER BY o.created_at`,
		"bids.json": `SELECT to_jsonb(b) AS doc FROM bids b WHERE b.bidder_id = $1 ORDER BY b.created_at`,
		// broker_fee_invoice_id is Stripe's id for the seller's invoice.
		"deals.json": `SELECT to_jsonb(d) - 'broker_fee_invoice_id' AS doc FROM deals d WHERE d.buyer_id = $1 OR d.seller_id = $1 ORDER BY d.created_at`,
		// A message staff removed reads as it does in the app, for its sender too:
		// what was removed may be unlawful or someone else's personal data.
		"conversations.json": `SELECT to_jsonb(c) - 'buyer_last_read_at' - 'seller_last_read_at' || jsonb_build_object(
		                         'seller_id', CASE WHEN ` + otherHiddenSQL("$1") + ` THEN c.listing_id ELSE c.seller_id END,
		                         'my_last_read_at', CASE WHEN c.buyer_id = $1 THEN c.buyer_last_read_at ELSE c.seller_last_read_at END,
		                         'messages', COALESCE((
		                         SELECT jsonb_agg(jsonb_build_object('id', m.id, 'senderId', ` + senderIDSQL("$1") + `, 'body', ` + chatBodySQL("m") + `,
		                                  'removed', m.removed_at IS NOT NULL, 'createdAt', m.created_at) ORDER BY m.created_at)
		                           FROM conversation_messages m WHERE m.conversation_id = c.id), '[]'::jsonb)) AS doc
		                       FROM conversations c JOIN listings l ON l.id = c.listing_id JOIN products p ON p.id = l.product_id
		                       WHERE c.buyer_id = $1 OR c.seller_id = $1 ORDER BY c.created_at`,
		"nda_signatures.json": `SELECT to_jsonb(n) AS doc FROM nda_signatures n WHERE n.signer_id = $1 ORDER BY n.signed_at`,
		// Only the owner's own signatures, so never another person's IP address.
		// Addresses someone typed into a signed document are taken out.
		"signatures.json": `SELECT to_jsonb(g) || jsonb_build_object('document_text',
		                      regexp_replace(g.document_text, '[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}', '[email address removed]', 'g')) AS doc
		                    FROM signature_records g WHERE g.signer_id = $1 ORDER BY g.signed_at`,
		// The caller's own copies only; each shows no one else's IP address.
		"signed_documents.json": `SELECT jsonb_build_object('documentId', d.id, 'kind', d.kind, 'agreementKind', d.agreement_kind,
		                            'dealId', d.deal_id, 'listingId', d.listing_id, 'signedAt', d.signed_at, 'filename', c.filename,
		                            'sha256', c.sha256, 'textSha256', d.document_sha256) AS doc
		                          FROM executed_copies c JOIN executed_documents d ON d.id = c.document_id
		                          WHERE c.user_id = $1 ORDER BY d.signed_at, d.id`,
		// Reviews are double-blind: one about the owner appears only once it is
		// public. Their own are always included. Staff's reason never is.
		"reviews.json": `SELECT to_jsonb(r) - 'hidden_by' - 'hidden_reason' AS doc FROM deal_reviews r
		                   WHERE r.reviewer_id = $1 OR (r.reviewee_id = $1 AND ` + visibleReviewSQL + `) ORDER BY r.created_at`,
		"newsletter.json": `SELECT to_jsonb(s) - 'confirm_token_hash' AS doc FROM newsletter_subscribers s
		                      WHERE s.email = (SELECT lower(email) FROM users WHERE id = $1)`,
		"invitations.json": `SELECT to_jsonb(i) AS doc FROM listing_invitations i WHERE i.buyer_id = $1 ORDER BY i.created_at`,
		// Who the owner blocked. Never who blocked them: the app doesn't say.
		"blocked_people.json": `SELECT jsonb_build_object('userId', CASE WHEN ` + blockedHiddenSQL("$1") + ` THEN b.listing_id ELSE u.id END,
		                            'displayName', CASE WHEN ` + blockedHiddenSQL("$1") + ` THEN '` + models.ConfidentialSeller + `' ELSE u.display_name END,
		                            'createdAt', b.created_at) AS doc` + blockedFromSQL + ` WHERE b.blocker_id = $1 ORDER BY b.created_at`,
		"notifications.json": `SELECT to_jsonb(n) AS doc FROM notifications n WHERE n.user_id = $1 ORDER BY n.created_at`,
		"entitlements.json":  `SELECT to_jsonb(e) AS doc FROM entitlements e WHERE e.user_id = $1 ORDER BY e.created_at`,
	}
	out := make(map[string][]byte, len(sections))
	for name, q := range sections {
		var raw []byte
		// Wrap each query so every section is one JSON array, even when empty.
		err := db.QueryRow(ctx, `SELECT COALESCE(jsonb_agg(t.doc), '[]'::jsonb)::text FROM (`+q+`) t`, userID).Scan(&raw)
		if err != nil {
			return nil, err
		}
		out[name] = raw
	}
	return out, nil
}

// ExportAttachment is a file the owner uploaded or sent, to be included in the export.
type ExportAttachment struct {
	ID          uuid.UUID
	Filename    string
	ContentType string
	Data        []byte
}

// ProofDocumentsForExport returns the owner's proof-of-funds documents.
func ProofDocumentsForExport(ctx context.Context, db DBTX, userID uuid.UUID) ([]ExportAttachment, error) {
	return queryAttachments(ctx, db,
		`SELECT id, filename, content_type, data FROM proof_documents WHERE user_id = $1 ORDER BY created_at`, userID)
}

// SentAttachmentsForExport returns the attachments the owner sent in messages,
// except on messages staff removed.
func SentAttachmentsForExport(ctx context.Context, db DBTX, userID uuid.UUID) ([]ExportAttachment, error) {
	return queryAttachments(ctx, db, `
		SELECT a.id, a.filename, a.content_type, a.data FROM message_attachments a
		  JOIN conversation_messages m ON m.id = a.message_id
		 WHERE m.sender_id = $1 AND m.removed_at IS NULL ORDER BY a.created_at`, userID)
}

func queryAttachments(ctx context.Context, db DBTX, sql string, args ...any) ([]ExportAttachment, error) {
	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ExportAttachment
	for rows.Next() {
		var a ExportAttachment
		if err := rows.Scan(&a.ID, &a.Filename, &a.ContentType, &a.Data); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ExportRow is one data export request.
type ExportRow struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	Status    string
	FileKey   string
	ExpiresAt *time.Time
}

// RequestExport queues an export. It returns false when the owner asked in the last 24 hours.
func RequestExport(ctx context.Context, db DBTX, userID uuid.UUID) (uuid.UUID, bool, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `
		INSERT INTO data_exports (user_id)
		SELECT $1 WHERE NOT EXISTS (
		    SELECT 1 FROM data_exports WHERE user_id = $1 AND requested_at > now() - interval '24 hours')
		RETURNING id`, userID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	return id, err == nil, err
}

// LastExportRequest returns when the owner last asked for an export.
func LastExportRequest(ctx context.Context, db DBTX, userID uuid.UUID) (time.Time, bool, error) {
	var at time.Time
	err := db.QueryRow(ctx, `SELECT requested_at FROM data_exports WHERE user_id = $1 ORDER BY requested_at DESC LIMIT 1`, userID).Scan(&at)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	return at, err == nil, err
}

// A claimed export is leased for an hour: while one is running, expires_at is
// when its lease runs out (rows claimed before leases existed have none, and
// use the time of the request). exportAbandonedSQL is a build whose process
// stopped. One asked for more than six hours ago is given up, so an export that
// takes the process down with it is not tried forever.
const (
	exportAbandonedSQL = `status = 'running' AND COALESCE(expires_at, requested_at + interval '1 hour') <= now()`
	exportRetryable    = `requested_at > now() - interval '6 hours'`
)

// FailAbandonedExports gives up on interrupted builds that are too old to retry.
func FailAbandonedExports(ctx context.Context, db DBTX) (int64, error) {
	tag, err := db.Exec(ctx, `UPDATE data_exports SET status = 'failed', error = 'build interrupted', expires_at = NULL
		WHERE `+exportAbandonedSQL+` AND NOT `+exportRetryable)
	return tag.RowsAffected(), err
}

// ClaimQueuedExport takes the oldest export that is queued, or whose build was
// interrupted, for the worker (SKIP LOCKED).
func ClaimQueuedExport(ctx context.Context, db DBTX) (ExportRow, bool, error) {
	var e ExportRow
	err := db.QueryRow(ctx, `
		UPDATE data_exports SET status = 'running', expires_at = now() + interval '1 hour'
		 WHERE id = (SELECT id FROM data_exports WHERE status = 'queued' OR (`+exportAbandonedSQL+` AND `+exportRetryable+`)
		             ORDER BY requested_at LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING id, user_id, status, file_key, expires_at`).
		Scan(&e.ID, &e.UserID, &e.Status, &e.FileKey, &e.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ExportRow{}, false, nil
	}
	return e, err == nil, err
}

// MarkExportReady records a finished ZIP. It reports false when another worker
// already finished this export.
func MarkExportReady(ctx context.Context, db DBTX, id uuid.UUID, fileKey string, size int64, expiresAt time.Time) (bool, error) {
	tag, err := db.Exec(ctx,
		`UPDATE data_exports SET status = 'ready', file_key = $2, size_bytes = $3, ready_at = now(), expires_at = $4
		  WHERE id = $1 AND status = 'running'`,
		id, fileKey, size, expiresAt)
	return tag.RowsAffected() == 1, err
}

// MarkExportFailed records why an export could not be built. The message is
// kept short and never includes personal data.
func MarkExportFailed(ctx context.Context, db DBTX, id uuid.UUID, reason string) error {
	if len(reason) > 500 {
		reason = reason[:500]
	}
	_, err := db.Exec(ctx, `UPDATE data_exports SET status = 'failed', error = $2, expires_at = NULL WHERE id = $1 AND status = 'running'`, id, reason)
	return err
}

// GetExportForUser loads one export. It is not found for anyone but its owner.
func GetExportForUser(ctx context.Context, db DBTX, userID, id uuid.UUID) (ExportRow, error) {
	var e ExportRow
	err := db.QueryRow(ctx,
		`SELECT id, user_id, status, file_key, expires_at FROM data_exports WHERE id = $1 AND user_id = $2`,
		id, userID).Scan(&e.ID, &e.UserID, &e.Status, &e.FileKey, &e.ExpiresAt)
	return e, translate(err)
}

// ExpireDueExports marks ready exports past their expiry and returns them, file
// key included, so the caller can delete the files and clear the key.
func ExpireDueExports(ctx context.Context, db DBTX) ([]ExportRow, error) {
	rows, err := db.Query(ctx, `
		UPDATE data_exports SET status = 'expired'
		 WHERE status = 'ready' AND expires_at <= now()
		 RETURNING id, user_id, status, file_key, expires_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ExportRow
	for rows.Next() {
		var e ExportRow
		if err := rows.Scan(&e.ID, &e.UserID, &e.Status, &e.FileKey, &e.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ClearExportFile forgets an expired export's blob key once the file is gone.
func ClearExportFile(ctx context.Context, db DBTX, id uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE data_exports SET file_key = '' WHERE id = $1`, id)
	return err
}

// DataRoomFileForExport is a current data room file the owner uploaded.
type DataRoomFileForExport struct {
	ProductName string
	Name        string
	StorageKey  string
}

// OwnedDataRoomFiles lists the current (not replaced) data room files on the owner's products.
func OwnedDataRoomFiles(ctx context.Context, db DBTX, userID uuid.UUID) ([]DataRoomFileForExport, error) {
	rows, err := db.Query(ctx, `
		SELECT p.name, f.name, f.storage_key FROM data_room_files f
		  JOIN products p ON p.id = f.product_id
		 WHERE p.owner_id = $1 AND f.replaced_by IS NULL AND NOT f.former_owner_only
		 ORDER BY p.name, f.created_at`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DataRoomFileForExport
	for rows.Next() {
		var f DataRoomFileForExport
		if err := rows.Scan(&f.ProductName, &f.Name, &f.StorageKey); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// DraftImageFiles lists the logo and gallery file names of the owner's draft products, for removal from disk.
func DraftImageFiles(ctx context.Context, db DBTX, userID uuid.UUID) ([]string, error) {
	rows, err := db.Query(ctx, `
		SELECT pi.file FROM product_images pi JOIN products p ON p.id = pi.product_id
		 WHERE p.owner_id = $1 AND NOT EXISTS (SELECT 1 FROM listings l WHERE l.product_id = p.id
		                                             AND (l.status <> 'draft' OR `+draftOnRecordSQL+`))
		   AND NOT `+productOnRecordSQL, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var f string
		if err := rows.Scan(&f); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}
