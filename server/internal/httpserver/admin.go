package httpserver

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/sellbility/sellbility/server/internal/apierr"
	"github.com/sellbility/sellbility/server/internal/models"
)

// requireAdmin rejects anyone who is not an admin. Role is read from the
// database, so a demotion takes effect before the access token expires.
func (h *handlers) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, err := currentUser(r)
		if err == nil {
			err = h.deps.Admin.Authorize(r.Context(), userID)
		}
		if err != nil {
			apierr.Write(w, r, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *handlers) listAdminUsers(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	q := r.URL.Query()
	limit, err := int64Param(q, "limit")
	if err != nil {
		return err
	}
	offset, err := int64Param(q, "offset")
	if err != nil {
		return err
	}
	page, err := h.deps.Admin.ListUsers(r.Context(), userID, q.Get("q"), int(limit), int(offset))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, page)
	return nil
}

func (h *handlers) setUserRole(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	targetID, err := uuidParam(r, "userId")
	if err != nil {
		return err
	}
	var req struct {
		PlatformRole string `json:"platformRole"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	user, err := h.deps.Admin.SetRole(r.Context(), actorID, targetID, req.PlatformRole)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, struct {
		User models.AdminUser `json:"user"`
	}{User: user})
	return nil
}
