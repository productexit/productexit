package repos

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// discoverExecuted adds a queue row for every fully signed document that has
// none. Each statement takes $1, the parties to limit it to (all when empty).
// A seller note or earnout needs the audit record of its last signature,
// because that record holds the only copy of the exact text signed.
var discoverExecuted = []string{
	`INSERT INTO executed_documents (source_key, kind, deal_id, agreement_kind, product_id, listing_id, buyer_id, seller_id, signed_at)
	 SELECT 'agreement:' || d.id || ':' || a.kind, 'deal_agreement', d.id, a.kind, l.product_id, l.id, d.buyer_id, d.seller_id,
	        GREATEST(a.buyer_signed_at, a.seller_signed_at)
	   FROM deal_agreements a JOIN deals d ON d.id = a.deal_id JOIN listings l ON l.id = d.listing_id
	  WHERE a.buyer_signed_at IS NOT NULL AND a.seller_signed_at IS NOT NULL AND a.body <> ''
	    AND (COALESCE(cardinality($1::uuid[]), 0) = 0 OR d.buyer_id = ANY($1) OR d.seller_id = ANY($1))
	    AND NOT EXISTS (SELECT 1 FROM executed_documents x WHERE x.source_key = 'agreement:' || d.id || ':' || a.kind)
	 ON CONFLICT (source_key) DO NOTHING`,
	`INSERT INTO executed_documents (source_key, kind, deal_id, amendment_id, product_id, listing_id, buyer_id, seller_id, signed_at)
	 SELECT 'amendment:' || a.id, 'loi_amendment', d.id, a.id, l.product_id, l.id, d.buyer_id, d.seller_id,
	        GREATEST(a.buyer_signed_at, a.seller_signed_at)
	   FROM loi_amendments a JOIN deals d ON d.id = a.deal_id JOIN listings l ON l.id = d.listing_id
	  WHERE a.applied_at IS NOT NULL AND a.buyer_signed_at IS NOT NULL AND a.seller_signed_at IS NOT NULL
	    AND (COALESCE(cardinality($1::uuid[]), 0) = 0 OR d.buyer_id = ANY($1) OR d.seller_id = ANY($1))
	    AND NOT EXISTS (SELECT 1 FROM executed_documents x WHERE x.source_key = 'amendment:' || a.id)
	 ON CONFLICT (source_key) DO NOTHING`,
	`INSERT INTO executed_documents (source_key, kind, deal_id, product_id, listing_id, buyer_id, seller_id, signed_at)
	 SELECT 'seller_note:' || d.id, 'seller_note', d.id, l.product_id, l.id, d.buyer_id, d.seller_id, n.buyer_signed_at
	   FROM seller_notes n JOIN deals d ON d.id = n.deal_id JOIN listings l ON l.id = d.listing_id
	  WHERE n.status = 'accepted' AND n.buyer_signed_at IS NOT NULL
	    AND EXISTS (SELECT 1 FROM signature_records r WHERE r.deal_id = d.id AND r.subject = 'seller_note'
	                   AND r.signer_role = 'buyer' AND r.voided_at IS NULL)
	    AND (COALESCE(cardinality($1::uuid[]), 0) = 0 OR d.buyer_id = ANY($1) OR d.seller_id = ANY($1))
	    AND NOT EXISTS (SELECT 1 FROM executed_documents x WHERE x.source_key = 'seller_note:' || d.id)
	 ON CONFLICT (source_key) DO NOTHING`,
	`INSERT INTO executed_documents (source_key, kind, deal_id, product_id, listing_id, buyer_id, seller_id, signed_at)
	 SELECT 'earnout:' || d.id, 'earnout', d.id, l.product_id, l.id, d.buyer_id, d.seller_id, e.accepted_at
	   FROM earnouts e JOIN deals d ON d.id = e.deal_id JOIN listings l ON l.id = d.listing_id
	  WHERE e.status = 'accepted' AND e.accepted_at IS NOT NULL
	    AND EXISTS (SELECT 1 FROM signature_records r WHERE r.deal_id = d.id AND r.subject = 'earnout'
	                   AND r.signer_role = 'seller' AND r.voided_at IS NULL)
	    AND (COALESCE(cardinality($1::uuid[]), 0) = 0 OR d.buyer_id = ANY($1) OR d.seller_id = ANY($1))
	    AND NOT EXISTS (SELECT 1 FROM executed_documents x WHERE x.source_key = 'earnout:' || d.id)
	 ON CONFLICT (source_key) DO NOTHING`,
	`INSERT INTO executed_documents (source_key, kind, nda_signature_id, product_id, listing_id, buyer_id, seller_id, signed_at)
	 SELECT 'nda:' || n.id, 'nda', n.id, n.product_id, n.listing_id, n.signer_id,
	        COALESCE(p.former_owner_id, p.owner_id), n.signed_at
	   FROM nda_signatures n JOIN products p ON p.id = n.product_id
	  WHERE n.signer_id <> COALESCE(p.former_owner_id, p.owner_id)
	    AND (COALESCE(cardinality($1::uuid[]), 0) = 0 OR n.signer_id = ANY($1)
	         OR COALESCE(p.former_owner_id, p.owner_id) = ANY($1))
	    AND NOT EXISTS (SELECT 1 FROM executed_documents x WHERE x.source_key = 'nda:' || n.id)
	 ON CONFLICT (source_key) DO NOTHING`,
}

// DiscoverExecutedDocuments queues the signed documents that have no executed
// copy yet. With only set, it considers just those parties (tests).
func DiscoverExecutedDocuments(ctx context.Context, db DBTX, only []uuid.UUID) error {
	for _, q := range discoverExecuted {
		if _, err := db.Exec(ctx, q, only); err != nil {
			return err
		}
	}
	return nil
}

// ExecutedJob is a queued document.
type ExecutedJob struct {
	ID             uuid.UUID
	Kind           string
	DealID         *uuid.UUID
	AgreementKind  string
	AmendmentID    *uuid.UUID
	NDASignatureID *uuid.UUID
	ListingID      uuid.UUID
	BuyerID        uuid.UUID
	SellerID       uuid.UUID
	Attempts       int
}

// ClaimExecutedJob locks the oldest due document, skipping rows other workers
// hold. ErrNotFound means nothing is due.
func ClaimExecutedJob(ctx context.Context, db DBTX, only []uuid.UUID) (ExecutedJob, error) {
	var j ExecutedJob
	err := db.QueryRow(ctx, `
		SELECT id, kind, deal_id, agreement_kind, amendment_id, nda_signature_id, listing_id, buyer_id, seller_id, attempts
		  FROM executed_documents
		 WHERE status = 'pending' AND next_attempt_at <= now()
		   AND (COALESCE(cardinality($1::uuid[]), 0) = 0 OR buyer_id = ANY($1) OR seller_id = ANY($1))
		 ORDER BY next_attempt_at, id
		 LIMIT 1 FOR UPDATE SKIP LOCKED`, only).
		Scan(&j.ID, &j.Kind, &j.DealID, &j.AgreementKind, &j.AmendmentID, &j.NDASignatureID, &j.ListingID,
			&j.BuyerID, &j.SellerID, &j.Attempts)
	return j, translate(err)
}

// StartExecutedAttempt counts an attempt and says when the next may start. It is
// committed before the work begins, so a document that takes the whole process
// down still waits longer each time instead of being picked up again at once.
func StartExecutedAttempt(ctx context.Context, db DBTX, id uuid.UUID, next time.Time) error {
	_, err := db.Exec(ctx, `UPDATE executed_documents
		SET attempts = attempts + 1, last_error = 'the attempt did not finish', next_attempt_at = $2
		WHERE id = $1 AND status = 'pending'`, id, next)
	return err
}

// FailExecutedAttempt records why the attempt that was started failed.
func FailExecutedAttempt(ctx context.Context, db DBTX, id uuid.UUID, reason string, next time.Time) error {
	_, err := db.Exec(ctx, `UPDATE executed_documents SET last_error = $2, next_attempt_at = $3
		WHERE id = $1 AND status = 'pending'`, id, reason, next)
	return err
}

// UndoExecutedAttempt takes back an attempt that a shutdown cut short.
func UndoExecutedAttempt(ctx context.Context, db DBTX, id uuid.UUID, at time.Time) error {
	_, err := db.Exec(ctx, `UPDATE executed_documents SET attempts = GREATEST(attempts - 1, 0), last_error = '', next_attempt_at = $2
		WHERE id = $1 AND status = 'pending'`, id, at)
	return err
}

// LockExecutedJob locks a claimed document for its attempt. It reports false
// when another worker has it or it is done.
func LockExecutedJob(ctx context.Context, db DBTX, id uuid.UUID) (bool, error) {
	var found bool
	err := db.QueryRow(ctx, `SELECT true FROM executed_documents WHERE id = $1 AND status = 'pending' FOR UPDATE SKIP LOCKED`, id).Scan(&found)
	if err = translate(err); errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return found, err
}

// DropExecutedJob removes a queued document whose source no longer exists.
func DropExecutedJob(ctx context.Context, db DBTX, id uuid.UUID) error {
	_, err := db.Exec(ctx, `DELETE FROM executed_documents WHERE id = $1 AND status = 'pending'`, id)
	return err
}

// CompleteExecutedJob marks a document ready. It can't change afterwards.
func CompleteExecutedJob(ctx context.Context, db DBTX, id uuid.UUID, title, documentSHA256 string, auditRecorded bool, at time.Time) error {
	_, err := db.Exec(ctx, `UPDATE executed_documents
		SET status = 'ready', title = $2, document_sha256 = $3, audit_recorded = $4, generated_at = $5, last_error = ''
		WHERE id = $1 AND status = 'pending'`, id, title, documentSHA256, auditRecorded, at)
	return err
}

// ExecutedCopy is one party's stored PDF.
type ExecutedCopy struct {
	DocumentID uuid.UUID
	Role       string
	UserID     uuid.UUID
	Filename   string
	StorageKey string
	SizeBytes  int64
	SHA256     string
}

// InsertExecutedCopy stores the record of one party's PDF.
func InsertExecutedCopy(ctx context.Context, db DBTX, c ExecutedCopy) error {
	_, err := db.Exec(ctx, `INSERT INTO executed_copies (document_id, role, user_id, filename, storage_key, size_bytes, sha256)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, c.DocumentID, c.Role, c.UserID, c.Filename, c.StorageKey, c.SizeBytes, c.SHA256)
	return translate(err)
}

// GetExecutedCopy returns userID's own copy of a document. ErrNotFound for
// anyone else: this is the access check for every download.
func GetExecutedCopy(ctx context.Context, db DBTX, documentID, userID uuid.UUID) (ExecutedCopy, error) {
	c := ExecutedCopy{DocumentID: documentID, UserID: userID}
	err := db.QueryRow(ctx, `SELECT role, filename, storage_key, size_bytes, sha256 FROM executed_copies
		WHERE document_id = $1 AND user_id = $2`, documentID, userID).
		Scan(&c.Role, &c.Filename, &c.StorageKey, &c.SizeBytes, &c.SHA256)
	return c, translate(err)
}

// StaffExecutedCopy returns one party's copy of a deal's document, for the
// audited dispute view. ErrNotFound when the document isn't on that deal.
func StaffExecutedCopy(ctx context.Context, db DBTX, dealID, documentID uuid.UUID, role string) (ExecutedCopy, error) {
	c := ExecutedCopy{DocumentID: documentID, Role: role}
	err := db.QueryRow(ctx, `
		SELECT c.user_id, c.filename, c.storage_key, c.size_bytes, c.sha256
		  FROM executed_copies c JOIN executed_documents d ON d.id = c.document_id
		 WHERE c.document_id = $2 AND c.role = $3 AND `+executedOnDealSQL, dealID, documentID, role).
		Scan(&c.UserID, &c.Filename, &c.StorageKey, &c.SizeBytes, &c.SHA256)
	return c, translate(err)
}

// OwnExecutedCopies returns every copy that belongs to the user, for their data export.
func OwnExecutedCopies(ctx context.Context, db DBTX, userID uuid.UUID) ([]ExecutedCopy, error) {
	rows, err := db.Query(ctx, `SELECT document_id, role, user_id, filename, storage_key, size_bytes, sha256
		FROM executed_copies WHERE user_id = $1 ORDER BY created_at, document_id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ExecutedCopy
	for rows.Next() {
		var c ExecutedCopy
		if err := rows.Scan(&c.DocumentID, &c.Role, &c.UserID, &c.Filename, &c.StorageKey, &c.SizeBytes, &c.SHA256); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// executedOnDealSQL matches the documents of deal $1: those signed on the deal,
// and the NDA its buyer signed for the same product.
const executedOnDealSQL = `(d.deal_id = $1 OR (d.kind = 'nda' AND EXISTS (
	SELECT 1 FROM deals dl JOIN listings l ON l.id = dl.listing_id
	 WHERE dl.id = $1 AND l.product_id = d.product_id AND dl.buyer_id = d.buyer_id AND dl.seller_id = d.seller_id)))`

const executedSelect = `
	SELECT d.id, d.kind, d.agreement_kind, d.deal_id, d.nda_signature_id, d.listing_id, d.signed_at, d.generated_at,
	       d.audit_recorded, deals.number,
	       CASE WHEN d.buyer_id = viewer.id THEN 'buyer' ELSE 'seller' END,
	       COALESCE(c.filename, ''), COALESCE(c.size_bytes, 0), COALESCE(c.sha256, ''), c.document_id IS NOT NULL
	  FROM executed_documents d
	  CROSS JOIN LATERAL (VALUES (d.buyer_id), (d.seller_id)) AS viewer(id)
	  LEFT JOIN executed_copies c ON c.document_id = d.id AND c.user_id = viewer.id
	  LEFT JOIN deals ON deals.id = d.deal_id
	 WHERE `

// ExecutedFilter narrows a list. Empty fields don't filter.
type ExecutedFilter struct {
	DealID *uuid.UUID // includes the buyer's NDA for the deal's product
}

// ExecutedDocumentsFor lists the user's own documents, newest signature first.
func ExecutedDocumentsFor(ctx context.Context, db DBTX, userID uuid.UUID, f ExecutedFilter) ([]models.ExecutedDocument, error) {
	return queryExecuted(ctx, db, executedSelect+`($1::uuid IS NULL OR `+executedOnDealSQL+`)
		AND (d.buyer_id = $2 OR d.seller_id = $2) AND viewer.id = $2
		ORDER BY d.signed_at DESC, d.id LIMIT 500`, f.DealID, userID)
}

// StaffExecutedDocuments lists both parties' copies of a deal's documents.
func StaffExecutedDocuments(ctx context.Context, db DBTX, dealID uuid.UUID) ([]models.ExecutedDocument, error) {
	return queryExecuted(ctx, db, executedSelect+executedOnDealSQL+`
		ORDER BY d.signed_at DESC, d.id, viewer.id = d.seller_id LIMIT 500`, dealID)
}

func queryExecuted(ctx context.Context, db DBTX, sql string, args ...any) ([]models.ExecutedDocument, error) {
	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.ExecutedDocument{}
	for rows.Next() {
		var d models.ExecutedDocument
		var number *int64
		var ready bool
		if err := rows.Scan(&d.ID, &d.Kind, &d.AgreementKind, &d.DealID, &d.NDASignatureID, &d.ListingID, &d.SignedAt,
			&d.GeneratedAt, &d.AuditRecorded, &number, &d.Role, &d.Filename, &d.SizeBytes, &d.SHA256, &ready); err != nil {
			return nil, err
		}
		if number != nil {
			d.Reference = DealReference(*number)
		}
		d.Status = models.ExecutedPreparing
		if ready {
			d.Status = models.ExecutedReady
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// SignedAmendment is an applied exclusivity amendment.
func SignedAmendment(ctx context.Context, db DBTX, id uuid.UUID) (models.LOIAmendment, error) {
	var a models.LOIAmendment
	err := db.QueryRow(ctx, `
		SELECT id, exclusivity_ends_at, body, proposed_by, buyer_signed_at, seller_signed_at, buyer_signed_name, seller_signed_name
		  FROM loi_amendments WHERE id = $1 AND applied_at IS NOT NULL`, id).
		Scan(&a.ID, &a.ExclusivityEndsAt, &a.Body, &a.ProposedBy, &a.BuyerSignedAt, &a.SellerSignedAt, &a.BuyerSignedName, &a.SellerSignedName)
	return a, translate(err)
}

// UserDeleted reports whether the account has been anonymised.
func UserDeleted(ctx context.Context, db DBTX, userID uuid.UUID) (bool, error) {
	var deleted bool
	err := db.QueryRow(ctx, `SELECT deleted_at IS NOT NULL FROM users WHERE id = $1`, userID).Scan(&deleted)
	return deleted, translate(err)
}

// AllowLongWork lets this transaction stay open without a query while slow work
// runs, past the pool's usual limit (DB_IDLE_IN_TX_TIMEOUT). The work must have
// a time limit of its own.
func AllowLongWork(ctx context.Context, tx DBTX) error {
	_, err := tx.Exec(ctx, `SET LOCAL idle_in_transaction_session_timeout = '3min'`)
	return err
}
