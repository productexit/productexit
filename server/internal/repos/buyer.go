package repos

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// GetBuyerProfile loads the owner's buyer profile. ErrNotFound when they have none.
func GetBuyerProfile(ctx context.Context, db DBTX, userID uuid.UUID) (models.BuyerProfile, error) {
	var p models.BuyerProfile
	err := db.QueryRow(ctx, `
		SELECT buyer_type, company_name, about, budget_min_cents, budget_max_cents, currency,
		       categories, business_models, min_mrr_cents, max_mrr_cents, acquisitions_count_self_reported,
		       linkedin_url, website_url, updated_at, open_to_invitations
		FROM buyer_profiles WHERE user_id = $1`, userID).Scan(
		&p.BuyerType, &p.CompanyName, &p.About, &p.BudgetMinCents, &p.BudgetMaxCents, &p.Currency,
		&p.Categories, &p.BusinessModels, &p.MinMRRCents, &p.MaxMRRCents, &p.AcquisitionsCount,
		&p.LinkedInURL, &p.WebsiteURL, &p.UpdatedAt, &p.OpenToInvitations)
	if err != nil {
		return p, translate(err)
	}
	p.Saved = true
	p.Currency = strings.TrimSpace(p.Currency)
	p.Finish()
	return p, nil
}

// BuyerProfileRow is a profile ready to store. The service has already validated it.
type BuyerProfileRow struct {
	BuyerType         string
	CompanyName       string
	About             string
	BudgetMinCents    *int64
	BudgetMaxCents    *int64
	Currency          string
	Categories        []string
	BusinessModels    []string
	MinMRRCents       *int64
	MaxMRRCents       *int64
	AcquisitionsCount *int
	LinkedInURL       string
	WebsiteURL        string
	// OpenToInvitations nil keeps the stored choice (on for a new profile).
	OpenToInvitations *bool
}

// UpsertBuyerProfile inserts or replaces the owner's buyer profile.
func UpsertBuyerProfile(ctx context.Context, db DBTX, userID uuid.UUID, r BuyerProfileRow) error {
	_, err := db.Exec(ctx, `
		INSERT INTO buyer_profiles (
		    user_id, buyer_type, company_name, about, budget_min_cents, budget_max_cents, currency,
		    categories, business_models, min_mrr_cents, max_mrr_cents, acquisitions_count_self_reported,
		    linkedin_url, website_url, open_to_invitations)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,COALESCE($15::boolean, true))
		ON CONFLICT (user_id) DO UPDATE SET
		    buyer_type = EXCLUDED.buyer_type,
		    company_name = EXCLUDED.company_name,
		    about = EXCLUDED.about,
		    budget_min_cents = EXCLUDED.budget_min_cents,
		    budget_max_cents = EXCLUDED.budget_max_cents,
		    currency = EXCLUDED.currency,
		    categories = EXCLUDED.categories,
		    business_models = EXCLUDED.business_models,
		    min_mrr_cents = EXCLUDED.min_mrr_cents,
		    max_mrr_cents = EXCLUDED.max_mrr_cents,
		    acquisitions_count_self_reported = EXCLUDED.acquisitions_count_self_reported,
		    linkedin_url = EXCLUDED.linkedin_url,
		    website_url = EXCLUDED.website_url,
		    open_to_invitations = COALESCE($15::boolean, buyer_profiles.open_to_invitations),
		    updated_at = now()`,
		userID, r.BuyerType, r.CompanyName, r.About, r.BudgetMinCents, r.BudgetMaxCents, r.Currency,
		r.Categories, r.BusinessModels, r.MinMRRCents, r.MaxMRRCents, r.AcquisitionsCount,
		r.LinkedInURL, r.WebsiteURL, r.OpenToInvitations)
	return err
}

// PublicBuyer loads the buyer section of a public profile. Nil when there is no profile.
func PublicBuyer(ctx context.Context, db DBTX, userID uuid.UUID) (*models.PublicBuyer, error) {
	var p models.PublicBuyer
	var tier *string
	err := db.QueryRow(ctx, `
		SELECT bp.buyer_type, bp.company_name, bp.about, bp.budget_min_cents, bp.budget_max_cents, bp.currency,
		       bp.categories, bp.business_models, bp.min_mrr_cents, bp.max_mrr_cents,
		       bp.acquisitions_count_self_reported, bp.linkedin_url, bp.website_url,
		       (SELECT pf.tier FROM proof_of_funds pf
		         WHERE pf.user_id = bp.user_id AND pf.status = 'verified' AND pf.expires_at > now()
		         ORDER BY pf.expires_at DESC LIMIT 1)
		FROM buyer_profiles bp WHERE bp.user_id = $1`, userID).Scan(
		&p.BuyerType, &p.CompanyName, &p.About, &p.BudgetMinCents, &p.BudgetMaxCents, &p.Currency,
		&p.Categories, &p.BusinessModels, &p.MinMRRCents, &p.MaxMRRCents,
		&p.AcquisitionsCount, &p.LinkedInURL, &p.WebsiteURL, &tier)
	if err != nil {
		if errors.Is(translate(err), ErrNotFound) {
			return nil, nil
		}
		return nil, translate(err)
	}
	p.Currency = strings.TrimSpace(p.Currency)
	if tier != nil {
		p.ProofOfFunds = true
		p.ProofTier = *tier
	}
	p.Finish()
	return &p, nil
}

// BuyerOfferCount is how many offers this person has proposed.
func BuyerOfferCount(ctx context.Context, db DBTX, userID uuid.UUID) (int, error) {
	var n int
	err := db.QueryRow(ctx, `
		SELECT count(*)::int FROM offers WHERE buyer_id = $1 AND proposed_by = 'buyer'`, userID).Scan(&n)
	return n, err
}

// ProofState is the buyer's current proof: a live verification, plus whether a new one is in review.
func ProofState(ctx context.Context, db DBTX, userID uuid.UUID) (models.ProofState, error) {
	var st models.ProofState
	st.Status = models.ProofNone
	rows, err := db.Query(ctx, `
		SELECT status, COALESCE(tier, ''), rejection_reason, expires_at
		FROM proof_of_funds
		WHERE user_id = $1 AND status IN ('pending', 'verified', 'rejected', 'expired')
		ORDER BY created_at DESC
		LIMIT 5`, userID)
	if err != nil {
		return st, err
	}
	defer rows.Close()
	type row struct {
		status, tier, reason string
		expires              *time.Time
	}
	var latest []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.status, &r.tier, &r.reason, &r.expires); err != nil {
			return st, err
		}
		latest = append(latest, r)
	}
	if err := rows.Err(); err != nil {
		return st, err
	}
	var verified *row
	var rejected *row
	for i := range latest {
		r := &latest[i]
		switch r.status {
		case models.ProofPending:
			st.Pending = true
		case models.ProofVerified:
			if r.expires != nil && r.expires.After(time.Now()) && verified == nil {
				verified = r
			}
		case models.ProofRejected:
			if rejected == nil {
				rejected = r
			}
		}
	}
	switch {
	case verified != nil:
		st.Status = models.ProofVerified
		st.Tier = verified.tier
		st.ExpiresAt = verified.expires
	case st.Pending:
		st.Status = models.ProofPending
	case rejected != nil:
		st.Status = models.ProofRejected
		st.RejectionReason = rejected.reason
	case len(latest) > 0 && latest[0].status == models.ProofExpired:
		st.Status = models.ProofExpired
		st.Tier = latest[0].tier
	}
	return st, nil
}

// VerifiedTier is the buyer's current tier, or empty when none is in force.
func VerifiedTier(ctx context.Context, db DBTX, userID uuid.UUID) (string, error) {
	var tier string
	err := db.QueryRow(ctx, `
		SELECT tier FROM proof_of_funds
		WHERE user_id = $1 AND status = 'verified' AND expires_at > now()
		ORDER BY expires_at DESC LIMIT 1`, userID).Scan(&tier)
	if errors.Is(translate(err), ErrNotFound) {
		return "", nil
	}
	return tier, translate(err)
}

// BuyerSummaries loads seller-facing cards for the given users. Missing ids are absent.
func BuyerSummaries(ctx context.Context, db DBTX, ids []uuid.UUID) (map[uuid.UUID]models.BuyerSummary, error) {
	out := map[uuid.UUID]models.BuyerSummary{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := db.Query(ctx, `
		SELECT u.id, u.display_name, u.avatar_file, u.updated_at, u.created_at,
		       u.kyc_status = 'verified', u.background_check_status = 'clear',
		       COALESCE(bp.buyer_type, ''), bp.budget_min_cents, bp.budget_max_cents,
		       COALESCE(NULLIF(btrim(bp.currency), ''), 'USD'),
		       (SELECT count(*)::int FROM deals d WHERE d.buyer_id = u.id AND d.status = 'completed'),
		       (SELECT round(10000.0 * count(*) FILTER (WHERE replied) / NULLIF(count(*) FILTER (WHERE inbound), 0))::int
		          FROM (
		            SELECT
		              EXISTS (SELECT 1 FROM conversation_messages m
		                       WHERE m.conversation_id = c.id AND m.sender_id <> u.id AND m.removed_at IS NULL) AS inbound,
		              EXISTS (SELECT 1 FROM conversation_messages mine
		                       WHERE mine.conversation_id = c.id AND mine.sender_id = u.id AND mine.removed_at IS NULL
		                         AND mine.created_at > (
		                           SELECT min(m.created_at) FROM conversation_messages m
		                            WHERE m.conversation_id = c.id AND m.sender_id <> u.id AND m.removed_at IS NULL
		                         )) AS replied
		            FROM conversations c
		            WHERE c.buyer_id = u.id OR c.seller_id = u.id
		          ) threads),
		       (SELECT pf.tier FROM proof_of_funds pf
		         WHERE pf.user_id = u.id AND pf.status = 'verified' AND pf.expires_at > now()
		         ORDER BY pf.expires_at DESC LIMIT 1),
		       `+ratingAvgSQL("u.id")+`, `+ratingCountSQL("u.id")+`,
		       EXISTS (SELECT 1 FROM entitlements e WHERE e.user_id = u.id AND e.subject_type = 'user'
		         AND e.subject_id = u.id AND `+grantsSQL("$2")+` AND `+activeEntitlementSQL+`)
		FROM users u
		LEFT JOIN buyer_profiles bp ON bp.user_id = u.id
		WHERE u.id = ANY($1)`, ids, models.BuyerPro)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var s models.BuyerSummary
		var avatar string
		var updated time.Time
		var tier *string
		if err := rows.Scan(&s.ID, &s.DisplayName, &avatar, &updated, &s.MemberSince,
			&s.IdentityVerified, &s.BackgroundClear,
			&s.BuyerType, &s.BudgetMinCents, &s.BudgetMaxCents, &s.Currency,
			&s.Acquisitions, &s.ResponseRateBps, &tier, &s.RatingAverage, &s.RatingCount, &s.ProBuyer); err != nil {
			return nil, err
		}
		s.AvatarURL = models.AvatarURL(s.ID, avatar, updated)
		if tier != nil {
			s.ProofOfFunds = true
			s.ProofTier = *tier
		}
		out[s.ID] = s
	}
	return out, rows.Err()
}

// ProofDocument is a stored statement.
type ProofDocument struct {
	Filename    string
	ContentType string
	Data        []byte
}

// SaveProofDocument stores a statement and a pending review, replacing an
// earlier pending one for the same buyer.
func SaveProofDocument(ctx context.Context, db DBTX, userID uuid.UUID, filename, contentType string, data []byte) (uuid.UUID, error) {
	var docID uuid.UUID
	if err := db.QueryRow(ctx, `
		INSERT INTO proof_documents (user_id, filename, content_type, data)
		VALUES ($1, $2, $3, $4) RETURNING id`, userID, filename, contentType, data).Scan(&docID); err != nil {
		return uuid.Nil, err
	}
	var proofID uuid.UUID
	err := db.QueryRow(ctx, `
		INSERT INTO proof_of_funds (user_id, method, status, document_id)
		VALUES ($1, 'document', 'pending', $2)
		ON CONFLICT (user_id) WHERE status = 'pending'
		DO UPDATE SET document_id = EXCLUDED.document_id, created_at = now()
		RETURNING id`, userID, docID).Scan(&proofID)
	if err != nil {
		return uuid.Nil, err
	}
	// The replaced file is no longer referenced. Drop it.
	_, err = db.Exec(ctx, `
		DELETE FROM proof_documents d
		WHERE d.user_id = $1 AND d.id <> $2
		  AND NOT EXISTS (SELECT 1 FROM proof_of_funds p WHERE p.document_id = d.id)`, userID, docID)
	return proofID, err
}

// AdminProofs lists statements, pending first.
func AdminProofs(ctx context.Context, db DBTX, status string) ([]models.AdminProof, error) {
	q := `
		SELECT p.id, u.id, u.display_name, u.email, p.method, p.status, COALESCE(p.tier, ''),
		       p.rejection_reason, COALESCE(d.filename, ''), p.document_id IS NOT NULL,
		       p.created_at, p.reviewed_at, p.expires_at
		FROM proof_of_funds p
		JOIN users u ON u.id = p.user_id
		LEFT JOIN proof_documents d ON d.id = p.document_id`
	args := []any{}
	if status != "" {
		q += ` WHERE p.status = $1`
		args = append(args, status)
	}
	q += ` ORDER BY (p.status = 'pending') DESC, p.created_at DESC LIMIT 200`
	rows, err := db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.AdminProof{}
	for rows.Next() {
		var p models.AdminProof
		if err := rows.Scan(&p.ID, &p.UserID, &p.DisplayName, &p.Email, &p.Method, &p.Status, &p.Tier,
			&p.RejectionReason, &p.Filename, &p.HasDocument, &p.CreatedAt, &p.ReviewedAt, &p.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// AdminProofDocument loads a statement for an admin. ErrNotFound when it was already deleted.
func AdminProofDocument(ctx context.Context, db DBTX, proofID uuid.UUID) (ProofDocument, error) {
	var d ProofDocument
	err := db.QueryRow(ctx, `
		SELECT d.filename, d.content_type, d.data
		FROM proof_of_funds p
		JOIN proof_documents d ON d.id = p.document_id
		WHERE p.id = $1`, proofID).Scan(&d.Filename, &d.ContentType, &d.Data)
	return d, translate(err)
}

// ProofForReview locks one proof row.
type ProofForReview struct {
	ID     uuid.UUID
	UserID uuid.UUID
	Status string
}

// LockProof locks a proof of funds row.
func LockProof(ctx context.Context, db DBTX, id uuid.UUID) (ProofForReview, error) {
	var p ProofForReview
	err := db.QueryRow(ctx, `
		SELECT id, user_id, status FROM proof_of_funds WHERE id = $1 FOR UPDATE`, id).
		Scan(&p.ID, &p.UserID, &p.Status)
	return p, translate(err)
}

// VerifyProof records an admin's approval. The tier expires 90 days later.
func VerifyProof(ctx context.Context, db DBTX, id, reviewer uuid.UUID, tier string, expires time.Time) error {
	_, err := db.Exec(ctx, `
		UPDATE proof_of_funds
		SET status = 'verified', tier = $2, reviewed_by = $3, reviewed_at = now(),
		    expires_at = $4, rejection_reason = '', expiry_notice_at = NULL
		WHERE id = $1`, id, tier, reviewer, expires)
	return err
}

// RejectProof records an admin's rejection.
func RejectProof(ctx context.Context, db DBTX, id, reviewer uuid.UUID, reason string) error {
	_, err := db.Exec(ctx, `
		UPDATE proof_of_funds
		SET status = 'rejected', tier = NULL, reviewed_by = $2, reviewed_at = now(),
		    expires_at = NULL, rejection_reason = $3
		WHERE id = $1`, id, reviewer, reason)
	return err
}

// ProofNotice is a verified tier that should get its 7-day warning.
type ProofNotice struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	Tier      string
	ExpiresAt time.Time
}

// ClaimExpiryNotices locks verified tiers inside the warning window that have not been emailed.
func ClaimExpiryNotices(ctx context.Context, db DBTX, limit int) ([]ProofNotice, error) {
	rows, err := db.Query(ctx, `
		SELECT id, user_id, tier, expires_at
		FROM proof_of_funds
		WHERE status = 'verified' AND expiry_notice_at IS NULL
		  AND expires_at > now() AND expires_at <= now() + interval '7 days'
		ORDER BY expires_at
		LIMIT $1
		FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ProofNotice{}
	for rows.Next() {
		var n ProofNotice
		if err := rows.Scan(&n.ID, &n.UserID, &n.Tier, &n.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// MarkExpiryNoticed records that the warning was queued.
func MarkExpiryNoticed(ctx context.Context, db DBTX, id uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE proof_of_funds SET expiry_notice_at = now() WHERE id = $1`, id)
	return err
}

// ExpireProofs marks verified tiers past their expiry. Returns how many changed.
func ExpireProofs(ctx context.Context, db DBTX, limit int) (int, error) {
	tag, err := db.Exec(ctx, `
		UPDATE proof_of_funds SET status = 'expired'
		WHERE id IN (
		    SELECT id FROM proof_of_funds
		    WHERE status = 'verified' AND expires_at <= now()
		    LIMIT $1
		    FOR UPDATE SKIP LOCKED
		)`, limit)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// PurgeReviewedDocuments deletes statements reviewed more than 30 days ago.
func PurgeReviewedDocuments(ctx context.Context, db DBTX, limit int) (int, error) {
	tag, err := db.Exec(ctx, `
		WITH doomed AS (
		    SELECT p.document_id
		    FROM proof_of_funds p
		    WHERE p.document_id IS NOT NULL
		      AND p.reviewed_at IS NOT NULL
		      AND p.reviewed_at <= now() - interval '30 days'
		    LIMIT $1
		    FOR UPDATE OF p SKIP LOCKED
		)
		DELETE FROM proof_documents d
		USING doomed
		WHERE d.id = doomed.document_id`, limit)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}
