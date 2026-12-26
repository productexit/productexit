package repos

import (
	"context"
	"crypto/rand"
	"errors"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const referralAlphabet = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// EnsureReferralCode returns the user's referral code, making one on first use.
func EnsureReferralCode(ctx context.Context, db DBTX, userID uuid.UUID) (string, error) {
	var code *string
	if err := db.QueryRow(ctx, `SELECT referral_code FROM users WHERE id = $1`, userID).Scan(&code); err != nil {
		return "", translate(err)
	}
	if code != nil {
		return *code, nil
	}
	for range 8 {
		next, err := randomReferralCode()
		if err != nil {
			return "", err
		}
		tag, err := db.Exec(ctx, `UPDATE users SET referral_code = $2 WHERE id = $1 AND referral_code IS NULL`, userID, next)
		if err != nil {
			// A collision with another user's code: try again.
			if errors.Is(translate(err), ErrConflict) {
				continue
			}
			return "", err
		}
		if tag.RowsAffected() == 1 {
			return next, nil
		}
		// Someone else set it in the meantime: read theirs.
		return EnsureReferralCode(ctx, db, userID)
	}
	return "", errors.New("could not make a unique referral code")
}

func randomReferralCode() (string, error) {
	b := make([]byte, 8)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(referralAlphabet))))
		if err != nil {
			return "", err
		}
		b[i] = referralAlphabet[n.Int64()]
	}
	return string(b), nil
}

// ReferrerByCode finds the user who owns a referral code.
func ReferrerByCode(ctx context.Context, db DBTX, code string) (uuid.UUID, bool, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `SELECT id FROM users WHERE referral_code = $1 AND deleted_at IS NULL`, code).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	return id, err == nil, err
}

// SignupFingerprint is what a referral check compares between two accounts.
type SignupFingerprint struct {
	Email     string
	IPHash    string // keyed HMAC of the signup IP; blank when unknown
	CreatedAt time.Time
}

// GetSignupFingerprint reads the signup signals for one account.
func GetSignupFingerprint(ctx context.Context, db DBTX, userID uuid.UUID) (SignupFingerprint, error) {
	var f SignupFingerprint
	err := db.QueryRow(ctx,
		`SELECT email::text, COALESCE(signup_ip_hash, ''), created_at FROM users WHERE id = $1`, userID).
		Scan(&f.Email, &f.IPHash, &f.CreatedAt)
	return f, translate(err)
}

// SetSignupFingerprint stores the signup IP hash for a new account. The
// device column (migration 046) is no longer written; see migration 074.
func SetSignupFingerprint(ctx context.Context, db DBTX, userID uuid.UUID, ipHash string) error {
	_, err := db.Exec(ctx, `UPDATE users SET signup_ip_hash = $2 WHERE id = $1`, userID, ipHash)
	return err
}

// SetReferredBy records who referred the account.
func SetReferredBy(ctx context.Context, db DBTX, userID, referrerID uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE users SET referred_by = $2, updated_at = now() WHERE id = $1`, userID, referrerID)
	return err
}

// ReferralRow is one referred account and its state.
type ReferralRow struct {
	ID             uuid.UUID  `json:"id"`
	ReferrerID     uuid.UUID  `json:"referrerId"`
	ReferredUserID uuid.UUID  `json:"referredUserId"`
	Status         string     `json:"status"`
	Flags          []string   `json:"flags"`
	PerkGrantedAt  *time.Time `json:"perkGrantedAt"`
	CreatedAt      time.Time  `json:"createdAt"`
}

// InsertReferral records a referral with its status (flagged when a check failed).
func InsertReferral(ctx context.Context, db DBTX, referrerID, referredID uuid.UUID, status string, flags []string) error {
	if flags == nil {
		flags = []string{}
	}
	_, err := db.Exec(ctx,
		`INSERT INTO referrals (referrer_id, referred_user_id, status, flags) VALUES ($1, $2, $3, $4)`,
		referrerID, referredID, status, flags)
	return translate(err)
}

// ReferralForReferred returns the referral that brought in this account, if any.
func ReferralForReferred(ctx context.Context, db DBTX, referredID uuid.UUID) (ReferralRow, bool, error) {
	var r ReferralRow
	err := db.QueryRow(ctx, `SELECT id, referrer_id, referred_user_id, status, flags, perk_granted_at, created_at
		FROM referrals WHERE referred_user_id = $1`, referredID).
		Scan(&r.ID, &r.ReferrerID, &r.ReferredUserID, &r.Status, &r.Flags, &r.PerkGrantedAt, &r.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ReferralRow{}, false, nil
	}
	return r, err == nil, err
}

// GetReferral loads one referral by id.
func GetReferral(ctx context.Context, db DBTX, id uuid.UUID) (ReferralRow, error) {
	var r ReferralRow
	err := db.QueryRow(ctx, `SELECT id, referrer_id, referred_user_id, status, flags, perk_granted_at, created_at
		FROM referrals WHERE id = $1`, id).
		Scan(&r.ID, &r.ReferrerID, &r.ReferredUserID, &r.Status, &r.Flags, &r.PerkGrantedAt, &r.CreatedAt)
	return r, translate(err)
}

// SetReferralStatus moves a referral to active or void and records when.
func SetReferralStatus(ctx context.Context, db DBTX, id uuid.UUID, status string) error {
	_, err := db.Exec(ctx, `UPDATE referrals SET status = $2, decided_at = now() WHERE id = $1`, id, status)
	return err
}

// ReferralAdminRow is a referral as the admin queue shows it.
type ReferralAdminRow struct {
	ReferralRow
	ReferrerName  string `json:"referrerName"`
	ReferredName  string `json:"referredName"`
	ReferredEmail string `json:"referredEmail"`
}

// FlaggedReferrals lists referrals waiting for an admin decision, oldest first.
func FlaggedReferrals(ctx context.Context, db DBTX, limit int) ([]ReferralAdminRow, error) {
	rows, err := db.Query(ctx, `
		SELECT r.id, r.referrer_id, r.referred_user_id, r.status, r.flags, r.perk_granted_at, r.created_at,
		       rf.display_name, rd.display_name, rd.email::text
		  FROM referrals r
		  JOIN users rf ON rf.id = r.referrer_id
		  JOIN users rd ON rd.id = r.referred_user_id
		 WHERE r.status = 'flagged'
		 ORDER BY r.created_at
		 LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ReferralAdminRow
	for rows.Next() {
		var a ReferralAdminRow
		if err := rows.Scan(&a.ID, &a.ReferrerID, &a.ReferredUserID, &a.Status, &a.Flags, &a.PerkGrantedAt, &a.CreatedAt,
			&a.ReferrerName, &a.ReferredName, &a.ReferredEmail); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ReferrerStats is the counts on the referral page.
type ReferrerStats struct {
	Signups          int
	ListingsReferred int
	ClosedDeals      int
}

// ReferrerSummary counts what a referrer's referrals have produced. Listings
// count only those that went live, and deals only the completed ones.
func ReferrerSummary(ctx context.Context, db DBTX, referrerID uuid.UUID) (ReferrerStats, error) {
	var s ReferrerStats
	err := db.QueryRow(ctx, `
		SELECT
		  (SELECT count(*) FROM referrals r WHERE r.referrer_id = $1 AND r.status <> 'void'),
		  (SELECT count(*) FROM listings l JOIN products p ON p.id = l.product_id
		     JOIN referrals r ON r.referred_user_id = CASE
		           WHEN l.status = 'sold' AND p.former_owner_id IS NOT NULL THEN p.former_owner_id
		           ELSE p.owner_id END
		    WHERE r.referrer_id = $1 AND r.status <> 'void' AND l.status IN ('published', 'under_offer', 'sold')),
		  (SELECT count(*) FROM deals d JOIN referrals r ON r.referred_user_id = d.seller_id
		    WHERE r.referrer_id = $1 AND r.status <> 'void' AND d.status = 'completed')`,
		referrerID).Scan(&s.Signups, &s.ListingsReferred, &s.ClosedDeals)
	return s, err
}

// ReferralReward is one reward row as the referrer sees it.
type ReferralReward struct {
	ID              uuid.UUID  `json:"id"`
	DealNumber      int64      `json:"dealNumber"`
	AmountCents     int64      `json:"amountCents"`
	Currency        string     `json:"currency"`
	Status          string     `json:"status"`
	AvailableAt     time.Time  `json:"availableAt"`
	PaidAt          *time.Time `json:"paidAt"`
	PayoutReference string     `json:"payoutReference"`
	CreatedAt       time.Time  `json:"createdAt"`
}

// RewardsForReferrer lists a referrer's rewards, newest first.
func RewardsForReferrer(ctx context.Context, db DBTX, referrerID uuid.UUID) ([]ReferralReward, error) {
	rows, err := db.Query(ctx, `
		SELECT rr.id, d.number, rr.amount_cents, rr.currency, rr.status, rr.available_at, rr.paid_at,
		       rr.payout_reference, rr.created_at
		  FROM referral_rewards rr JOIN deals d ON d.id = rr.deal_id
		 WHERE rr.referrer_id = $1
		 ORDER BY rr.created_at DESC
		 LIMIT 200`, referrerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ReferralReward
	for rows.Next() {
		var r ReferralReward
		if err := rows.Scan(&r.ID, &r.DealNumber, &r.AmountCents, &r.Currency, &r.Status, &r.AvailableAt,
			&r.PaidAt, &r.PayoutReference, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CurrencyAmount is an amount in one currency.
type CurrencyAmount struct {
	Currency string
	Cents    int64
}

// RewardTotals sums a referrer's rewards by currency and then status, in
// cents. Amounts in different currencies are never added together.
func RewardTotals(ctx context.Context, db DBTX, referrerID uuid.UUID) (map[string]map[string]int64, error) {
	rows, err := db.Query(ctx,
		`SELECT currency, status, COALESCE(sum(amount_cents), 0)::bigint FROM referral_rewards WHERE referrer_id = $1 GROUP BY currency, status`,
		referrerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]int64{}
	for rows.Next() {
		var currency, status string
		var sum int64
		if err := rows.Scan(&currency, &status, &sum); err != nil {
			return nil, err
		}
		if out[currency] == nil {
			out[currency] = map[string]int64{}
		}
		out[currency][status] = sum
	}
	return out, rows.Err()
}

// PaidThisYear is what a referrer has been paid in the current calendar year,
// per currency.
func PaidThisYear(ctx context.Context, db DBTX, referrerID uuid.UUID, now time.Time) ([]CurrencyAmount, error) {
	rows, err := db.Query(ctx, `
		SELECT currency, sum(amount_cents)::bigint FROM referral_rewards
		 WHERE referrer_id = $1 AND status = 'paid' AND paid_at >= date_trunc('year', $2::timestamptz)
		 GROUP BY currency ORDER BY currency`, referrerID, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CurrencyAmount
	for rows.Next() {
		var a CurrencyAmount
		if err := rows.Scan(&a.Currency, &a.Cents); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ReferralRewardBpsSQL is the referrer's share of the success fee in basis
// points: their own negotiated rate (users.referral_reward_bps) or else the
// platform's. alias names the referrer's users row.
func ReferralRewardBpsSQL(alias string) string {
	return `COALESCE(` + alias + `.referral_reward_bps, (SELECT (value)::int FROM platform_settings WHERE key = 'referral_reward_bps'))`
}

// SetReferralRewardBps sets a referrer's own share, or clears it (nil) so the
// platform rate applies.
func SetReferralRewardBps(ctx context.Context, db DBTX, userID uuid.UUID, bps *int) error {
	tag, err := db.Exec(ctx, `UPDATE users SET referral_reward_bps = $2, updated_at = now() WHERE id = $1`, userID, bps)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// GetReferralRewardBps returns a referrer's own share, nil when they use the platform rate.
func GetReferralRewardBps(ctx context.Context, db DBTX, userID uuid.UUID) (*int, error) {
	var bps *int
	err := db.QueryRow(ctx, `SELECT referral_reward_bps FROM users WHERE id = $1`, userID).Scan(&bps)
	return bps, translate(err)
}

// CreateRewardForDeal earns the referrer's share when a referred seller's
// deal completes. The seller must be KYC-verified and the referral active. The
// share is of the fee Escrow.com collected, never of one still to be paid.
// It runs inside the transaction that completes the deal.
func CreateRewardForDeal(ctx context.Context, db DBTX, dealID uuid.UUID, now time.Time) error {
	_, err := db.Exec(ctx, `
		INSERT INTO referral_rewards (referrer_id, deal_id, amount_cents, currency, available_at)
		SELECT r.referrer_id, d.id,
		       ROUND((`+collectedFeeSQL+`)::numeric * `+ReferralRewardBpsSQL("ref")+` / 10000)::bigint,
		       d.currency,
		       $2::timestamptz + make_interval(days => (SELECT (value)::int FROM platform_settings WHERE key = 'referral_hold_days'))
		  FROM deals d
		  JOIN users s ON s.id = d.seller_id
		  JOIN referrals r ON r.referred_user_id = d.seller_id
		  JOIN users ref ON ref.id = r.referrer_id
		 WHERE d.id = $1 AND d.status = 'completed' AND r.status = 'active' AND s.kyc_status = 'verified'
		ON CONFLICT (deal_id) DO NOTHING`, dealID, now)
	return err
}

// BackfillRewards earns rewards for a referral's completed deals that were
// skipped while it was flagged. Used when an admin clears the flag.
func BackfillRewards(ctx context.Context, db DBTX, referredID uuid.UUID, now time.Time) error {
	rows, err := db.Query(ctx, `SELECT id FROM deals WHERE seller_id = $1 AND status = 'completed'`, referredID)
	if err != nil {
		return err
	}
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		if err := CreateRewardForDeal(ctx, db, id, now); err != nil {
			return err
		}
	}
	return nil
}

// VoidRewardsForDeal cancels the reward for a deal that was refunded.
func VoidRewardsForDeal(ctx context.Context, db DBTX, dealID uuid.UUID, reason string) error {
	_, err := db.Exec(ctx,
		`UPDATE referral_rewards SET status = 'void', void_reason = $2 WHERE deal_id = $1 AND status IN ('pending', 'approved')`,
		dealID, reason)
	return err
}

// VoidRewardsForReferred cancels every open reward from one referred account.
func VoidRewardsForReferred(ctx context.Context, db DBTX, referredID uuid.UUID, reason string) error {
	_, err := db.Exec(ctx, `
		UPDATE referral_rewards SET status = 'void', void_reason = $2
		 WHERE status IN ('pending', 'approved') AND deal_id IN (SELECT id FROM deals WHERE seller_id = $1)`,
		referredID, reason)
	return err
}

// ApproveDueRewards moves pending rewards past their hold to approved.
func ApproveDueRewards(ctx context.Context, db DBTX, now time.Time) (int64, error) {
	tag, err := db.Exec(ctx,
		`UPDATE referral_rewards SET status = 'approved', approved_at = $1
		  WHERE status = 'pending' AND available_at <= $1`, now)
	return tag.RowsAffected(), err
}

// RewardState is the fields a payout needs.
type RewardState struct {
	ReferrerID  uuid.UUID
	AmountCents int64
	Currency    string
	Status      string
}

// LockReward loads a reward row for the payout transaction.
func LockReward(ctx context.Context, db DBTX, id uuid.UUID) (RewardState, error) {
	var r RewardState
	err := db.QueryRow(ctx, `SELECT referrer_id, amount_cents, currency, status FROM referral_rewards WHERE id = $1 FOR UPDATE`, id).
		Scan(&r.ReferrerID, &r.AmountCents, &r.Currency, &r.Status)
	return r, translate(err)
}

// MarkRewardPaid records a payout made outside the platform, with the bank or
// PayPal reference the admin entered.
func MarkRewardPaid(ctx context.Context, db DBTX, id, actorID uuid.UUID, reference string) error {
	_, err := db.Exec(ctx,
		`UPDATE referral_rewards SET status = 'paid', paid_at = now(), paid_by = $2, payout_reference = $3
		  WHERE id = $1 AND status = 'approved'`, id, actorID, reference)
	return err
}

// TaxForm is a W-9 on file.
type TaxForm struct {
	Filename    string
	ContentType string
	Data        []byte
}

// UpsertTaxForm replaces the user's W-9.
func UpsertTaxForm(ctx context.Context, db DBTX, userID uuid.UUID, f TaxForm) error {
	_, err := db.Exec(ctx, `
		INSERT INTO referral_tax_forms (user_id, filename, content_type, data) VALUES ($1, $2, $3, $4)
		ON CONFLICT (user_id) DO UPDATE SET filename = EXCLUDED.filename, content_type = EXCLUDED.content_type,
		    data = EXCLUDED.data, uploaded_at = now()`,
		userID, f.Filename, f.ContentType, f.Data)
	return err
}

// GetTaxForm returns the user's W-9. ErrNotFound when there is none.
func GetTaxForm(ctx context.Context, db DBTX, userID uuid.UUID) (TaxForm, error) {
	var f TaxForm
	err := db.QueryRow(ctx, `SELECT filename, content_type, data FROM referral_tax_forms WHERE user_id = $1`, userID).
		Scan(&f.Filename, &f.ContentType, &f.Data)
	return f, translate(err)
}

// HasTaxForm reports whether a W-9 is on file.
func HasTaxForm(ctx context.Context, db DBTX, userID uuid.UUID) (bool, error) {
	var on bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM referral_tax_forms WHERE user_id = $1)`, userID).Scan(&on)
	return on, err
}

// GrantReferralPerk marks the referred seller's first live listing as the one
// that earns the free featured week. It returns the seller and the product when
// the perk is due, and false when the seller has no active referral or already had it.
func GrantReferralPerk(ctx context.Context, db DBTX, listingID uuid.UUID) (sellerID, productID uuid.UUID, due bool, err error) {
	err = db.QueryRow(ctx, `
		UPDATE referrals r SET perk_granted_at = now()
		  FROM listings l JOIN products p ON p.id = l.product_id
		 WHERE l.id = $1 AND p.owner_id = r.referred_user_id
		   AND r.status = 'active' AND r.perk_granted_at IS NULL
		RETURNING r.referred_user_id, p.id`, listingID).Scan(&sellerID, &productID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, uuid.Nil, false, nil
	}
	return sellerID, productID, err == nil, err
}

// RewardForAdmin is a reward as the payout queue shows it.
type RewardForAdmin struct {
	ID              uuid.UUID  `json:"id"`
	ReferrerID      uuid.UUID  `json:"referrerId"`
	ReferrerName    string     `json:"referrerName"`
	DealNumber      int64      `json:"dealNumber"`
	AmountCents     int64      `json:"amountCents"`
	Currency        string     `json:"currency"`
	Status          string     `json:"status"`
	AvailableAt     time.Time  `json:"availableAt"`
	PaidAt          *time.Time `json:"paidAt"`
	PayoutReference string     `json:"payoutReference"`
	// What staff check before paying: the price, the part of it the buyer pays
	// the seller later, and the success fee Product Exit has received.
	SalePriceCents    int64 `json:"salePriceCents"`
	SellerNoteCents   int64 `json:"sellerNoteCents"`
	CollectedFeeCents int64 `json:"collectedFeeCents"`
}

// RewardsByStatus lists rewards in a status for the payout queue, oldest first.
func RewardsByStatus(ctx context.Context, db DBTX, status string, limit int) ([]RewardForAdmin, error) {
	rows, err := db.Query(ctx, `
		SELECT rr.id, rr.referrer_id, u.display_name, d.number, rr.amount_cents, rr.currency, rr.status,
		       rr.available_at, rr.paid_at, rr.payout_reference,
		       d.amount_cents, d.amount_cents - COALESCE(d.upfront_cents, d.amount_cents), `+collectedFeeSQL+`
		  FROM referral_rewards rr
		  JOIN users u ON u.id = rr.referrer_id
		  JOIN deals d ON d.id = rr.deal_id
		 WHERE rr.status = $1
		 ORDER BY rr.available_at
		 LIMIT $2`, status, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RewardForAdmin{}
	for rows.Next() {
		var r RewardForAdmin
		if err := rows.Scan(&r.ID, &r.ReferrerID, &r.ReferrerName, &r.DealNumber, &r.AmountCents, &r.Currency, &r.Status,
			&r.AvailableAt, &r.PaidAt, &r.PayoutReference,
			&r.SalePriceCents, &r.SellerNoteCents, &r.CollectedFeeCents); err != nil {
			return nil, err
		}
		r.Currency = strings.TrimSpace(r.Currency)
		out = append(out, r)
	}
	return out, rows.Err()
}
