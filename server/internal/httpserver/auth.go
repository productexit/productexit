package httpserver

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/service"
	"github.com/productexit/productexit/server/internal/turnstile"
)

const (
	refreshCookieName = "bts_refresh"
	refreshCookiePath = "/api/v1/auth"
)

type sessionResponse struct {
	User                 models.User `json:"user"`
	AccessToken          string      `json:"accessToken"`
	AccessTokenExpiresAt time.Time   `json:"accessTokenExpiresAt"`
}

func (h *handlers) signup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email       string `json:"email"`
		Password    string `json:"password"`
		DisplayName string `json:"displayName"`
		// The versions of the Terms and Privacy Policy the person agreed to.
		AcceptedTermsVersion   int    `json:"acceptedTermsVersion"`
		AcceptedPrivacyVersion int    `json:"acceptedPrivacyVersion"`
		Country                string `json:"country"`
		EligibilityAttested    bool   `json:"eligibilityAttested"`
		TurnstileToken         string `json:"turnstileToken"`
		// The code from a /r/<code> link, kept by the SPA for this tab.
		ReferralCode string `json:"referralCode"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		apierr.Write(w, r, err)
		return
	}
	if err := h.verifyTurnstile(r, req.TurnstileToken, turnstile.ActionSignup); err != nil {
		apierr.Write(w, r, err)
		return
	}
	sess, err := h.deps.Auth.SignupWith(r.Context(), service.SignupInput{
		Email: req.Email, Password: req.Password, DisplayName: req.DisplayName,
		AcceptedTerms: req.AcceptedTermsVersion, AcceptedPrivacy: req.AcceptedPrivacyVersion,
		Country: req.Country, EligibilityAttested: req.EligibilityAttested,
		IP: h.clientIP(r), UserAgent: truncate(r.UserAgent(), 300),
		Referral: signupReferralCode(req.ReferralCode),
	})
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	h.expireLegacyReferralCookie(w, r)
	h.writeSession(w, http.StatusCreated, sess)
}

func (h *handlers) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email          string `json:"email"`
		Password       string `json:"password"`
		TurnstileToken string `json:"turnstileToken"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		apierr.Write(w, r, err)
		return
	}
	// The MFA step that follows is not checked again: it only accepts a
	// short-lived challenge from a login that already passed this one, and a
	// Turnstile token cannot be reused.
	if err := h.verifyTurnstile(r, req.TurnstileToken, turnstile.ActionLogin); err != nil {
		apierr.Write(w, r, err)
		return
	}
	if err := h.checkLimit(r, "login_email", strings.ToLower(strings.TrimSpace(req.Email))+"|"+h.clientIP(r)); err != nil {
		apierr.Write(w, r, err)
		return
	}
	sess, err := h.deps.Auth.LoginFrom(r.Context(), req.Email, req.Password, service.LoginMeta{
		IP: h.clientIP(r), UserAgent: truncate(r.UserAgent(), 300),
	})
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	if sess.MFARequired {
		// No session yet: the client asks for the second factor with this token.
		writeJSON(w, http.StatusOK, map[string]any{
			"mfaRequired":     true,
			"mfaToken":        sess.MFAToken,
			"mfaExpiresAt":    sess.MFAExpiresAt,
			"mfaResetPending": sess.MFAResetPending,
		})
		return
	}
	h.writeSession(w, http.StatusOK, sess)
}

func (h *handlers) refresh(w http.ResponseWriter, r *http.Request) {
	sess, err := h.deps.Auth.Refresh(r.Context(), refreshCookie(r))
	if err != nil {
		// Drop the cookie only when the session is really over. After a server
		// error the browser keeps it, so a retry can still succeed.
		if sessionEnded(err) {
			h.clearRefreshCookie(w)
		}
		apierr.Write(w, r, err)
		return
	}
	h.writeSession(w, http.StatusOK, sess)
}

// sessionEnded reports whether a refresh failed because the session is invalid
// or the account may not sign in.
func sessionEnded(err error) bool {
	var apiErr *apierr.Error
	return errors.As(err, &apiErr) && (apiErr.Status == http.StatusUnauthorized || apiErr.Status == http.StatusForbidden)
}

func (h *handlers) logout(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.Auth.Logout(r.Context(), refreshCookie(r)); err != nil {
		apierr.Write(w, r, err)
		return
	}
	h.clearRefreshCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// requestPasswordReset always answers 202 with the same body, whatever the email.
func (h *handlers) requestPasswordReset(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		apierr.Write(w, r, err)
		return
	}
	if err := h.checkLimit(r, "reset_email", strings.ToLower(strings.TrimSpace(req.Email))); err != nil {
		apierr.Write(w, r, err)
		return
	}
	ip := h.clientIP(r)
	if err := h.deps.Auth.RequestPasswordReset(r.Context(), req.Email, ip); err != nil {
		// Logged, not returned: an error here must not tell the caller whether the account exists.
		slog.ErrorContext(r.Context(), "password reset request failed", "err", err)
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
}

func (h *handlers) confirmPasswordReset(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		apierr.Write(w, r, err)
		return
	}
	if err := h.deps.Auth.ConfirmPasswordReset(r.Context(), req.Token, req.Password); err != nil {
		apierr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) verifyEmail(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	var req struct {
		Token string `json:"token"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := h.deps.Auth.VerifyEmail(r.Context(), userID, req.Token); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "verified"})
	return nil
}

func (h *handlers) resendVerification(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	if err := h.deps.Auth.ResendVerification(r.Context(), userID); err != nil {
		return err
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
	return nil
}

func (h *handlers) me(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.ClaimsFrom(r.Context())
	id, err := claims.UserID()
	if err != nil {
		apierr.Write(w, r, apierr.Unauthorized("Invalid access token."))
		return
	}
	user, err := h.deps.Auth.Me(r.Context(), id)
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]models.User{"user": user})
}

func (h *handlers) writeSession(w http.ResponseWriter, status int, sess service.Session) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    sess.RefreshToken,
		Path:     refreshCookiePath,
		Expires:  sess.RefreshExpiresAt,
		HttpOnly: true,
		Secure:   h.deps.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, status, sessionResponse{
		User:                 sess.User,
		AccessToken:          sess.AccessToken,
		AccessTokenExpiresAt: sess.AccessExpiresAt,
	})
}

func (h *handlers) clearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    "",
		Path:     refreshCookiePath,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.deps.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func refreshCookie(r *http.Request) string {
	c, err := r.Cookie(refreshCookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
