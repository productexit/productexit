package httpserver

import (
	"net/http"
	"time"

	"github.com/sellbility/sellbility/server/internal/apierr"
	"github.com/sellbility/sellbility/server/internal/auth"
	"github.com/sellbility/sellbility/server/internal/models"
	"github.com/sellbility/sellbility/server/internal/service"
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
	}
	if err := decodeJSON(w, r, &req); err != nil {
		apierr.Write(w, r, err)
		return
	}
	sess, err := h.deps.Auth.Signup(r.Context(), req.Email, req.Password, req.DisplayName)
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	h.writeSession(w, http.StatusCreated, sess)
}

func (h *handlers) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		apierr.Write(w, r, err)
		return
	}
	sess, err := h.deps.Auth.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	h.writeSession(w, http.StatusOK, sess)
}

func (h *handlers) refresh(w http.ResponseWriter, r *http.Request) {
	sess, err := h.deps.Auth.Refresh(r.Context(), refreshCookie(r))
	if err != nil {
		h.clearRefreshCookie(w)
		apierr.Write(w, r, err)
		return
	}
	h.writeSession(w, http.StatusOK, sess)
}

func (h *handlers) logout(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.Auth.Logout(r.Context(), refreshCookie(r)); err != nil {
		apierr.Write(w, r, err)
		return
	}
	h.clearRefreshCookie(w)
	w.WriteHeader(http.StatusNoContent)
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
