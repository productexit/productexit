package httpserver

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/service"
)

func (h *handlers) reviewService() (*service.ReviewService, error) {
	if h.deps.Reviews == nil {
		return nil, apierr.Unavailable("Reviews are not configured.")
	}
	return h.deps.Reviews, nil
}

func (h *handlers) reviewRoutes(r chi.Router) {
	r.Get("/deals/{dealId}/review", withUser(h.dealReview))
	r.With(h.limitUser("review_user")).Post("/deals/{dealId}/review", withUser(h.submitReview))
	r.With(h.limitUser("review_user")).Post("/reviews/{reviewId}/reply", withUser(h.replyReview))
	r.With(h.limitUser("review_user")).Post("/reviews/{reviewId}/report", withUser(h.reportReview))
}

func (h *handlers) dealReview(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	svc, err := h.reviewService()
	if err != nil {
		return err
	}
	id, err := uuidParam(r, "dealId")
	if err != nil {
		return err
	}
	st, err := svc.State(r.Context(), userID, id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"review": st})
	return nil
}

func (h *handlers) submitReview(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	svc, err := h.reviewService()
	if err != nil {
		return err
	}
	id, err := uuidParam(r, "dealId")
	if err != nil {
		return err
	}
	var in service.ReviewInput
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	st, err := svc.Submit(r.Context(), userID, id, in)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, map[string]any{"review": st})
	return nil
}

func (h *handlers) replyReview(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	svc, err := h.reviewService()
	if err != nil {
		return err
	}
	id, err := uuidParam(r, "reviewId")
	if err != nil {
		return err
	}
	var in textBody
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	review, err := svc.Reply(r.Context(), userID, id, in.Body)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"review": review})
	return nil
}

func (h *handlers) reportReview(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	svc, err := h.reviewService()
	if err != nil {
		return err
	}
	id, err := uuidParam(r, "reviewId")
	if err != nil {
		return err
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := svc.Report(r.Context(), userID, id, in.Reason); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) adminReviewReports(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "open"
	}
	reports, err := h.deps.Admin.ReviewReports(r.Context(), actor, status)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"reviews": reports})
	return nil
}

func (h *handlers) adminHideReview(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	id, err := uuidParam(r, "reviewId")
	if err != nil {
		return err
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := h.deps.Admin.HideReview(r.Context(), actor, id, in.Reason); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) adminUnhideReview(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	id, err := uuidParam(r, "reviewId")
	if err != nil {
		return err
	}
	if err := h.deps.Admin.UnhideReview(r.Context(), actor, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) adminDismissReviewReports(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	id, err := uuidParam(r, "reviewId")
	if err != nil {
		return err
	}
	if err := h.deps.Admin.DismissReviewReports(r.Context(), actor, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
