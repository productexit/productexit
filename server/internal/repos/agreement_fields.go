package repos

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// AgreementFieldValue is one stored value for a blank in a deal's agreements.
type AgreementFieldValue struct {
	Key         string
	Value       string
	EnteredBy   *uuid.UUID
	EnteredRole string
	EnteredName *string
	UpdatedAt   time.Time
}

// AgreementFieldValues returns a deal's filled blanks, keyed by field.
func AgreementFieldValues(ctx context.Context, db DBTX, dealID uuid.UUID) (map[string]AgreementFieldValue, error) {
	rows, err := db.Query(ctx, `
		SELECT f.key, f.value, f.entered_by, f.entered_role, u.display_name, f.updated_at
		FROM deal_agreement_fields f LEFT JOIN users u ON u.id = f.entered_by
		WHERE f.deal_id = $1`, dealID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]AgreementFieldValue{}
	for rows.Next() {
		var v AgreementFieldValue
		if err := rows.Scan(&v.Key, &v.Value, &v.EnteredBy, &v.EnteredRole, &v.EnteredName, &v.UpdatedAt); err != nil {
			return nil, err
		}
		out[v.Key] = v
	}
	return out, rows.Err()
}

// SetAgreementFieldValue stores a value; an empty value removes it.
func SetAgreementFieldValue(ctx context.Context, db DBTX, dealID uuid.UUID, key, value string, by uuid.UUID, role string) error {
	if value == "" {
		_, err := db.Exec(ctx, `DELETE FROM deal_agreement_fields WHERE deal_id = $1 AND key = $2`, dealID, key)
		return err
	}
	_, err := db.Exec(ctx, `
		INSERT INTO deal_agreement_fields (deal_id, key, value, entered_by, entered_role)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (deal_id, key) DO UPDATE SET value = EXCLUDED.value, entered_by = EXCLUDED.entered_by,
		    entered_role = EXCLUDED.entered_role, updated_at = now()`, dealID, key, value, by, role)
	return err
}

// DealsBeforeMoney lists deals in the given statuses, oldest first, for the
// agreement reissue. The caller re-checks each under a lock.
func DealsBeforeMoney(ctx context.Context, db DBTX, statuses []string) ([]uuid.UUID, error) {
	rows, err := db.Query(ctx, `SELECT id FROM deals WHERE status = ANY($1) ORDER BY created_at`, statuses)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// NDADocumentCheck is the stored blank check of a custom NDA.
type NDADocumentCheck struct {
	Check       string
	Blanks      []string
	ConfirmedAt *time.Time
}

// GetNDADocumentCheck loads the blank check of a custom NDA.
func GetNDADocumentCheck(ctx context.Context, db DBTX, documentID uuid.UUID) (NDADocumentCheck, error) {
	var c NDADocumentCheck
	err := db.QueryRow(ctx, `SELECT blank_check, blanks, blanks_confirmed_at FROM nda_documents WHERE id = $1`, documentID).
		Scan(&c.Check, &c.Blanks, &c.ConfirmedAt)
	if c.Blanks == nil {
		c.Blanks = []string{}
	}
	return c, translate(err)
}

// SetNDADocumentCheck records the blank check of the product's current custom NDA.
func SetNDADocumentCheck(ctx context.Context, db DBTX, productID uuid.UUID, check string, blanks []string, confirmed bool) error {
	_, err := db.Exec(ctx, `
		UPDATE nda_documents d SET blank_check = $2, blanks = $3,
		    blanks_confirmed_at = CASE WHEN $4::boolean THEN now() END
		FROM products p WHERE p.id = $1 AND d.id = p.nda_document_id`, productID, check, blanks, confirmed)
	return err
}

// ConfirmNDADocumentBlanks records that the seller has seen the blanks found
// in their current custom NDA and wants to use it as it is.
func ConfirmNDADocumentBlanks(ctx context.Context, db DBTX, documentID uuid.UUID) (bool, error) {
	tag, err := db.Exec(ctx, `UPDATE nda_documents SET blanks_confirmed_at = now()
		WHERE id = $1 AND blank_check = 'blanks' AND blanks_confirmed_at IS NULL`, documentID)
	return tag.RowsAffected() == 1, err
}
