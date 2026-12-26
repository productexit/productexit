package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/safego"
)

const (
	mfaIssuer         = "Product Exit"
	mfaStepUpWindow   = 10 * time.Minute
	mfaChallengeTTL   = 5 * time.Minute
	recoveryCodeCount = 10
	// recoveryAlphabet leaves out 0, 1, I and O, which are easy to misread.
	recoveryAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

	CodeMFARequired   = "MFA_REQUIRED"
	CodeMFAStepUp     = "MFA_STEP_UP_REQUIRED"
	CodeMFAInvalid    = "MFA_INVALID_CODE"
	CodeMFAEnabled    = "MFA_ALREADY_ENABLED"
	CodeMFAChallenge  = "MFA_CHALLENGE_EXPIRED"
	mfaRequiredNotice = "Two-factor authentication is required for this. Turn it on in Security settings."
)

// MFAService runs two-factor authentication: enrolment, the login challenge,
// step-up for sensitive actions, recovery codes, and support resets.
type MFAService struct {
	pool   *pgxpool.Pool
	auth   *AuthService
	sealer Sealer
	now    func() time.Time
}

// NewMFAService creates the service. sealer seals the TOTP secret.
func NewMFAService(pool *pgxpool.Pool, authSvc *AuthService, sealer Sealer) *MFAService {
	return &MFAService{pool: pool, auth: authSvc, sealer: sealer, now: time.Now}
}

// MFAStatus is what the security settings page shows.
type MFAStatus struct {
	Enabled            bool       `json:"enabled"`
	EnabledAt          *time.Time `json:"enabledAt,omitempty"`
	RecoveryCodesLeft  int        `json:"recoveryCodesLeft"`
	StepUpFresh        bool       `json:"stepUpFresh"`
	AdminMustEnableMFA bool       `json:"adminMustEnableMfa"`
}

// MFASetup is what the user needs to add the account to an authenticator app.
// QRPNG is the otpauth URI drawn as a PNG, as base64 for a data URL.
type MFASetup struct {
	Secret      string `json:"secret"`
	OtpauthURL  string `json:"otpauthUrl"`
	QRPNG       string `json:"qrPngBase64"`
	Issuer      string `json:"issuer"`
	AccountName string `json:"accountName"`
}

// Status reports the user's two-factor state.
func (s *MFAService) Status(ctx context.Context, userID uuid.UUID) (MFAStatus, error) {
	var out MFAStatus
	row, err := repos.GetMFA(ctx, s.pool, userID)
	if err != nil && !errors.Is(err, repos.ErrNotFound) {
		return out, err
	}
	if err != nil || row.EnabledAt == nil {
		out.AdminMustEnableMFA, err = s.StaffMustEnable(ctx, userID)
		return out, err
	}
	out.Enabled = true
	out.EnabledAt = row.EnabledAt
	out.StepUpFresh = row.StepUpAt != nil && s.now().Sub(*row.StepUpAt) <= mfaStepUpWindow
	if out.RecoveryCodesLeft, err = repos.CountRecoveryCodes(ctx, s.pool, userID); err != nil {
		return out, err
	}
	return out, nil
}

// StartSetup creates a secret the user must confirm with a code. Starting
// again replaces an unconfirmed secret. The address must already be confirmed,
// so a pre-registered account cannot put two-factor on before the owner does.
// It needs the password, so a stolen session can't lock the owner out by
// enrolling its own device.
func (s *MFAService) StartSetup(ctx context.Context, userID uuid.UUID, password string) (MFASetup, error) {
	if err := requireVerifiedEmail(ctx, s.pool, userID); err != nil {
		return MFASetup{}, err
	}
	user, err := repos.GetUserByID(ctx, s.pool, userID)
	if err != nil {
		return MFASetup{}, err
	}
	if password == "" {
		return MFASetup{}, errPasswordNeeded
	}
	if err := s.auth.checkCurrentPassword(ctx, userID, password, user.PasswordHash, "Password is incorrect."); err != nil {
		return MFASetup{}, err
	}
	key, err := totp.Generate(totp.GenerateOpts{Issuer: mfaIssuer, AccountName: user.Email, Period: 30})
	if err != nil {
		return MFASetup{}, fmt.Errorf("generate totp key: %w", err)
	}
	sealed, err := s.sealer.Seal(key.Secret())
	if err != nil {
		return MFASetup{}, err
	}
	ok, err := repos.SetPendingMFA(ctx, s.pool, userID, sealed)
	if err != nil {
		return MFASetup{}, err
	}
	if !ok {
		return MFASetup{}, apierr.New(http.StatusConflict, CodeMFAEnabled, "Two-factor authentication is already on.")
	}
	qr, err := key.Image(220, 220)
	if err != nil {
		return MFASetup{}, fmt.Errorf("draw qr: %w", err)
	}
	var png bytes.Buffer
	if err := pngEncode(&png, qr); err != nil {
		return MFASetup{}, err
	}
	return MFASetup{Secret: key.Secret(), OtpauthURL: key.URL(), QRPNG: base64.StdEncoding.EncodeToString(png.Bytes()),
		Issuer: mfaIssuer, AccountName: user.Email}, nil
}

// ConfirmSetup checks the first code and turns two-factor on. It returns the
// recovery codes, which are shown once and never again. A pending secret
// cannot be confirmed until the email is verified.
func (s *MFAService) ConfirmSetup(ctx context.Context, userID uuid.UUID, code string) ([]string, error) {
	if err := requireVerifiedEmail(ctx, s.pool, userID); err != nil {
		return nil, err
	}
	var codes []string
	err := s.limitGuesses(ctx, userID, func(tx pgx.Tx) error {
		row, err := repos.LockMFA(ctx, tx, userID)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.Validation("Start two-factor setup first.")
		}
		if err != nil {
			return err
		}
		if row.EnabledAt != nil {
			return apierr.New(http.StatusConflict, CodeMFAEnabled, "Two-factor authentication is already on.")
		}
		if err := s.checkTOTP(ctx, tx, row, code); err != nil {
			return err
		}
		if err := repos.ConfirmMFA(ctx, tx, userID); err != nil {
			return err
		}
		codes, err = s.issueRecoveryCodes(ctx, tx, userID)
		if err != nil {
			return err
		}
		return s.audit(ctx, tx, userID, "mfa.enabled", userID)
	})
	if err == nil {
		s.emailUser(ctx, userID, emailtpl.MFAEnabled)
	}
	return codes, err
}

// Disable turns two-factor off. It needs a current code or a recovery code,
// which is the fresh second factor that makes this a step-up action.
func (s *MFAService) Disable(ctx context.Context, userID uuid.UUID, code, recoveryCode string) error {
	err := s.limitGuesses(ctx, userID, func(tx pgx.Tx) error {
		if _, err := s.verifySecondFactor(ctx, tx, userID, code, recoveryCode); err != nil {
			return err
		}
		if err := repos.DeleteMFA(ctx, tx, userID); err != nil {
			return err
		}
		return s.audit(ctx, tx, userID, "mfa.disabled", userID)
	})
	if err == nil {
		s.emailUser(ctx, userID, emailtpl.MFADisabled)
	}
	return err
}

// RegenerateRecoveryCodes replaces every recovery code. Needs a second factor.
func (s *MFAService) RegenerateRecoveryCodes(ctx context.Context, userID uuid.UUID, code, recoveryCode string) ([]string, error) {
	var codes []string
	err := s.limitGuesses(ctx, userID, func(tx pgx.Tx) error {
		if _, err := s.verifySecondFactor(ctx, tx, userID, code, recoveryCode); err != nil {
			return err
		}
		var err error
		codes, err = s.issueRecoveryCodes(ctx, tx, userID)
		return err
	})
	return codes, err
}

// VerifyStepUp checks a fresh second factor and records it. Sensitive actions
// accept it for ten minutes.
func (s *MFAService) VerifyStepUp(ctx context.Context, userID uuid.UUID, code, recoveryCode string) error {
	return s.limitGuesses(ctx, userID, func(tx pgx.Tx) error {
		if _, err := s.verifySecondFactor(ctx, tx, userID, code, recoveryCode); err != nil {
			return err
		}
		return repos.MarkStepUp(ctx, tx, userID)
	})
}

// limitGuesses runs fn, which checks one code, in a transaction. Turning
// two-factor on or off, new recovery codes and step-up all share the user's
// budget, so switching endpoint gives no extra guesses. Only wrong codes use it
// up. The login challenge has limits of its own (totp_challenge_*), so someone
// holding a stolen session can't use up the owner's sign-in attempts.
func (s *MFAService) limitGuesses(ctx context.Context, userID uuid.UUID, fn func(tx pgx.Tx) error) error {
	allowed, retry, refund := s.auth.attempts.Reserve(ctx, userID.String(), "second_factor_user", "second_factor_user_day")
	if !allowed {
		return apierr.RateLimited(retry)
	}
	err := pgx.BeginFunc(ctx, s.pool, fn)
	var refused *apierr.Error
	if !errors.As(err, &refused) || refused.Code != CodeMFAInvalid {
		refund()
	}
	return err
}

// ChallengeClaims reads a login challenge token and returns its id (for the
// per-token rate limit) and the user it belongs to.
func (s *MFAService) ChallengeClaims(token string) (string, uuid.UUID, error) {
	claims, err := s.auth.signer.VerifyChallenge(token)
	if err != nil {
		return "", uuid.Nil, apierr.New(http.StatusUnauthorized, CodeMFAChallenge, "Your sign-in expired. Enter your password again.")
	}
	id, err := claims.UserID()
	if err != nil {
		return "", uuid.Nil, apierr.New(http.StatusUnauthorized, CodeMFAChallenge, "Your sign-in expired. Enter your password again.")
	}
	return claims.ID, id, nil
}

// CompleteLogin finishes a password login that needed a second factor and
// issues the session.
func (s *MFAService) CompleteLogin(ctx context.Context, challengeToken, code, recoveryCode string) (Session, error) {
	_, userID, err := s.ChallengeClaims(challengeToken)
	if err != nil {
		return Session{}, err
	}
	user, err := repos.GetUserByID(ctx, s.pool, userID)
	if err != nil || user.DeletedAt != nil {
		return Session{}, apierr.New(http.StatusUnauthorized, CodeMFAChallenge, "Your sign-in expired. Enter your password again.")
	}
	if user.SuspendedAt != nil {
		return Session{}, suspendedError(user)
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := s.verifySecondFactor(ctx, tx, userID, code, recoveryCode)
		if err != nil {
			return err
		}
		return repos.MarkStepUp(ctx, tx, userID)
	})
	if err != nil {
		return Session{}, err
	}
	return s.auth.issue(ctx, s.pool, user)
}

// ResetForUser is the support reset (epic 25.4). It opens a request and emails
// the account owner. The reset happens only when the owner verifies their
// identity again through a new Stripe Identity session (completeResetIfFresh).
// The caller has already checked that actor is an admin.
func (s *MFAService) ResetForUser(ctx context.Context, actorID, userID uuid.UUID) error {
	user, err := repos.GetUserByID(ctx, s.pool, userID)
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		ok, err := repos.CreateMFAReset(ctx, tx, userID, actorID, user.StripeIdentitySessionID)
		if err != nil {
			return err
		}
		if !ok {
			return apierr.Conflict("A two-factor reset is already waiting for the account owner to verify their identity.")
		}
		return s.audit(ctx, tx, actorID, "mfa.reset_requested", userID)
	})
	if err == nil {
		s.emailUser(ctx, userID, emailtpl.MFAResetRequested)
	}
	return err
}

// completeResetIfFresh finishes a pending reset when a verified identity session
// is newer than the one on file when the reset was asked for. It runs in the
// identity transaction.
func (s *MFAService) completeResetIfFresh(ctx context.Context, tx pgx.Tx, userID uuid.UUID, sessionID string) error {
	atRequest, found, err := repos.PendingMFAReset(ctx, tx, userID)
	if err != nil || !found || sessionID == atRequest {
		return err
	}
	if err := repos.DeleteMFA(ctx, tx, userID); err != nil {
		return err
	}
	if _, err := repos.CompleteMFAReset(ctx, tx, userID); err != nil {
		return err
	}
	if err := s.audit(ctx, tx, userID, "mfa.reset_completed", userID); err != nil {
		return err
	}
	// Emailed after the identity change is saved, in the background.
	bg := context.WithoutCancel(ctx)
	safego.Go(bg, "two-factor reset email", func() { s.emailUser(bg, userID, emailtpl.MFAReset) })
	return nil
}

// RequireStepUp asks for a second factor confirmed in the last ten minutes.
func (s *MFAService) RequireStepUp(ctx context.Context, userID uuid.UUID) error {
	return requireStepUp(ctx, s.pool, userID, noAmount)
}

// StaffMustEnable reports whether a staff account lacks two-factor, which staff
// routes refuse until it is on. It is false for everyone else.
func (s *MFAService) StaffMustEnable(ctx context.Context, userID uuid.UUID) (bool, error) {
	user, err := repos.GetUserByID(ctx, s.pool, userID)
	if err != nil {
		return false, err
	}
	if user.PlatformRole != "admin" && user.PlatformRole != "support" {
		return false, nil
	}
	on, err := repos.MFAEnabled(ctx, s.pool, userID)
	return !on, err
}

// audit writes the change to audit_log inside the caller's transaction.
// actorID is who made it: the user themselves, or an admin for a reset.
func (s *MFAService) audit(ctx context.Context, tx pgx.Tx, actorID uuid.UUID, action string, userID uuid.UUID) error {
	_, err := tx.Exec(ctx,
		`INSERT INTO audit_log (actor_id, action, entity, entity_id, data) VALUES ($1, $2, 'user', $3, '{}')`,
		actorID, action, userID.String())
	return err
}

// emailUser tells the account owner about the change. Call it after commit;
// the send itself runs in the background, like the other auth emails.
func (s *MFAService) emailUser(ctx context.Context, userID uuid.UUID, key string) {
	user, err := repos.GetUserByID(ctx, s.pool, userID)
	if err != nil {
		return
	}
	s.auth.sendAsync(ctx, user, key, nil)
}

// verifySecondFactor accepts a TOTP code or one recovery code. A recovery code
// is spent by the call that accepts it.
func (s *MFAService) verifySecondFactor(ctx context.Context, tx pgx.Tx, userID uuid.UUID, code, recoveryCode string) (string, error) {
	row, err := repos.LockMFA(ctx, tx, userID)
	if errors.Is(err, repos.ErrNotFound) || (err == nil && row.EnabledAt == nil) {
		return "", apierr.Validation("Two-factor authentication is not on.")
	}
	if err != nil {
		return "", err
	}
	if recoveryCode != "" {
		return "recovery", s.checkRecoveryCode(ctx, tx, userID, recoveryCode)
	}
	return "totp", s.checkTOTP(ctx, tx, row, code)
}

// checkTOTP accepts the current 30-second code, or the one either side of it
// for clock drift. A step can be used once: ClaimTOTPStep records it.
func (s *MFAService) checkTOTP(ctx context.Context, tx pgx.Tx, row repos.MFARow, code string) error {
	code = strings.TrimSpace(code)
	if code == "" {
		return apierr.Validation("Enter the 6-digit code from your authenticator app.")
	}
	secret, err := s.sealer.Open(row.SecretEnc)
	if err != nil {
		return err
	}
	now := s.now()
	for _, offset := range []time.Duration{0, -30 * time.Second, 30 * time.Second} {
		at := now.Add(offset)
		want, err := totp.GenerateCodeCustom(secret, at, totp.ValidateOpts{Period: 30, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1})
		if err != nil {
			return err
		}
		if subtle.ConstantTimeCompare([]byte(want), []byte(code)) != 1 {
			continue
		}
		step := at.Unix() / 30
		ok, err := repos.ClaimTOTPStep(ctx, tx, row.UserID, step)
		if err != nil {
			return err
		}
		if !ok {
			return apierr.New(http.StatusBadRequest, CodeMFAInvalid, "That code was already used. Wait for the next one.")
		}
		return nil
	}
	return apierr.New(http.StatusBadRequest, CodeMFAInvalid, "That code didn't match. Check the time on your device and try again.")
}

// checkRecoveryCode spends the first unused recovery code that matches.
func (s *MFAService) checkRecoveryCode(ctx context.Context, tx pgx.Tx, userID uuid.UUID, raw string) error {
	want := normalizeRecoveryCode(raw)
	codes, err := repos.UnusedRecoveryCodes(ctx, tx, userID)
	if err != nil {
		return err
	}
	for _, c := range codes {
		ok, err := auth.VerifyPassword(want, c.Hash)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		spent, err := repos.SpendRecoveryCode(ctx, tx, c.ID)
		if err != nil {
			return err
		}
		if spent {
			return nil
		}
		break
	}
	return apierr.New(http.StatusBadRequest, CodeMFAInvalid, "That recovery code didn't match or was already used.")
}

// issueRecoveryCodes makes new codes, stores their hashes and returns them.
func (s *MFAService) issueRecoveryCodes(ctx context.Context, tx pgx.Tx, userID uuid.UUID) ([]string, error) {
	if err := repos.AllowLongWork(ctx, tx); err != nil { // hashing can wait its turn
		return nil, err
	}
	codes := make([]string, 0, recoveryCodeCount)
	hashes := make([]string, 0, recoveryCodeCount)
	for range recoveryCodeCount {
		raw, err := randomRecoveryCode()
		if err != nil {
			return nil, err
		}
		h, err := auth.HashPassword(normalizeRecoveryCode(raw))
		if err != nil {
			return nil, err
		}
		codes = append(codes, raw)
		hashes = append(hashes, h)
	}
	if err := repos.ReplaceRecoveryCodes(ctx, tx, userID, hashes); err != nil {
		return nil, err
	}
	return codes, nil
}

func randomRecoveryCode() (string, error) {
	var b strings.Builder
	for i := range 10 {
		if i == 5 {
			b.WriteByte('-')
		}
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(recoveryAlphabet))))
		if err != nil {
			return "", err
		}
		b.WriteByte(recoveryAlphabet[n.Int64()])
	}
	return b.String(), nil
}

// normalizeRecoveryCode makes a typed code match the stored form: no dashes or
// spaces, upper case.
func normalizeRecoveryCode(s string) string {
	s = strings.ToUpper(s)
	return strings.NewReplacer("-", "", " ", "").Replace(s)
}

// requireStepUp gates a sensitive action (epic 25.3). With two-factor on, the
// user must have confirmed a second factor in the last ten minutes. With it
// off, a deal at or above mfa_required_above_cents still needs two-factor.
// The setting is in US dollars; with no exchange rate the price counts as above
// it. price is noAmount for actions that aren't about a deal's price.
func requireStepUp(ctx context.Context, db repos.DBTX, userID uuid.UUID, price amount) error {
	var threshold int64
	if err := repos.GetSetting(ctx, db, "mfa_required_above_cents", &threshold); err != nil && !errors.Is(err, repos.ErrNotFound) {
		return err
	}
	row, err := repos.GetMFA(ctx, db, userID)
	if errors.Is(err, repos.ErrNotFound) || (err == nil && row.EnabledAt == nil) {
		if threshold <= 0 {
			return nil
		}
		above, err := reachesUSD(ctx, db, price, threshold)
		if err != nil {
			return err
		}
		if above {
			return apierr.New(http.StatusForbidden, CodeMFARequired, mfaRequiredNotice)
		}
		return nil
	}
	if err != nil {
		return err
	}
	if row.StepUpAt != nil && time.Since(*row.StepUpAt) <= mfaStepUpWindow {
		return nil
	}
	return apierr.New(http.StatusForbidden, CodeMFAStepUp, "Confirm it's you: enter a code from your authenticator app.")
}

// pngEncode writes an image as PNG. Split out so the import stays in one place.
func pngEncode(w *bytes.Buffer, img image.Image) error {
	return png.Encode(w, img)
}
