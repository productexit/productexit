package httpserver

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// deleteAccount schedules the account for deletion after its grace period (epic 26.2).
func (h *handlers) deleteAccount(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	var req struct {
		Password string `json:"password"`
		Confirm  string `json:"confirm"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	when, err := h.deps.Account.RequestDeletion(r.Context(), userID, req.Password, req.Confirm)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"scheduledFor": when})
	return nil
}

// requestExport queues a data export (epic 26.1). The ZIP is built in the background.
func (h *handlers) requestExport(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	password, err := optionalPassword(w, r)
	if err != nil {
		return err
	}
	id, err := h.deps.Account.RequestExport(r.Context(), userID, password)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"id": id, "status": "queued"})
	return nil
}

// downloadExport returns the ZIP when it is ready. Until then it returns the
// status with 202, so the page can wait and ask again.
func (h *handlers) downloadExport(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "exportId")
	if err != nil {
		return err
	}
	res, err := h.deps.Account.Download(r.Context(), userID, id)
	if err != nil {
		return err
	}
	if res.Status != "ready" {
		writeJSON(w, http.StatusAccepted, map[string]any{"id": id, "status": res.Status})
		return nil
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="productexit-export-`+id.String()[:8]+`.zip"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(res.Data)
	return nil
}

// accountLifecycleRoutes are the signed-in deletion and export routes.
func (h *handlers) accountLifecycleRoutes(r chi.Router) {
	r.With(h.limitUser("delete_user")).Post("/me/delete", withUser(h.deleteAccount))
	r.Post("/me/export", withUser(h.requestExport))
	r.Get("/me/export/{exportId}", withUser(h.downloadExport))
}
