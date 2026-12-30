// Package service contains business logic. Services own transactions and
// return *apierr.Error for expected failures.
package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/gate"
	"github.com/productexit/productexit/server/internal/mailer"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/ratelimit"
	"github.com/productexit/productexit/server/internal/repos"
)

const (
	minPasswordLen    = 12
	maxPasswordLen    = 256
	maxDisplayNameLen = 80
)

const (
	// refreshGraceWindow is how long a rotated refresh token is still accepted,
	// for concurrent tabs and for a retry after a lost response.
	refreshGraceWindow = 30 * time.Second
	// maxRefreshGraceUses bounds how often one rotated token is accepted again.
	maxRefreshGraceUses = 20
)

var errInvalidCredentials = apierr.Unauthorized("Invalid email or password.")
var errInvalidSession = apierr.Unauthorized("Your session has expired. Please log in again.")

// CodeAccountSuspended is the error code for a suspended account. The web app
// signs the person out when it sees it.
const CodeAccountSuspended = "ACCOUNT_SUSPENDED"

func suspendedError(u models.User) *apierr.Error {
	msg := "Your account has been suspended."
	if u.SuspensionReason != "" {
		msg += " Reason: " + u.SuspensionReason
	}
	return apierr.New(http.StatusForbidden, CodeAccountSuspended, msg)
}

// EnsureActive fails when the account is missing or suspended. It runs on every
// authenticated request, so a suspension ends a live access token at once.
func (s *AuthService) EnsureActive(ctx context.Context, userID uuid.UUID) error {
	var suspendedAt, deletedAt *time.Time
	var reason string
	err := s.pool.QueryRow(ctx, `SELECT suspended_at, suspension_reason, deleted_at FROM users WHERE id = $1`, userID).Scan(&suspendedAt, &reason, &deletedAt)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && deletedAt != nil) {
		return errInvalidSession
	}
	if err != nil {
		return err
	}
	if suspendedAt != nil {
		return suspendedError(models.User{SuspensionReason: reason})
	}
	return nil
}

// Session is the result of a successful signup, login, or refresh.
type Session struct {
	User             models.User
	AccessToken      string
	AccessExpiresAt  time.Time
	RefreshToken     string
	RefreshExpiresAt time.Time
	// MFARequired means the password was right but a second factor is still
	// needed. Only MFAToken is set then: no session has been issued.
	MFARequired  bool
	MFAToken     string
	MFAExpiresAt time.Time
	// MFAResetPending: support asked for two-factor to be reset, and the person
	// can finish it by verifying their identity (IdentityService.StartReset).
	MFAResetPending bool
}

// AuthService handles accounts and sessions.
type AuthService struct {
	pool       *pgxpool.Pool
	signer     *auth.Signer
	refreshTTL time.Duration
	dummyHash  string

	mailer    *mailer.Mailer
	webOrigin string
	mailWG    sync.WaitGroup // in-flight background emails (tests wait on it)

	breach *BreachChecker // nil skips the breached-password check

	skipVerification bool // dev only: addresses count as confirmed

	signalKey []byte // HMAC key for signup IP hashes; nil stores none

	attempts *ratelimit.Policy // limits wrong codes and passwords while signed in; nil allows all
}

// WithAttemptLimits limits wrong second-factor codes and wrong current
// passwords from a signed-in session (MFAService and AccountService use it too).
func (s *AuthService) WithAttemptLimits(p *ratelimit.Policy) *AuthService {
	s.attempts = p
	return s
}

// checkCurrentPassword verifies the signed-in user's password before a
// sensitive change. Every caller shares one per-user limit, and only wrong
// passwords count. Call it outside a transaction: the limiter needs its own
// connection.
func (s *AuthService) checkCurrentPassword(ctx context.Context, userID uuid.UUID, password, hash, wrong string) error {
	allowed, retry, refund := s.attempts.Reserve(ctx, userID.String(), "password_check_user")
	if !allowed {
		return apierr.RateLimited(retry)
	}
	ok, err := auth.VerifyPassword(password, hash)
	if ok || err != nil {
		refund()
	}
	if err != nil {
		return err
	}
	if !ok {
		// A form error, not an expired session, so the client does not refresh and retry.
		return apierr.Validation(wrong)
	}
	return nil
}

// WithSignupSignalKey sets the key that signup IP hashes are HMACed with
// (purposekey.SignupSignals). Without it no IP hash is stored, so referral and
// shill checks fall back to the email domain.
func (s *AuthService) WithSignupSignalKey(key string) *AuthService {
	s.signalKey = []byte(key)
	return s
}

// WithMailer lets the service send password emails. webOrigin is the public
// site address used to build the reset link.
func (s *AuthService) WithMailer(m *mailer.Mailer, webOrigin string) *AuthService {
	s.mailer = m
	s.webOrigin = strings.TrimRight(webOrigin, "/")
	return s
}

// NewAuthService creates an AuthService.
func NewAuthService(pool *pgxpool.Pool, signer *auth.Signer, refreshTTL time.Duration) (*AuthService, error) {
	// Used to keep login timing constant when the email does not exist.
	dummy, err := auth.HashPassword("dummy-password-for-timing")
	if err != nil {
		return nil, err
	}
	return &AuthService{pool: pool, signer: signer, refreshTTL: refreshTTL, dummyHash: dummy}, nil
}

// SignupInput is a new account and what it agreed to.
type SignupInput struct {
	Email, Password, DisplayName string
	// AcceptedTerms and AcceptedPrivacy are the versions the person agreed to.
	// They must be the current ones.
	AcceptedTerms, AcceptedPrivacy int
	// AcceptCurrent accepts whatever versions are current, for tests and seeds
	// that create accounts without a signup form. It also allows omitting the
	// country and age attestation. HTTP signup leaves it false.
	AcceptCurrent bool
	// Country is the ISO 3166-1 alpha-2 country of residence. Required unless
	// AcceptCurrent is set and Country is empty.
	Country string
	// EligibilityAttested is the person's confirmation that they are 18 or
	// older and eligible to use Product Exit. HTTP signup requires true.
	EligibilityAttested bool
	IP, UserAgent       string
	// Referral is the referral code from a /r/<code> link (the signup body's
	// referralCode), if the visitor came through one. No cookie carries it.
	Referral string
}

// Signup creates an account for tests and seeds. It accepts the current Terms
// and Privacy Policy, records an eligibility attestation, and stores the
// United States as the country of residence so the account can open a deal.
// The HTTP API uses SignupWith, which requires the person to send those fields.
func (s *AuthService) Signup(ctx context.Context, email, password, displayName string) (Session, error) {
	return s.SignupWith(ctx, SignupInput{
		Email: email, Password: password, DisplayName: displayName,
		AcceptCurrent: true, Country: "US", EligibilityAttested: true,
	})
}

// SignupWith creates an account and starts a session. It records the person's
// acceptance of the current Terms and Privacy Policy, and refuses without it.
func (s *AuthService) SignupWith(ctx context.Context, in SignupInput) (Session, error) {
	email, password := normalizeEmail(in.Email), in.Password
	displayName := strings.TrimSpace(in.DisplayName)

	if err := validEmail(email); err != nil {
		return Session{}, err
	}
	if n := utf8.RuneCountInString(password); n < minPasswordLen || n > maxPasswordLen {
		return Session{}, apierr.Validation(fmt.Sprintf("Password must be between %d and %d characters.", minPasswordLen, maxPasswordLen))
	}
	if displayName == "" || utf8.RuneCountInString(displayName) > maxDisplayNameLen {
		return Session{}, apierr.Validation(fmt.Sprintf("Display name is required (max %d characters).", maxDisplayNameLen))
	}
	if err := requirePlainName(displayName); err != nil {
		return Session{}, err
	}
	if err := requireCleanText(displayName); err != nil {
		return Session{}, err
	}
	country, err := signupEligibility(in)
	if err != nil {
		return Session{}, err
	}
	if err := s.checkPasswordBreach(ctx, password); err != nil {
		return Session{}, err
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		return Session{}, err
	}

	var sess Session
	var verifyToken string
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		user, err := repos.CreateUser(ctx, tx, email, hash, displayName)
		if errors.Is(err, repos.ErrConflict) {
			return apierr.Conflict("An account with that email already exists.")
		}
		if err != nil {
			return err
		}
		if err := repos.SyncUserSuppression(ctx, tx, user.ID, email); err != nil {
			return err
		}
		if country != "" || in.EligibilityAttested {
			user, err = repos.SetSignupEligibility(ctx, tx, user.ID, country, in.EligibilityAttested)
			if err != nil {
				return err
			}
		}
		if in.EligibilityAttested {
			if err := repos.AddAudit(ctx, tx, user.ID, "user.eligibility_attested", "user", user.ID, map[string]any{"country": country}); err != nil {
				return err
			}
		}
		if err := acceptSignup(ctx, tx, user.ID, in); err != nil {
			return err
		}
		if err := attributeSignup(ctx, tx, s.signalKey, user.ID, in); err != nil {
			return err
		}
		if verifyToken, user, err = s.startVerification(ctx, tx, user); err != nil {
			return err
		}
		// A visitor who used the valuation calculator and then signed up is a converted lead.
		if err := repos.LinkValuationLeads(ctx, tx, user.ID, user.Email); err != nil {
			return err
		}
		if err := alertSignup(ctx, tx, user.ID); err != nil {
			return err
		}
		sess, err = s.issue(ctx, tx, user)
		return err
	})
	if err != nil {
		return Session{}, err
	}
	if verifyToken != "" {
		s.sendVerification(ctx, sess.User, verifyToken)
	}
	return sess, nil
}

func validEmail(email string) error {
	// The address alone: "Name <a@b.com>" parses too.
	if parsed, err := mail.ParseAddress(email); err != nil || parsed.Address != email {
		return apierr.Validation("Enter a valid email address.")
	}
	return nil
}

// hashForTiming spends the time a real check would. When the server is too busy
// it fails like a real check, so the answer doesn't say the account is missing.
func (s *AuthService) hashForTiming(password string) error {
	if _, err := auth.VerifyPassword(password, s.dummyHash); gate.Busy(err) {
		return err
	}
	return nil
}

// Login verifies credentials and starts a session.
func (s *AuthService) Login(ctx context.Context, email, password string) (Session, error) {
	return s.LoginFrom(ctx, email, password, LoginMeta{})
}

// LoginFrom is Login with the caller's address and browser, which a failed
// attempt records in the audit log.
func (s *AuthService) LoginFrom(ctx context.Context, email, password string, meta LoginMeta) (Session, error) {
	email = normalizeEmail(email)
	user, err := repos.GetUserByEmail(ctx, s.pool, email)
	if errors.Is(err, repos.ErrNotFound) {
		if err := s.hashForTiming(password); err != nil {
			return Session{}, err
		}
		s.recordFailedLogin(ctx, nil, email, meta)
		return Session{}, errInvalidCredentials
	}
	if err != nil {
		return Session{}, err
	}

	// A locked account is refused even with the right password, with the same
	// answer as a wrong one so nobody can tell the account exists. The password
	// is still hashed, so the timing doesn't give it away either.
	if locked, err := s.loginLocked(ctx, email, meta.IP); err != nil {
		return Session{}, err
	} else if locked {
		if err := s.hashForTiming(password); err != nil {
			return Session{}, err
		}
		return Session{}, errInvalidCredentials
	}

	// An anonymised account has no password to check. Refuse it with the same answer as a wrong password.
	if user.DeletedAt != nil {
		if err := s.hashForTiming(password); err != nil {
			return Session{}, err
		}
		return Session{}, errInvalidCredentials
	}

	ok, err := auth.VerifyPassword(password, user.PasswordHash)
	if err != nil {
		return Session{}, err
	}
	if !ok {
		s.recordFailedLogin(ctx, &user, email, meta)
		return Session{}, errInvalidCredentials
	}
	// Only after the password checks out, so this doesn't reveal which emails exist.
	if user.SuspendedAt != nil {
		return Session{}, suspendedError(user)
	}
	on, err := repos.MFAEnabled(ctx, s.pool, user.ID)
	if err != nil {
		return Session{}, err
	}
	if on {
		token, _, exp, err := s.signer.SignChallenge(user.ID, mfaChallengeTTL)
		if err != nil {
			return Session{}, err
		}
		_, resetPending, err := repos.PendingMFAReset(ctx, s.pool, user.ID)
		if err != nil {
			return Session{}, err
		}
		return Session{MFARequired: true, MFAToken: token, MFAExpiresAt: exp, MFAResetPending: resetPending}, nil
	}
	return s.issue(ctx, s.pool, user)
}

// Refresh rotates a refresh token. Presenting a token that rotation already
// replaced is treated as theft: every session for that user is revoked.
//
// A token revoked for any other reason (password change, logout, RevokeAll,
// suspension) has no successor. Replaying it is rejected and the sessions that
// were kept stay signed in. Rows from before migration 055 are treated the
// same way: replaced_by did not exist yet, so a rotation from then cannot be
// told apart from those other revocations, and replaying one must not take
// the family down with it. Every rotation after 055 sets replaced_by.
//
// The exception is the token that was just rotated. Within refreshGraceWindow,
// and only while its successor is still unused and live, it gets that same
// successor back (never a new one). Logout, password changes, suspension,
// deletion and reuse detection all close the grace.
func (s *AuthService) Refresh(ctx context.Context, rawToken string) (Session, error) {
	if rawToken == "" {
		return Session{}, errInvalidSession
	}
	hash := auth.HashRefreshToken(rawToken)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Session{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// The user lock comes first. It makes concurrent refreshes take turns, and
	// orders them against everything that revokes the user's sessions.
	userID, err := repos.RefreshTokenOwner(ctx, tx, hash)
	if errors.Is(err, repos.ErrNotFound) {
		return Session{}, errInvalidSession
	}
	if err != nil {
		return Session{}, err
	}
	if err := repos.LockUserSessions(ctx, tx, userID); errors.Is(err, repos.ErrNotFound) {
		return Session{}, errInvalidSession
	} else if err != nil {
		return Session{}, err
	}
	tok, err := repos.LockRefreshToken(ctx, tx, hash, refreshGraceWindow)
	if errors.Is(err, repos.ErrNotFound) {
		return Session{}, errInvalidSession
	}
	if err != nil {
		return Session{}, err
	}

	// For a rotated token still in its grace, successor is the live token that replaced it.
	var successor *models.RefreshToken
	var successorRaw string
	if tok.RevokedAt != nil {
		// Reuse detection is only for a token rotation replaced. Password
		// changes, logout, RevokeAll and suspension leave replaced_by NULL, and
		// so does every row revoked before migration 055. Presenting one of
		// those ends nothing but this attempt.
		if tok.ReplacedBy == nil {
			return Session{}, errInvalidSession
		}
		successor, successorRaw, err = reusableSuccessor(ctx, tx, rawToken, tok)
		if err != nil {
			return Session{}, err
		}
		if successor == nil {
			if err := repos.RevokeAllRefreshTokens(ctx, tx, tok.UserID); err != nil {
				return Session{}, err
			}
			// A replayed token may be a stolen one: the phones go too.
			if err := repos.DeleteUserPushDevices(ctx, tx, tok.UserID); err != nil {
				return Session{}, err
			}
			if err := tx.Commit(ctx); err != nil {
				return Session{}, err
			}
			return Session{}, errInvalidSession
		}
	}
	if time.Now().After(tok.ExpiresAt) {
		return Session{}, errInvalidSession
	}

	user, err := repos.GetUserByID(ctx, tx, tok.UserID)
	if err != nil {
		return Session{}, err
	}
	if user.DeletedAt != nil {
		return Session{}, errInvalidSession
	}
	if user.SuspendedAt != nil {
		if err := repos.RevokeAllRefreshTokens(ctx, tx, user.ID); err != nil {
			return Session{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return Session{}, err
		}
		return Session{}, suspendedError(user)
	}

	var sess Session
	if successor != nil {
		if err := repos.CountRefreshGraceUse(ctx, tx, tok.ID); err != nil {
			return Session{}, err
		}
		access, accessExp, err := s.signer.Sign(user.ID, user.Email)
		if err != nil {
			return Session{}, err
		}
		sess = Session{
			User:             user,
			AccessToken:      access,
			AccessExpiresAt:  accessExp,
			RefreshToken:     successorRaw,
			RefreshExpiresAt: successor.ExpiresAt,
		}
	} else {
		nonce, err := auth.NewRefreshNonce()
		if err != nil {
			return Session{}, err
		}
		raw, rawHash := auth.SuccessorRefreshToken(rawToken, nonce)
		var successorID uuid.UUID
		sess, successorID, err = s.issueToken(ctx, tx, user, raw, rawHash)
		if err != nil {
			return Session{}, err
		}
		if err := repos.RotateRefreshToken(ctx, tx, tok.ID, successorID, nonce); err != nil {
			return Session{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Session{}, err
	}
	return sess, nil
}

// reusableSuccessor decides whether a revoked token may be accepted again. It
// returns the successor and its raw value, or nil when presenting the token has
// to be treated as reuse.
func reusableSuccessor(ctx context.Context, tx pgx.Tx, rawToken string, tok models.RefreshToken) (*models.RefreshToken, string, error) {
	if tok.ReplacedBy == nil || tok.GraceNonce == nil || !tok.RotatedRecently || tok.GraceUses >= maxRefreshGraceUses {
		return nil, "", nil
	}
	next, err := repos.LockRefreshTokenByID(ctx, tx, *tok.ReplacedBy)
	if errors.Is(err, repos.ErrNotFound) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	// A successor that has been rotated or revoked ends the grace: someone has
	// already moved past it, or the session was ended.
	if next.UserID != tok.UserID || next.RevokedAt != nil || time.Now().After(next.ExpiresAt) {
		return nil, "", nil
	}
	raw, hash := auth.SuccessorRefreshToken(rawToken, tok.GraceNonce)
	if hash != next.TokenHash {
		return nil, "", nil
	}
	return &next, raw, nil
}

// Logout ends the session the refresh token belongs to, including any successor
// already rotated from it. It is a no-op for unknown tokens.
func (s *AuthService) Logout(ctx context.Context, rawToken string) error {
	if rawToken == "" {
		return nil
	}
	hash := auth.HashRefreshToken(rawToken)
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		userID, err := repos.RefreshTokenOwner(ctx, tx, hash)
		if errors.Is(err, repos.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := repos.LockUserSessions(ctx, tx, userID); err != nil {
			return err
		}
		return repos.RevokeRefreshChain(ctx, tx, hash)
	})
}

// Me returns the user for an authenticated request.
func (s *AuthService) Me(ctx context.Context, userID uuid.UUID) (models.User, error) {
	user, err := repos.GetUserByID(ctx, s.pool, userID)
	if errors.Is(err, repos.ErrNotFound) {
		return models.User{}, apierr.Unauthorized("Account not found.")
	}
	return user, err
}

// AccountSettings returns the owner's notification preferences.
func (s *AuthService) AccountSettings(ctx context.Context, userID uuid.UUID) (models.AccountSettings, error) {
	settings, err := repos.GetAccountSettings(ctx, s.pool, userID)
	if errors.Is(err, repos.ErrNotFound) {
		return models.AccountSettings{}, apierr.Unauthorized("Account not found.")
	}
	return settings, err
}

// UpdateAccountSettings saves the owner's notification preferences.
func (s *AuthService) UpdateAccountSettings(ctx context.Context, userID uuid.UUID, settings models.AccountSettings) (models.AccountSettings, error) {
	if settings.Timezone != "" {
		if _, err := time.LoadLocation(settings.Timezone); err != nil || len(settings.Timezone) > 64 {
			return models.AccountSettings{}, apierr.Validation("Choose a valid time zone, like America/Denver.")
		}
	}
	if settings.DisplayCurrency != "" {
		code, err := checkCurrency(ctx, s.pool, settings.DisplayCurrency)
		if err != nil {
			return models.AccountSettings{}, err
		}
		settings.DisplayCurrency = code
	}
	before, err := repos.GetAccountSettings(ctx, s.pool, userID)
	if errors.Is(err, repos.ErrNotFound) {
		return models.AccountSettings{}, apierr.Unauthorized("Account not found.")
	}
	if err != nil {
		return models.AccountSettings{}, err
	}
	if before.NotifyDigest && !settings.NotifyDigest {
		// Turning the digest off also ends a newsletter signup for the same address.
		if err := repos.UnsubscribeAccountEmail(ctx, s.pool, userID); err != nil {
			return models.AccountSettings{}, err
		}
	}
	updated, err := repos.UpdateAccountSettings(ctx, s.pool, userID, settings)
	if errors.Is(err, repos.ErrNotFound) {
		return models.AccountSettings{}, apierr.Unauthorized("Account not found.")
	}
	return updated, err
}

// ChangePassword checks the current password, stores a new one, and signs out
// every other session. keepRefresh is the raw refresh cookie of the session to
// keep. If it was live when the request arrived, a successor rotated from it
// while this ran is kept instead. A token already spent or revoked keeps
// nothing, so a stolen session that rotated it first doesn't survive.
func (s *AuthService) ChangePassword(ctx context.Context, userID uuid.UUID, current, next, keepRefresh string) error {
	if n := utf8.RuneCountInString(next); n < minPasswordLen || n > maxPasswordLen {
		return apierr.Validation(fmt.Sprintf("Password must be between %d and %d characters.", minPasswordLen, maxPasswordLen))
	}
	if next == current {
		return apierr.Validation("Choose a new password.")
	}
	// Before the slow work below, during which a retry may refresh this session.
	var keepID uuid.UUID
	if keepRefresh != "" {
		var err error
		keepID, err = repos.LiveRefreshTokenID(ctx, s.pool, userID, auth.HashRefreshToken(keepRefresh))
		if err != nil && !errors.Is(err, repos.ErrNotFound) {
			return err
		}
	}
	if err := s.checkPasswordBreach(ctx, next); err != nil {
		return err
	}
	if err := requireStepUp(ctx, s.pool, userID, noAmount); err != nil {
		return err
	}

	user, err := repos.GetUserByID(ctx, s.pool, userID)
	if errors.Is(err, repos.ErrNotFound) {
		return apierr.Unauthorized("Account not found.")
	}
	if err != nil {
		return err
	}
	if err := s.checkCurrentPassword(ctx, userID, current, user.PasswordHash, "Current password is incorrect."); err != nil {
		return err
	}
	hash, err := auth.HashPassword(next)
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// The password was checked before this transaction. If a reset or another
		// change has replaced it since, the caller no longer knows the password.
		locked, err := repos.LockUser(ctx, tx, userID)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.Unauthorized("Account not found.")
		}
		if err != nil {
			return err
		}
		if locked.PasswordHash != user.PasswordHash {
			return apierr.Conflict("Your password was just changed. Try again with the new one.")
		}
		if err := repos.UpdatePasswordHash(ctx, tx, userID, hash); err != nil {
			return err
		}
		// Updating the user took the lock that rotations wait for.
		keepHash := ""
		if keepID != uuid.Nil {
			var err error
			keepHash, err = repos.LiveRefreshChainEnd(ctx, tx, userID, keepID)
			if err != nil && !errors.Is(err, repos.ErrNotFound) {
				return err
			}
		}
		return repos.RevokeOtherRefreshTokens(ctx, tx, userID, keepHash)
	})
	if err != nil {
		return err
	}
	s.sendAsync(ctx, user, emailtpl.PasswordChanged, nil)
	return nil
}

func (s *AuthService) issue(ctx context.Context, db repos.DBTX, user models.User) (Session, error) {
	raw, hash, err := auth.NewRefreshToken()
	if err != nil {
		return Session{}, err
	}
	sess, _, err := s.issueToken(ctx, db, user, raw, hash)
	return sess, err
}

// issueToken starts a session around the given refresh token and returns the
// stored token's id.
func (s *AuthService) issueToken(ctx context.Context, db repos.DBTX, user models.User, raw, hash string) (Session, uuid.UUID, error) {
	// Logging in again cancels a scheduled account deletion (epic 26.2).
	if user.DeletionScheduledFor != nil {
		if err := repos.CancelDeletion(ctx, db, user.ID); err != nil {
			return Session{}, uuid.Nil, err
		}
		user.DeletionScheduledFor = nil
	}
	access, accessExp, err := s.signer.Sign(user.ID, user.Email)
	if err != nil {
		return Session{}, uuid.Nil, err
	}
	refreshExp := time.Now().Add(s.refreshTTL)
	id, err := repos.CreateRefreshToken(ctx, db, user.ID, hash, refreshExp)
	if err != nil {
		return Session{}, uuid.Nil, err
	}
	return Session{
		User:             user,
		AccessToken:      access,
		AccessExpiresAt:  accessExp,
		RefreshToken:     raw,
		RefreshExpiresAt: refreshExp,
	}, id, nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// sameEmail reports whether two addresses are one account's. Use it, never
// strings.EqualFold, which takes ſ for s in addresses the database keeps apart.
func sameEmail(a, b string) bool { return normalizeEmail(a) == normalizeEmail(b) }
