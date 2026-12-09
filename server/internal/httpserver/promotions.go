package httpserver

import (
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
)

// featuredListings is public: the strip above the marketplace and category pages.
func (h *handlers) featuredListings(w http.ResponseWriter, r *http.Request) {
	items, err := h.deps.Promotions.Featured(r.Context(), r.URL.Query().Get("category"))
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"listings": items})
}

func (h *handlers) studioPromotion(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, err := uuidParam(r, "productId")
	if err != nil {
		return err
	}
	p, err := h.deps.Promotions.Studio(r.Context(), userID, productID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, p)
	return nil
}

func (h *handlers) adminBillingReport(w http.ResponseWriter, r *http.Request, _ uuid.UUID) error {
	days := 0
	if v := r.URL.Query().Get("days"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 3650 {
			return apierr.Validation("days must be a whole number from 1 to 3650.")
		}
		days = n
	}
	report, err := h.deps.Promotions.Report(r.Context(), days)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, report)
	return nil
}

func (h *handlers) adminCompleteTask(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	taskID, err := uuidParam(r, "taskId")
	if err != nil {
		return err
	}
	var req struct {
		Note string `json:"note"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := h.deps.Promotions.CompleteTask(r.Context(), actorID, taskID, req.Note); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
