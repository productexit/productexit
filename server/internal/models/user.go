// Package models holds domain types shared across layers.
package models

import (
	"time"

	"github.com/google/uuid"
)

// Platform roles. Every account starts as RoleUser.
const (
	RoleUser    = "user"
	RoleSupport = "support"
	RoleAdmin   = "admin"
)

// ValidPlatformRole reports whether role is one the platform stores.
func ValidPlatformRole(role string) bool {
	switch role {
	case RoleUser, RoleSupport, RoleAdmin:
		return true
	default:
		return false
	}
}

// KYC statuses.
const (
	KYCUnverified = "unverified"
	KYCPending    = "pending"
	KYCVerified   = "verified"
	KYCRejected   = "rejected"
)

// Background-check statuses. Clear is the only one that shows the green check.
const (
	BackgroundNone      = "none"
	BackgroundPending   = "pending"
	BackgroundClear     = "clear"
	BackgroundConsider  = "consider"
	BackgroundSuspended = "suspended"
	BackgroundExpired   = "expired"
	BackgroundCanceled  = "canceled"
)

// User is a Product Exit account. A user can be both a buyer and a seller.
type User struct {
	ID                        uuid.UUID  `json:"id"`
	Email                     string     `json:"email"`
	PasswordHash              string     `json:"-"`
	DisplayName               string     `json:"displayName"`
	PlatformRole              string     `json:"platformRole"`
	KYCStatus                 string     `json:"kycStatus"`
	CreatedAt                 time.Time  `json:"createdAt"`
	UpdatedAt                 time.Time  `json:"-"`
	FirstName                 string     `json:"firstName"`
	LastName                  string     `json:"lastName"`
	About                     string     `json:"about"`
	Expertise                 []string   `json:"expertise"`
	AvatarURL                 string     `json:"avatarUrl"`
	AvatarFile                string     `json:"-"`
	BackgroundCheckStatus     string     `json:"backgroundCheckStatus"`
	CheckrCandidateID         string     `json:"-"`
	CheckrInvitationID        string     `json:"-"`
	CheckrInvitationURL       string     `json:"checkrInvitationUrl"`
	CheckrInvitationExpiresAt *time.Time `json:"checkrInvitationExpiresAt"`
	CheckrReportID            string     `json:"-"`
	StripeIdentitySessionID   string     `json:"-"`
	IdentityErrorCode         string     `json:"-"`
	// IdentityError explains a failed Stripe Identity check, or is empty.
	IdentityError      string     `json:"identityError"`
	IdentityVerifiedAt *time.Time `json:"identityVerifiedAt"`
	// SuspendedAt is set while an admin has the account suspended.
	SuspendedAt      *time.Time `json:"-"`
	SuspensionReason string     `json:"-"`
	// EmailVerifiedAt is when the address was confirmed; nil until then.
	EmailVerifiedAt *time.Time `json:"-"`
	EmailVerified   bool       `json:"emailVerified"`
	// ResidenceCountry is the ISO 3166-1 alpha-2 country of residence.
	// Empty when the account has not given one.
	ResidenceCountry string `json:"residenceCountry"`
	// EligibilityAttestedAt is when the person confirmed they are 18 or older
	// and eligible to use Product Exit. Nil until they do.
	EligibilityAttestedAt *time.Time `json:"eligibilityAttestedAt"`
	// DeletionScheduledFor is set while a requested deletion waits out its grace period.
	DeletionScheduledFor *time.Time `json:"-"`
	// DeletedAt is set once the account has been anonymised.
	DeletedAt *time.Time `json:"-"`
}

// AdminUser is an account as the admin portal shows it. No secrets.
type AdminUser struct {
	ID               uuid.UUID  `json:"id"`
	Email            string     `json:"email"`
	DisplayName      string     `json:"displayName"`
	PlatformRole     string     `json:"platformRole"`
	KYCStatus        string     `json:"kycStatus"`
	SuspendedAt      *time.Time `json:"suspendedAt"`
	SuspensionReason string     `json:"suspensionReason"`
	CreatedAt        time.Time  `json:"createdAt"`
}

// AdminUserFrom copies the fields the admin portal is allowed to show.
func AdminUserFrom(u User) AdminUser {
	return AdminUser{
		ID:               u.ID,
		Email:            u.Email,
		DisplayName:      u.DisplayName,
		PlatformRole:     u.PlatformRole,
		KYCStatus:        u.KYCStatus,
		SuspendedAt:      u.SuspendedAt,
		SuspensionReason: u.SuspensionReason,
		CreatedAt:        u.CreatedAt,
	}
}

// AdminUserList is one page of accounts.
type AdminUserList struct {
	Users []AdminUser `json:"users"`
	Total int         `json:"total"`
}

// AdminAuditEntry is one audit-log line about an account.
type AdminAuditEntry struct {
	ID        int64          `json:"id"`
	Action    string         `json:"action"`
	ActorName string         `json:"actorName"`
	Data      map[string]any `json:"data"`
	CreatedAt time.Time      `json:"createdAt"`
}

// AdminUserDetail is the lookup view of one account.
type AdminUserDetail struct {
	AdminUser
	FirstName             string            `json:"firstName"`
	LastName              string            `json:"lastName"`
	BackgroundCheckStatus string            `json:"backgroundCheckStatus"`
	IdentityVerifiedAt    *time.Time        `json:"identityVerifiedAt"`
	LastSignInAt          *time.Time        `json:"lastSignInAt"`
	ListingCount          int               `json:"listingCount"`
	OffersMade            int               `json:"offersMade"`
	DealsAsBuyer          int               `json:"dealsAsBuyer"`
	DealsAsSeller         int               `json:"dealsAsSeller"`
	Activity              []AdminAuditEntry `json:"activity"`
	// EmailSuppressedAt is set when Resend reports a hard bounce or a spam
	// complaint for this address. The launch note called it email_bouncing_at;
	// the reason distinguishes hard_bounce from complaint. Nil when mail may
	// be sent. Password reset, address confirmation and suspension notices
	// still go out.
	EmailSuppressedAt     *time.Time `json:"emailSuppressedAt"`
	EmailSuppressedReason *string    `json:"emailSuppressedReason"`
	// ReferralRewardBps is this person's negotiated share of the success fee
	// as a referrer; nil means the platform rate, ReferralDefaultBps.
	ReferralRewardBps  *int `json:"referralRewardBps"`
	ReferralDefaultBps int  `json:"referralDefaultBps"`
	// SuccessFeeWaived means deals opened on this seller's listings record no
	// success fee (fee_bps 0). SuccessFeeBps is the platform's standard rate.
	SuccessFeeWaived bool `json:"successFeeWaived"`
	SuccessFeeBps    int  `json:"successFeeBps"`
}

// PublicProfile is what other people see. It never includes email or Checkr ids.
type PublicProfile struct {
	ID              uuid.UUID `json:"id"`
	DisplayName     string    `json:"displayName"`
	FirstName       string    `json:"firstName"`
	LastName        string    `json:"lastName"`
	Headline        string    `json:"headline"`
	About           string    `json:"about"`
	Expertise       []string  `json:"expertise"`
	AvatarURL       string    `json:"avatarUrl"`
	BackgroundClear bool      `json:"backgroundClear"`
	// IdentityVerified is true once Stripe Identity verified the person's ID.
	IdentityVerified bool      `json:"identityVerified"`
	MemberSince      time.Time `json:"memberSince"`
	// Buyer is set when this person has saved a buyer profile.
	Buyer *PublicBuyer `json:"buyer"`
	// Track is the verified deal history; Reviews are the published, visible
	// reviews other parties left (newest first, up to 50).
	Track   TrackRecord `json:"track"`
	Reviews []Review    `json:"reviews"`
}

// AvatarURL is the public path for a stored photo, or empty when there is none.
func AvatarURL(id uuid.UUID, file string, updated time.Time) string {
	if file == "" {
		return ""
	}
	return "/api/v1/avatars/" + id.String() + "?v=" + updated.UTC().Format("20060102150405")
}

// Finish fills derived fields after a row scan.
func (u *User) Finish() {
	if u.Expertise == nil {
		u.Expertise = []string{}
	}
	u.AvatarURL = AvatarURL(u.ID, u.AvatarFile, u.UpdatedAt)
	u.EmailVerified = u.EmailVerifiedAt != nil
	u.IdentityError = ""
	if u.KYCStatus == KYCRejected {
		u.IdentityError = IdentityErrorMessage(u.IdentityErrorCode)
	}
}

// IdentityErrorMessage turns a Stripe Identity last_error code into advice the
// user can act on.
func IdentityErrorMessage(code string) string {
	switch code {
	case "consent_declined":
		return "You declined consent on Stripe. Start again and accept to continue."
	case "under_supported_age":
		return "Stripe can't verify people under the supported age."
	case "document_expired":
		return "Your ID has expired. Try again with a current ID."
	case "document_type_not_supported":
		return "That type of ID isn't supported. Try a passport, driver's license, or national ID card."
	case "document_unverified_other":
		return "Stripe couldn't verify your ID. Try again with a clear, well-lit photo of the whole document."
	case "selfie_face_mismatch", "selfie_document_missing_photo":
		return "Your selfie didn't match the photo on your ID. Try again in good light, facing the camera."
	case "selfie_manipulated", "selfie_unverified_other":
		return "Stripe couldn't verify your selfie. Try again in good light, facing the camera."
	case "device_not_supported":
		return "Your device isn't supported. Try again on a phone with a camera."
	case "abandoned":
		return "The verification was not finished. Start again when you're ready."
	default:
		return "Stripe couldn't verify your identity. Try again with a clear photo of a current government ID."
	}
}

// AccountSettings are the private preferences edited on Studio → Settings.
type AccountSettings struct {
	NotifyOffers bool `json:"notifyOffers"`
	NotifyBids   bool `json:"notifyBids"`
	NotifyDeals  bool `json:"notifyDeals"`
	// NotifyMessages emails unread messages. On by default.
	NotifyMessages bool `json:"notifyMessages"`
	// NotifyMarketing emails product updates. Off by default.
	NotifyMarketing bool `json:"notifyMarketing"`
	// NotifyWatchlist emails watched-listing changes and saved-search alerts. On by default.
	NotifyWatchlist bool `json:"notifyWatchlist"`
	// NotifyReports emails the weekly report for each published listing. On by default.
	NotifyReports bool `json:"notifyReports"`
	// NotifyDigest emails the weekly digest. Until chosen, it is on for people who act as buyers.
	NotifyDigest bool `json:"notifyDigest"`
	// DisplayCurrency is the currency prices are shown in. Empty means the browser decides.
	DisplayCurrency string `json:"displayCurrency"`
	// Timezone is the IANA zone digests are timed in (09:00 there).
	Timezone string `json:"timezone"`
}

// RefreshToken is a stored (hashed) refresh token.
type RefreshToken struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	TokenHash string
	ExpiresAt time.Time
	RevokedAt *time.Time
	// ReplacedBy is the successor issued when this token was rotated.
	ReplacedBy *uuid.UUID
	// GraceNonce re-derives the successor. Nil once reuse is no longer allowed.
	GraceNonce []byte
	GraceUses  int
	// RotatedRecently reports whether RevokedAt falls inside the reuse window.
	RotatedRecently bool
}
