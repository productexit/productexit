package repos

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

const userColumns = `id, email, password_hash, display_name, platform_role, kyc_status, created_at, updated_at,
	first_name, last_name, about, expertise, avatar_file, background_check_status,
	checkr_candidate_id, checkr_invitation_id, checkr_invitation_url, checkr_invitation_expires_at, checkr_report_id,
	stripe_identity_session_id, identity_error_code, identity_verified_at, suspended_at, suspension_reason, email_verified_at,
	deletion_scheduled_for, deleted_at`

func scanUser(row interface{ Scan(...any) error }) (models.User, error) {
	var u models.User
	var candidateID, invitationID, reportID, identitySessionID *string
	err := row.Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.DisplayName, &u.PlatformRole, &u.KYCStatus, &u.CreatedAt, &u.UpdatedAt,
		&u.FirstName, &u.LastName, &u.About, &u.Expertise, &u.AvatarFile, &u.BackgroundCheckStatus,
		&candidateID, &invitationID, &u.CheckrInvitationURL, &u.CheckrInvitationExpiresAt, &reportID,
		&identitySessionID, &u.IdentityErrorCode, &u.IdentityVerifiedAt, &u.SuspendedAt, &u.SuspensionReason, &u.EmailVerifiedAt,
		&u.DeletionScheduledFor, &u.DeletedAt,
	)
	if err != nil {
		return models.User{}, translate(err)
	}
	if candidateID != nil {
		u.CheckrCandidateID = *candidateID
	}
	if invitationID != nil {
		u.CheckrInvitationID = *invitationID
	}
	if reportID != nil {
		u.CheckrReportID = *reportID
	}
	if identitySessionID != nil {
		u.StripeIdentitySessionID = *identitySessionID
	}
	u.Finish()
	return u, nil
}

// CreateUser inserts a user. Returns ErrConflict if the email is taken.
func CreateUser(ctx context.Context, db DBTX, email, passwordHash, displayName string) (models.User, error) {
	return scanUser(db.QueryRow(ctx,
		`INSERT INTO users (email, password_hash, display_name) VALUES ($1, $2, $3) RETURNING `+userColumns,
		email, passwordHash, displayName))
}

// GetUserByEmail looks up a user by (case-insensitive) email.
func GetUserByEmail(ctx context.Context, db DBTX, email string) (models.User, error) {
	return scanUser(db.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE email = $1`, email))
}

// GetUserByID looks up a user by ID.
func GetUserByID(ctx context.Context, db DBTX, id uuid.UUID) (models.User, error) {
	return scanUser(db.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, id))
}

// LockUser loads a user and locks the row. Call it inside a transaction.
func LockUser(ctx context.Context, db DBTX, id uuid.UUID) (models.User, error) {
	return scanUser(db.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1 FOR UPDATE`, id))
}

// GetUserByCheckrCandidateID looks up the account Checkr created the candidate for.
func GetUserByCheckrCandidateID(ctx context.Context, db DBTX, candidateID string) (models.User, error) {
	return scanUser(db.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE checkr_candidate_id = $1`, candidateID))
}

// GetUserByStripeIdentitySession looks up the account a verification session belongs to.
func GetUserByStripeIdentitySession(ctx context.Context, db DBTX, sessionID string) (models.User, error) {
	return scanUser(db.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE stripe_identity_session_id = $1`, sessionID))
}

// UpdatePasswordHash replaces the password hash.
func UpdatePasswordHash(ctx context.Context, db DBTX, id uuid.UUID, hash string) error {
	tag, err := db.Exec(ctx, `UPDATE users SET password_hash = $2, updated_at = now() WHERE id = $1`, id, hash)
	if err != nil {
		return translate(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// GetAccountSettings loads the owner's notification preferences.
func GetAccountSettings(ctx context.Context, db DBTX, id uuid.UUID) (models.AccountSettings, error) {
	var s models.AccountSettings
	err := db.QueryRow(ctx, `
		SELECT notify_offers, notify_bids, notify_deals, notify_messages, notify_marketing, notify_watchlist, notify_reports, timezone
		FROM users WHERE id = $1`, id).
		Scan(&s.NotifyOffers, &s.NotifyBids, &s.NotifyDeals, &s.NotifyMessages, &s.NotifyMarketing, &s.NotifyWatchlist, &s.NotifyReports, &s.Timezone)
	return s, translate(err)
}

// UpdateAccountSettings saves the owner's notification preferences.
func UpdateAccountSettings(ctx context.Context, db DBTX, id uuid.UUID, s models.AccountSettings) (models.AccountSettings, error) {
	var out models.AccountSettings
	err := db.QueryRow(ctx, `
		UPDATE users
		SET notify_offers = $2, notify_bids = $3, notify_deals = $4, notify_messages = $5, notify_marketing = $6,
		    notify_watchlist = $7, notify_reports = $9, timezone = COALESCE(NULLIF($8, ''), timezone), updated_at = now()
		WHERE id = $1
		RETURNING notify_offers, notify_bids, notify_deals, notify_messages, notify_marketing, notify_watchlist, notify_reports, timezone`,
		id, s.NotifyOffers, s.NotifyBids, s.NotifyDeals, s.NotifyMessages, s.NotifyMarketing, s.NotifyWatchlist, s.Timezone, s.NotifyReports).
		Scan(&out.NotifyOffers, &out.NotifyBids, &out.NotifyDeals, &out.NotifyMessages, &out.NotifyMarketing, &out.NotifyWatchlist, &out.NotifyReports, &out.Timezone)
	return out, translate(err)
}

// UpdateProfile saves the profile fields the owner edits. displayName is the
// first and last name joined, so listings keep showing a single name.
func UpdateProfile(ctx context.Context, db DBTX, id uuid.UUID, first, last, display, email, about string, expertise []string) (models.User, error) {
	if expertise == nil {
		expertise = []string{}
	}
	return scanUser(db.QueryRow(ctx, `
		UPDATE users
		SET first_name = $2, last_name = $3, display_name = $4, email = $5, about = $6, expertise = $7, updated_at = now()
		WHERE id = $1
		RETURNING `+userColumns, id, first, last, display, email, about, expertise))
}

// SetAvatarFile records the stored photo filename.
func SetAvatarFile(ctx context.Context, db DBTX, id uuid.UUID, file string) (models.User, error) {
	return scanUser(db.QueryRow(ctx, `
		UPDATE users SET avatar_file = $2, updated_at = now() WHERE id = $1 RETURNING `+userColumns, id, file))
}

// SaveCheckrInvitation marks a background check as in progress.
func SaveCheckrInvitation(ctx context.Context, db DBTX, id uuid.UUID, candidateID, invitationID, invitationURL string, expires time.Time) (models.User, error) {
	return scanUser(db.QueryRow(ctx, `
		UPDATE users
		SET checkr_candidate_id = $2, checkr_invitation_id = $3, checkr_invitation_url = $4,
		    checkr_invitation_expires_at = $5, checkr_report_id = NULL,
		    background_check_status = 'pending', updated_at = now()
		WHERE id = $1
		RETURNING `+userColumns, id, candidateID, invitationID, invitationURL, expires))
}

// ApplyBackgroundCheck updates the status Checkr reported for a candidate.
func ApplyBackgroundCheck(ctx context.Context, db DBTX, candidateID, status, reportID string) (models.User, error) {
	return scanUser(db.QueryRow(ctx, `
		UPDATE users
		SET background_check_status = $2,
		    checkr_report_id = CASE WHEN $3 <> '' THEN $3 ELSE checkr_report_id END,
		    updated_at = now()
		WHERE checkr_candidate_id = $1
		RETURNING `+userColumns, candidateID, status, reportID))
}

// SaveIdentitySession points the user at a Stripe Identity session. The
// result arrives later in ApplyIdentityStatus.
func SaveIdentitySession(ctx context.Context, db DBTX, id uuid.UUID, sessionID string) (models.User, error) {
	return scanUser(db.QueryRow(ctx, `
		UPDATE users SET stripe_identity_session_id = $2, updated_at = now()
		WHERE id = $1
		RETURNING `+userColumns, id, sessionID))
}

// ApplyIdentityStatus records the KYC result for a session. It only updates
// the row while sessionID is still the user's current session, so events for
// an older session are ignored.
func ApplyIdentityStatus(ctx context.Context, db DBTX, sessionID, status, errorCode string) (models.User, error) {
	return scanUser(db.QueryRow(ctx, `
		UPDATE users
		SET kyc_status = $2,
		    identity_error_code = CASE WHEN $2 = 'rejected' THEN $3 ELSE '' END,
		    identity_verified_at = CASE WHEN $2 = 'verified' THEN COALESCE(identity_verified_at, now()) ELSE identity_verified_at END,
		    updated_at = now()
		WHERE stripe_identity_session_id = $1
		RETURNING `+userColumns, sessionID, status, errorCode))
}

// GetPublicProfile loads the profile other people are allowed to see.
func GetPublicProfile(ctx context.Context, db DBTX, id uuid.UUID) (models.PublicProfile, error) {
	var p models.PublicProfile
	var avatar string
	var updated time.Time
	var status, kyc string
	err := db.QueryRow(ctx, `
		SELECT id, display_name, first_name, last_name, headline, about, expertise, avatar_file,
		       background_check_status, kyc_status, created_at, updated_at
		FROM users WHERE id = $1`, id).Scan(
		&p.ID, &p.DisplayName, &p.FirstName, &p.LastName, &p.Headline, &p.About, &p.Expertise, &avatar,
		&status, &kyc, &p.MemberSince, &updated)
	if err != nil {
		return models.PublicProfile{}, translate(err)
	}
	if p.Expertise == nil {
		p.Expertise = []string{}
	}
	p.AvatarURL = models.AvatarURL(p.ID, avatar, updated)
	p.BackgroundClear = status == models.BackgroundClear
	p.IdentityVerified = kyc == models.KYCVerified
	return p, nil
}
