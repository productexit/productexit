package httpserver

import (
	"net/http"

	"github.com/google/uuid"
)

func (h *handlers) adminKPIs(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	k, err := h.deps.Admin.KPIs(r.Context(), actor, r.URL.Query().Get("window"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, k)
	return nil
}
