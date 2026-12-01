package repos

import (
	"context"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// InsertSignatureRecord stores the audit trail of one signature. SignedAt is
// the transaction's time, the same one the signed row is stamped with.
func InsertSignatureRecord(ctx context.Context, db DBTX, r models.SignatureRecord) error {
	_, err := db.Exec(ctx, `
		INSERT INTO signature_records (subject, deal_id, agreement_kind, amendment_id, nda_signature_id, listing_id,
		    signer_id, signer_role, signed_name, ip, user_agent, consent_version, document_text, document_sha256,
		    hash_of, nda_document_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)`,
		r.Subject, r.DealID, r.AgreementKind, r.AmendmentID, r.NDASignatureID, r.ListingID,
		r.SignerID, r.SignerRole, r.SignedName, r.IP, r.UserAgent, r.ConsentVersion, r.DocumentText, r.DocumentSHA256,
		r.HashOf, r.NDADocumentID)
	return err
}

// SignatureFilter picks signature records. Set at least one of DealID,
// NDASignatureID and ListingID; empty fields don't filter.
type SignatureFilter struct {
	Subject        string
	DealID         *uuid.UUID
	AgreementKind  string
	NDASignatureID *uuid.UUID
	ListingID      *uuid.UUID
	IncludeVoided  bool
}

// SignatureRecords returns the matching records, oldest first. Signatures made
// before the audit trail existed have none.
func SignatureRecords(ctx context.Context, db DBTX, f SignatureFilter) ([]models.SignatureRecord, error) {
	out := []models.SignatureRecord{}
	if f.DealID == nil && f.NDASignatureID == nil && f.ListingID == nil {
		return out, nil
	}
	rows, err := db.Query(ctx, `
		SELECT id, subject, deal_id, agreement_kind, amendment_id, nda_signature_id, listing_id, signer_id, signer_role,
		       signed_name, signed_at, ip, user_agent, consent_version, document_text, document_sha256, hash_of,
		       nda_document_id, voided_at, void_reason
		FROM signature_records
		WHERE ($1 = '' OR subject = $1)
		  AND ($2::uuid IS NULL OR deal_id = $2)
		  AND ($3 = '' OR agreement_kind = $3)
		  AND ($4::uuid IS NULL OR nda_signature_id = $4)
		  AND ($5::uuid IS NULL OR listing_id = $5)
		  AND ($6 OR voided_at IS NULL)
		ORDER BY signed_at, id`,
		f.Subject, f.DealID, f.AgreementKind, f.NDASignatureID, f.ListingID, f.IncludeVoided)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r models.SignatureRecord
		if err := rows.Scan(&r.ID, &r.Subject, &r.DealID, &r.AgreementKind, &r.AmendmentID, &r.NDASignatureID, &r.ListingID,
			&r.SignerID, &r.SignerRole, &r.SignedName, &r.SignedAt, &r.IP, &r.UserAgent, &r.ConsentVersion, &r.DocumentText,
			&r.DocumentSHA256, &r.HashOf, &r.NDADocumentID, &r.VoidedAt, &r.VoidReason); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SignedAgreement returns a deal agreement's stored text (kind may be "loi")
// and the audit record of each person who signed it. The letter of intent's
// stored text exists once both have signed.
func SignedAgreement(ctx context.Context, db DBTX, dealID uuid.UUID, kind string) (string, []models.SignatureRecord, error) {
	var body string
	if err := db.QueryRow(ctx, `SELECT body FROM deal_agreements WHERE deal_id = $1 AND kind = $2`, dealID, kind).
		Scan(&body); err != nil {
		return "", nil, translate(err)
	}
	records, err := SignatureRecords(ctx, db, SignatureFilter{
		Subject: models.SignatureDealAgreement, DealID: &dealID, AgreementKind: kind,
	})
	return body, records, err
}

// SignedNDA returns the text stored with an NDA signature and its audit record.
// A seller's own NDA file is read with GetSignedNDADocument.
func SignedNDA(ctx context.Context, db DBTX, ndaSignatureID uuid.UUID) (string, []models.SignatureRecord, error) {
	var text string
	if err := db.QueryRow(ctx, `SELECT agreement_text FROM nda_signatures WHERE id = $1`, ndaSignatureID).
		Scan(&text); err != nil {
		return "", nil, translate(err)
	}
	records, err := SignatureRecords(ctx, db, SignatureFilter{Subject: models.SignatureNDA, NDASignatureID: &ndaSignatureID})
	return text, records, err
}

// VoidDealSignatures marks the records on a deal agreement as no longer
// standing. They are kept.
func VoidDealSignatures(ctx context.Context, db DBTX, dealID uuid.UUID, kind, reason string) error {
	_, err := db.Exec(ctx, `UPDATE signature_records SET voided_at = now(), void_reason = $3
		WHERE deal_id = $1 AND subject = 'deal_agreement' AND agreement_kind = $2 AND voided_at IS NULL`, dealID, kind, reason)
	return err
}

// VoidHandoverSignatures marks a listing's earlier handover signatures as replaced.
func VoidHandoverSignatures(ctx context.Context, db DBTX, listingID uuid.UUID, reason string) error {
	_, err := db.Exec(ctx, `UPDATE signature_records SET voided_at = now(), void_reason = $2
		WHERE listing_id = $1 AND subject = 'handover_contract' AND voided_at IS NULL`, listingID, reason)
	return err
}
