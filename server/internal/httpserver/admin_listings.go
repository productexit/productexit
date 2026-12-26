package httpserver

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/service"
)

// requireStaff lets admin and support through; the role is read from the
// database on every request. Support reads whole deal rooms, so it needs
// two-factor too.
func (h *handlers) requireStaff(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, err := currentUser(r)
		if err == nil {
			_, err = h.deps.Admin.AuthorizeStaff(r.Context(), userID)
		}
		if err == nil {
			err = h.staffTwoFactor(r.Context(), userID)
		}
		if err == nil {
			err = h.staffWriteStepUp(r, userID)
		}
		if err != nil {
			apierr.Write(w, r, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *handlers) adminListings(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	q := r.URL.Query()
	sort, err := adminSortParam(q)
	if err != nil {
		return err
	}
	query := service.AdminListingQuery{
		Status: q.Get("status"), Query: q.Get("q"), Flagged: q.Get("flagged") == "true", Cursor: q.Get("cursor"), Sort: sort,
	}
	if s := q.Get("sellerId"); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			return apierr.Validation("sellerId must be a user id.")
		}
		query.SellerID = &id
	}
	page, err := h.deps.Admin.Listings(r.Context(), actor, query)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, page)
	return nil
}

func (h *handlers) adminListing(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	id, err := uuidParam(r, "listingId")
	if err != nil {
		return err
	}
	d, err := h.deps.Admin.ListingDetail(r.Context(), actor, id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"listing": d})
	return nil
}

func (h *handlers) adminQueues(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	c, err := h.deps.Admin.Queues(r.Context(), actor)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, c)
	return nil
}

func (h *handlers) adminRemoveListing(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	id, err := uuidParam(r, "listingId")
	if err != nil {
		return err
	}
	var req service.RemoveListingInput
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := h.deps.Admin.RemoveListing(r.Context(), actor, id, req); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) adminRestoreListing(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	id, err := uuidParam(r, "listingId")
	if err != nil {
		return err
	}
	if err := h.deps.Admin.RestoreListing(r.Context(), actor, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) adminSetListingPromotion(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	id, err := uuidParam(r, "listingId")
	if err != nil {
		return err
	}
	var req service.SetListingPromotionInput
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := h.deps.Admin.SetListingPromotion(r.Context(), actor, id, req); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) adminEndListingPromotion(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	id, err := uuidParam(r, "listingId")
	if err != nil {
		return err
	}
	if err := h.deps.Admin.EndListingPromotion(r.Context(), actor, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) adminShowListingToEveryone(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	id, err := uuidParam(r, "listingId")
	if err != nil {
		return err
	}
	if err := h.deps.Admin.ShowListingToEveryone(r.Context(), actor, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) adminApproveListing(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	id, err := uuidParam(r, "listingId")
	if err != nil {
		return err
	}
	// The body is optional: submittedAt names the submission the reviewer read.
	var req struct {
		SubmittedAt *time.Time `json:"submittedAt"`
	}
	if r.ContentLength != 0 {
		if err := decodeJSON(w, r, &req); err != nil {
			return err
		}
	}
	if err := h.deps.Admin.ApproveReviewedListing(r.Context(), actor, id, req.SubmittedAt); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) adminRequestChanges(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	id, err := uuidParam(r, "listingId")
	if err != nil {
		return err
	}
	var req struct {
		Note string `json:"note"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := h.deps.Admin.RequestListingChanges(r.Context(), actor, id, req.Note); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) adminResolveFlag(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	id, err := uuidParam(r, "flagId")
	if err != nil {
		return err
	}
	var req struct {
		Status string `json:"status"`
		Note   string `json:"note"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := h.deps.Admin.ResolveListingFlag(r.Context(), actor, id, req.Status, req.Note); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) reportListing(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "listingId")
	if err != nil {
		return err
	}
	var req struct {
		Reason string `json:"reason"`
		Detail string `json:"detail"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := h.deps.Listings.ReportListing(r.Context(), userID, id, req.Reason, req.Detail); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
