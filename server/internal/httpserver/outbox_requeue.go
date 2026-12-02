package httpserver

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/service"
)

// requeueEmailDeliveries returns failed outbox rows to the queue (admin only).
func (h *handlers) requeueEmailDeliveries(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	var req service.RequeueEmailsInput
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	res, err := h.deps.Admin.RequeueFailedEmails(r.Context(), actorID, req)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, res)
	return nil
}
