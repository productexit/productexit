package httpserver

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
)

// mfaCodes is the body for every call that needs a second factor: a six-digit
// code, or one recovery code instead.
type mfaCodes struct {
	Code         string `json:"code"`
	RecoveryCode string `json:"recoveryCode"`
}

// optionalPassword reads {"password": "..."}. Older apps send no body at all;
// the service then answers PASSWORD_REQUIRED, which says what to do.
func optionalPassword(w http.ResponseWriter, r *http.Request) (string, error) {
	if r.ContentLength == 0 {
		return "", nil
	}
	var req struct {
		Password string `json:"password"`
	}
	err := decodeJSON(w, r, &req)
	return req.Password, err
}

func (h *handlers) mfaStatus(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	status, err := h.deps.MFA.Status(r.Context(), userID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, status)
	return nil
}

func (h *handlers) mfaStartSetup(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	password, err := optionalPassword(w, r)
	if err != nil {
		return err
	}
	setup, err := h.deps.MFA.StartSetup(r.Context(), userID, password)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, setup)
	return nil
}

func (h *handlers) mfaConfirmSetup(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	var req mfaCodes
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	codes, err := h.deps.MFA.ConfirmSetup(r.Context(), userID, req.Code)
	if err != nil {
		return err
	}
	// The recovery codes are returned once. They are never stored in clear.
	writeJSON(w, http.StatusOK, map[string]any{"recoveryCodes": codes})
	return nil
}

func (h *handlers) mfaDisable(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	var req mfaCodes
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := h.deps.MFA.Disable(r.Context(), userID, req.Code, req.RecoveryCode); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) mfaRegenerate(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	var req mfaCodes
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	codes, err := h.deps.MFA.RegenerateRecoveryCodes(r.Context(), userID, req.Code, req.RecoveryCode)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"recoveryCodes": codes})
	return nil
}

func (h *handlers) mfaStepUp(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	var req mfaCodes
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := h.deps.MFA.VerifyStepUp(r.Context(), userID, req.Code, req.RecoveryCode); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// mfaLogin completes a password login that answered mfaRequired. The per-token
// and per-user limits are checked before any code is tried.
func (h *handlers) mfaLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MFAToken     string `json:"mfaToken"`
		Code         string `json:"code"`
		RecoveryCode string `json:"recoveryCode"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		apierr.Write(w, r, err)
		return
	}
	tokenID, userID, err := h.deps.MFA.ChallengeClaims(req.MFAToken)
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	if err := h.checkLimit(r, "totp_challenge_token", tokenID); err != nil {
		apierr.Write(w, r, err)
		return
	}
	if err := h.checkLimit(r, "totp_challenge_user", userID.String()); err != nil {
		apierr.Write(w, r, err)
		return
	}
	sess, err := h.deps.MFA.CompleteLogin(r.Context(), req.MFAToken, req.Code, req.RecoveryCode)
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	h.writeSession(w, http.StatusOK, sess)
}

// mfaResetIdentity starts, or finishes, the identity check of a two-factor reset
// for someone who has given their password but can't give a code.
func (h *handlers) mfaResetIdentity(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MFAToken string `json:"mfaToken"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		apierr.Write(w, r, err)
		return
	}
	_, userID, err := h.deps.MFA.ChallengeClaims(req.MFAToken)
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	if err := h.checkLimit(r, "mfa_reset_identity_user", userID.String()); err != nil {
		apierr.Write(w, r, err)
		return
	}
	svc, err := h.identityService()
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	link, done, err := svc.StartReset(r.Context(), req.MFAToken)
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"url": link, "done": done})
}

// resetUserMFA is the admin's support reset. The service checks the account's
// identity was verified and writes the audit row.
func (h *handlers) resetUserMFA(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	target, err := uuidParam(r, "userId")
	if err != nil {
		return err
	}
	if err := h.deps.MFA.ResetForUser(r.Context(), actor, target); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// mfaRoutes are the signed-in two-factor routes.
func (h *handlers) mfaRoutes(r chi.Router) {
	r.Get("/me/mfa", withUser(h.mfaStatus))
	r.Post("/me/mfa/setup", withUser(h.mfaStartSetup))
	r.Post("/me/mfa/confirm", withUser(h.mfaConfirmSetup))
	r.Post("/me/mfa/disable", withUser(h.mfaDisable))
	r.Post("/me/mfa/recovery-codes", withUser(h.mfaRegenerate))
	r.Post("/me/mfa/step-up", withUser(h.mfaStepUp))
}
