package repos

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// ndaHidesSQL is true when product p keeps section confidential. section is a
// models constant, never user input.
func ndaHidesSQL(section string) string {
	return `(p.nda_mode <> 'none' AND '` + section + `' = ANY(p.nda_hidden))`
}

// ndaUnlockedSQL is true when the user in placeholder viewer may see all of
// product p on listing l: the owner, an approved signer, or a deal party.
func ndaUnlockedSQL(viewer string) string {
	return `(p.owner_id = ` + viewer + `
	  OR EXISTS (SELECT 1 FROM nda_signatures ns
	             WHERE ns.product_id = p.id AND ns.signer_id = ` + viewer + ` AND ns.status = 'approved')
	  OR EXISTS (SELECT 1 FROM deals dd
	             WHERE dd.listing_id = l.id AND (dd.buyer_id = ` + viewer + ` OR dd.seller_id = ` + viewer + `)
	               AND dd.status NOT IN ('cancelled', 'refunded')))`
}

// listingNameSQL is product p's name as the user in placeholder viewer may
// see it: a placeholder while its identity is confidential to them.
func listingNameSQL(viewer string) string {
	return `(CASE WHEN ` + ndaHidesSQL(models.NDASectionIdentity) + ` AND NOT ` + ndaUnlockedSQL(viewer) +
		` THEN '` + models.ConfidentialName + `' ELSE p.name END)`
}

// sellerHiddenSQL is true while product p's NDA hides who its seller is from
// the user in placeholder viewer. They are then ConfidentialSeller, with the
// listing's id in place of their account's. Only for a viewer on the buyer's side.
func sellerHiddenSQL(viewer string) string {
	return `(` + ndaHidesSQL(models.NDASectionSeller) + ` AND NOT ` + ndaUnlockedSQL(viewer) + `)`
}

// GetNDASettings returns a product's NDA mode, hidden sections and document.
func GetNDASettings(ctx context.Context, db DBTX, productID uuid.UUID) (models.NDASettings, error) {
	var s models.NDASettings
	err := db.QueryRow(ctx, `SELECT nda_mode, nda_hidden, nda_document_id FROM products WHERE id = $1`, productID).
		Scan(&s.Mode, &s.Hidden, &s.DocumentID)
	if s.Hidden == nil {
		s.Hidden = []string{}
	}
	return s, translate(err)
}

// SetNDASettings saves the mode and hidden sections.
func SetNDASettings(ctx context.Context, db DBTX, productID uuid.UUID, mode string, hidden []string) error {
	_, err := db.Exec(ctx, `UPDATE products SET nda_mode = $2, nda_hidden = $3, updated_at = now() WHERE id = $1`,
		productID, mode, hidden)
	return err
}

// ReplaceNDADocument stores a new custom NDA as the product's current one and
// deletes earlier versions nobody has signed.
func ReplaceNDADocument(ctx context.Context, db DBTX, productID uuid.UUID, filename, contentType string, data []byte) error {
	sum := sha256.Sum256(data)
	var id uuid.UUID
	if err := db.QueryRow(ctx, `
		INSERT INTO nda_documents (product_id, filename, content_type, data, sha256)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		productID, filename, contentType, data, hex.EncodeToString(sum[:])).Scan(&id); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `UPDATE products SET nda_document_id = $2, updated_at = now() WHERE id = $1`, productID, id); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `
		DELETE FROM nda_documents d WHERE d.product_id = $1 AND d.id <> $2
		AND NOT EXISTS (SELECT 1 FROM nda_signatures s WHERE s.document_id = d.id)`, productID, id)
	return err
}

// NDADocument is a stored custom NDA.
type NDADocument struct {
	ID          uuid.UUID
	Filename    string
	ContentType string
	SHA256      string
	Data        []byte
}

// GetNDADocument loads a custom NDA with its bytes.
func GetNDADocument(ctx context.Context, db DBTX, id uuid.UUID) (NDADocument, error) {
	d := NDADocument{ID: id}
	err := db.QueryRow(ctx, `SELECT filename, content_type, sha256, data FROM nda_documents WHERE id = $1`, id).
		Scan(&d.Filename, &d.ContentType, &d.SHA256, &d.Data)
	return d, translate(err)
}

// NDADocumentName returns a custom NDA's file name.
func NDADocumentName(ctx context.Context, db DBTX, id uuid.UUID) (string, error) {
	var name string
	err := db.QueryRow(ctx, `SELECT filename FROM nda_documents WHERE id = $1`, id).Scan(&name)
	return name, translate(err)
}

// NDADocumentHash returns the SHA-256 of a custom NDA's file.
func NDADocumentHash(ctx context.Context, db DBTX, id uuid.UUID) (string, error) {
	var sum string
	err := db.QueryRow(ctx, `SELECT sha256 FROM nda_documents WHERE id = $1`, id).Scan(&sum)
	return sum, translate(err)
}

// LockProductNDA holds a product's NDA settings until the caller's transaction
// ends. The seller's changes lock the product row (LockProductOwner), so they
// wait; other buyers signing at the same time don't.
func LockProductNDA(ctx context.Context, db DBTX, productID uuid.UUID) error {
	_, err := db.Exec(ctx, `SELECT 1 FROM products WHERE id = $1 FOR SHARE`, productID)
	return err
}

// NDAStatusFor returns the user's signature status on a product, or
// models.NDAStatusNone when they haven't signed.
func NDAStatusFor(ctx context.Context, db DBTX, productID, userID uuid.UUID) (string, error) {
	var status string
	err := db.QueryRow(ctx, `SELECT status FROM nda_signatures WHERE product_id = $1 AND signer_id = $2`,
		productID, userID).Scan(&status)
	if errors.Is(translate(err), ErrNotFound) {
		return models.NDAStatusNone, nil
	}
	return status, translate(err)
}

// PendingNDACount counts signatures awaiting the owner's decision on a product.
func PendingNDACount(ctx context.Context, db DBTX, productID uuid.UUID) (int, error) {
	var n int
	err := db.QueryRow(ctx, `SELECT count(*) FROM nda_signatures s
		JOIN products p ON p.id = s.product_id JOIN listings l ON l.id = s.listing_id
		WHERE s.product_id = $1 AND s.status = 'pending' AND `+listedBySQL+` = p.owner_id`,
		productID).Scan(&n)
	return n, err
}

// NewNDASignature is a buyer's signature.
type NewNDASignature struct {
	ProductID     uuid.UUID
	ListingID     uuid.UUID
	SignerID      uuid.UUID
	Kind          string
	DocumentID    *uuid.UUID
	AgreementText string
	SignedName    string
}

// CreateNDASignature stores a pending signature. ErrConflict if the buyer
// already signed for this product.
func CreateNDASignature(ctx context.Context, db DBTX, s NewNDASignature) (uuid.UUID, time.Time, error) {
	var id uuid.UUID
	var at time.Time
	err := db.QueryRow(ctx, `
		INSERT INTO nda_signatures (product_id, listing_id, signer_id, kind, document_id, agreement_text, signed_name)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id, signed_at`,
		s.ProductID, s.ListingID, s.SignerID, s.Kind, s.DocumentID, s.AgreementText, s.SignedName).Scan(&id, &at)
	return id, at, translate(err)
}

const ndaSignatureSelect = `
	SELECT s.id, s.product_id, p.name, s.listing_id, s.kind, COALESCE(d.filename, ''), s.agreement_text,
	       s.signed_name, s.status, s.signed_at, s.decided_at,
	       u.id, u.display_name, u.headline, u.about, u.expertise, u.avatar_file, u.updated_at, u.created_at,
	       u.kyc_status, u.background_check_status,
	       (SELECT count(*)::int FROM deals bd WHERE bd.buyer_id = u.id AND bd.status = 'completed')
	FROM nda_signatures s
	JOIN products p ON p.id = s.product_id
	JOIN listings l ON l.id = s.listing_id
	JOIN users u ON u.id = s.signer_id
	LEFT JOIN nda_documents d ON d.id = s.document_id`

func scanNDASignature(row scanner) (models.NDASignature, error) {
	var s models.NDASignature
	var avatarFile, kyc, background string
	var updated time.Time
	err := row.Scan(&s.ID, &s.ProductID, &s.ProductName, &s.ListingID, &s.Kind, &s.DocumentName, &s.AgreementText,
		&s.SignedName, &s.Status, &s.SignedAt, &s.DecidedAt,
		&s.Signer.ID, &s.Signer.DisplayName, &s.Signer.Headline, &s.Signer.About, &s.Signer.Expertise, &avatarFile, &updated,
		&s.Signer.MemberSince, &kyc, &background, &s.Signer.ProductsBought)
	s.Signer.AvatarURL = models.AvatarURL(s.Signer.ID, avatarFile, updated)
	s.Signer.IdentityVerified = kyc == models.KYCVerified
	s.Signer.BackgroundClear = background == models.BackgroundClear
	if s.Signer.Expertise == nil {
		s.Signer.Expertise = []string{}
	}
	return s, err
}

// NDASignaturesForSeller lists signatures on the listings the seller made: pending
// first, then newest first.
func NDASignaturesForSeller(ctx context.Context, db DBTX, ownerID uuid.UUID) ([]models.NDASignature, error) {
	rows, err := db.Query(ctx, ndaSignatureSelect+`
		WHERE `+listedBySQL+` = $1
		ORDER BY (s.status = 'pending') DESC, s.signed_at DESC
		LIMIT 500`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.NDASignature{}
	for rows.Next() {
		s, err := scanNDASignature(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// GetNDASignatureForSeller loads one signature on a listing the seller made,
// locking it when lock is set. ErrNotFound for anyone else's.
func GetNDASignatureForSeller(ctx context.Context, db DBTX, id, ownerID uuid.UUID, lock bool) (models.NDASignature, error) {
	q := ndaSignatureSelect + ` WHERE s.id = $1 AND ` + listedBySQL + ` = $2`
	if lock {
		q += ` FOR UPDATE OF s`
	}
	s, err := scanNDASignature(db.QueryRow(ctx, q, id, ownerID))
	return s, translate(err)
}

// SetNDASignatureStatus records the seller's decision.
func SetNDASignatureStatus(ctx context.Context, db DBTX, id uuid.UUID, status string) error {
	_, err := db.Exec(ctx, `UPDATE nda_signatures SET status = $2, decided_at = now() WHERE id = $1`, id, status)
	return err
}

// GetSignedNDADocument loads the custom document a signature refers to.
func GetSignedNDADocument(ctx context.Context, db DBTX, signatureID uuid.UUID) (NDADocument, error) {
	var docID *uuid.UUID
	if err := db.QueryRow(ctx, `SELECT document_id FROM nda_signatures WHERE id = $1`, signatureID).Scan(&docID); err != nil {
		return NDADocument{}, translate(err)
	}
	if docID == nil {
		return NDADocument{}, ErrNotFound
	}
	return GetNDADocument(ctx, db, *docID)
}

// ListingNameFor returns a listing's name as the user may see it.
func ListingNameFor(ctx context.Context, db DBTX, listingID, userID uuid.UUID) (string, error) {
	var name string
	err := db.QueryRow(ctx, `SELECT `+listingNameSQL("$2")+`
		FROM listings l JOIN products p ON p.id = l.product_id WHERE l.id = $1`, listingID, userID).Scan(&name)
	return name, translate(err)
}

// NDAGate is what signing a listing's NDA needs to know.
type NDAGate struct {
	ListingID               uuid.UUID
	ListingStatus           string
	ProductID               uuid.UUID
	ProductName             string
	SellerID                uuid.UUID
	SellerName              string
	SellerEmail             string
	Settings                models.NDASettings
	AskingPriceCents        int64
	Currency                string
	RequireVerifiedIdentity bool
	RequireProofOfFunds     bool
}

// GetNDAGate loads a public listing's NDA settings and seller. Draft, sold and
// withdrawn listings are ErrNotFound, as on the listing page.
func GetNDAGate(ctx context.Context, db DBTX, listingID uuid.UUID) (NDAGate, error) {
	g := NDAGate{ListingID: listingID}
	err := db.QueryRow(ctx, `
		SELECT l.status, p.id, p.name, u.id, u.display_name, u.email, p.nda_mode, p.nda_hidden, p.nda_document_id,
		       l.asking_price_cents, l.currency, l.require_verified_identity, l.require_proof_of_funds
		FROM listings l
		JOIN products p ON p.id = l.product_id
		JOIN users u ON u.id = p.owner_id
		WHERE l.id = $1 AND l.status IN ('published', 'under_offer', 'ended')`, listingID).
		Scan(&g.ListingStatus, &g.ProductID, &g.ProductName, &g.SellerID, &g.SellerName, &g.SellerEmail,
			&g.Settings.Mode, &g.Settings.Hidden, &g.Settings.DocumentID,
			&g.AskingPriceCents, &g.Currency, &g.RequireVerifiedIdentity, &g.RequireProofOfFunds)
	return g, translate(err)
}
