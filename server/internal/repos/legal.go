package repos

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// LegalRow is a stored document version.
type LegalRow struct {
	models.LegalVersionRef
	Kind string
	Body string
}

const legalCols = `id, kind, version, body_markdown, effective_at, published_at, requires_reacceptance`

func scanLegal(row interface{ Scan(...any) error }) (LegalRow, error) {
	var r LegalRow
	err := row.Scan(&r.ID, &r.Kind, &r.Version, &r.Body, &r.EffectiveAt, &r.PublishedAt, &r.RequiresReacceptance)
	return r, err
}

// CurrentLegal returns the published version of kind that is in force now.
func CurrentLegal(ctx context.Context, db DBTX, kind string) (LegalRow, error) {
	r, err := scanLegal(db.QueryRow(ctx, `SELECT `+legalCols+` FROM legal_documents
		WHERE kind = $1 AND published_at IS NOT NULL AND effective_at <= now() ORDER BY version DESC LIMIT 1`, kind))
	return r, translate(err)
}

// UpcomingLegal returns the next published version that takes effect later. A
// version lower than the one in force never will (CurrentLegal takes the
// highest), so it isn't upcoming.
func UpcomingLegal(ctx context.Context, db DBTX, kind string) (*models.LegalVersionRef, error) {
	r, err := scanLegal(db.QueryRow(ctx, `SELECT `+legalCols+` FROM legal_documents
		WHERE kind = $1 AND published_at IS NOT NULL AND effective_at > now()
		  AND version > COALESCE((SELECT max(version) FROM legal_documents
			WHERE kind = $1 AND published_at IS NOT NULL AND effective_at <= now()), 0)
		ORDER BY version LIMIT 1`, kind))
	if err := translate(err); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &r.LegalVersionRef, nil
}

// LegalVersion returns one published version.
func LegalVersion(ctx context.Context, db DBTX, kind string, version int) (LegalRow, error) {
	r, err := scanLegal(db.QueryRow(ctx, `SELECT `+legalCols+` FROM legal_documents
		WHERE kind = $1 AND version = $2 AND published_at IS NOT NULL`, kind, version))
	return r, translate(err)
}

// LegalByID returns a version, draft or published.
func LegalByID(ctx context.Context, db DBTX, id uuid.UUID) (LegalRow, error) {
	r, err := scanLegal(db.QueryRow(ctx, `SELECT `+legalCols+` FROM legal_documents WHERE id = $1`, id))
	return r, translate(err)
}

// LockLegal is LegalByID with the row locked, so a save waits.
func LockLegal(ctx context.Context, tx DBTX, id uuid.UUID) (LegalRow, error) {
	r, err := scanLegal(tx.QueryRow(ctx, `SELECT `+legalCols+` FROM legal_documents WHERE id = $1 FOR UPDATE`, id))
	return r, translate(err)
}

// LegalVersions lists a kind's published versions, newest first.
func LegalVersions(ctx context.Context, db DBTX, kind string) ([]models.LegalVersionRef, error) {
	rows, err := db.Query(ctx, `SELECT id, version, effective_at, published_at, requires_reacceptance FROM legal_documents
		WHERE kind = $1 AND published_at IS NOT NULL ORDER BY version DESC`, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.LegalVersionRef{}
	for rows.Next() {
		var v models.LegalVersionRef
		if err := rows.Scan(&v.ID, &v.Version, &v.EffectiveAt, &v.PublishedAt, &v.RequiresReacceptance); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// AllLegal lists every version, drafts first, for the admin screen.
func AllLegal(ctx context.Context, db DBTX) ([]LegalRow, error) {
	rows, err := db.Query(ctx, `SELECT `+legalCols+` FROM legal_documents ORDER BY kind, (published_at IS NULL) DESC, version DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LegalRow
	for rows.Next() {
		r, err := scanLegal(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SaveLegalDraft creates or replaces the draft for a kind.
func SaveLegalDraft(ctx context.Context, db DBTX, kind, body string, effective time.Time, reaccept bool, by uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `
		INSERT INTO legal_documents (kind, version, body_markdown, effective_at, requires_reacceptance, created_by)
		VALUES ($1, COALESCE((SELECT max(version) FROM legal_documents WHERE kind = $1), 0) + 1, $2, $3, $4, $5)
		ON CONFLICT (kind) WHERE published_at IS NULL
		DO UPDATE SET body_markdown = EXCLUDED.body_markdown, effective_at = EXCLUDED.effective_at,
		              requires_reacceptance = EXCLUDED.requires_reacceptance, created_by = EXCLUDED.created_by
		RETURNING id`, kind, body, effective, reaccept, by).Scan(&id)
	return id, translate(err)
}

// PublishLegal publishes a draft. ErrNotFound if it isn't one.
func PublishLegal(ctx context.Context, db DBTX, id uuid.UUID) error {
	tag, err := db.Exec(ctx, `UPDATE legal_documents SET published_at = now() WHERE id = $1 AND published_at IS NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteLegalDraft removes an unpublished draft.
func DeleteLegalDraft(ctx context.Context, db DBTX, id uuid.UUID) error {
	tag, err := db.Exec(ctx, `DELETE FROM legal_documents WHERE id = $1 AND published_at IS NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// AcceptLegal records that a user accepted a document. It is idempotent.
func AcceptLegal(ctx context.Context, db DBTX, userID, documentID uuid.UUID, ip, userAgent string) error {
	_, err := db.Exec(ctx, `INSERT INTO legal_acceptances (user_id, document_id, ip, user_agent) VALUES ($1, $2, $3, $4)
		ON CONFLICT DO NOTHING`, userID, documentID, ip, userAgent)
	return err
}

// PendingLegalFor lists the in-force documents that require re-acceptance and
// that the user hasn't accepted (this version or a later one).
func PendingLegalFor(ctx context.Context, db DBTX, userID uuid.UUID) ([]models.PendingLegal, error) {
	rows, err := db.Query(ctx, `
		SELECT d.id, d.kind, d.version, d.effective_at FROM legal_documents d
		WHERE d.kind IN ('terms', 'privacy') AND d.published_at IS NOT NULL AND d.effective_at <= now() AND d.requires_reacceptance
		  AND NOT EXISTS (SELECT 1 FROM legal_acceptances a JOIN legal_documents ad ON ad.id = a.document_id
		                  WHERE a.user_id = $1 AND ad.kind = d.kind AND ad.version >= d.version)
		  AND d.version = (SELECT max(version) FROM legal_documents x WHERE x.kind = d.kind AND x.published_at IS NOT NULL
		                   AND x.effective_at <= now() AND x.requires_reacceptance)
		ORDER BY d.kind`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.PendingLegal{}
	for rows.Next() {
		var p models.PendingLegal
		if err := rows.Scan(&p.ID, &p.Kind, &p.Version, &p.EffectiveAt); err != nil {
			return nil, err
		}
		p.Title = models.LegalTitle(p.Kind)
		out = append(out, p)
	}
	return out, rows.Err()
}

// QueueTermsUpdated writes the advance-notice email and bell notification for
// every active user (not suspended, not deleted), in one statement. The dedupe key makes it safe to repeat.
func QueueTermsUpdated(ctx context.Context, db DBTX, doc LegalRow, title, effective string) (int64, error) {
	tag, err := db.Exec(ctx, `
		INSERT INTO email_outbox (user_id, template_key, data, dedupe_key, status)
		SELECT u.id, 'terms_updated',
		       jsonb_build_object('Document', $2::text, 'Effective', $3::text, 'Path', '/legal/' || $4::text),
		       'terms_updated:' || $1::text || ':' || u.id::text, 'pending'
		FROM users u WHERE u.suspended_at IS NULL AND u.deleted_at IS NULL
		ON CONFLICT (dedupe_key) DO NOTHING`, doc.ID, title, effective, models.LegalSlug(doc.Kind))
	if err != nil {
		return 0, err
	}
	n := tag.RowsAffected()
	_, err = db.Exec(ctx, `
		INSERT INTO notifications (user_id, kind, title, body, link)
		SELECT o.user_id, 'terms_updated', $2::text, 'Takes effect ' || $3::text || '.', '/legal/' || $4::text
		FROM email_outbox o WHERE o.dedupe_key LIKE 'terms_updated:' || $1::text || ':%'
		  AND o.created_at > now() - interval '1 minute'`, doc.ID, "Updated "+title, effective, models.LegalSlug(doc.Kind))
	return n, err
}
