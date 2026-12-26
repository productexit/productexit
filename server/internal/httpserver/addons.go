package httpserver

import (
	"io"
	"mime"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
)

// valuationReport returns the product's frozen valuation report (epic 23.1).
func (h *handlers) studioValuationReport(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "productId")
	if err != nil {
		return err
	}
	rep, err := h.deps.AddOns.Report(r.Context(), userID, id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, rep)
	return nil
}

// managedSaleThreshold is the listing price from which the form appears (public).
func (h *handlers) managedSaleThreshold(w http.ResponseWriter, r *http.Request) {
	min, err := h.deps.AddOns.ManagedSaleMinCents(r.Context())
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	byCurrency, err := h.deps.AddOns.ManagedSaleMinimums(r.Context(), min)
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"minCents": min, "minByCurrency": byCurrency})
}

func (h *handlers) createManagedLead(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "productId")
	if err != nil {
		return err
	}
	var req struct {
		Message string `json:"message"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := h.deps.AddOns.CreateManagedLead(r.Context(), userID, id, req.Message); err != nil {
		return err
	}
	w.WriteHeader(http.StatusCreated)
	return nil
}

func (h *handlers) requestDDReview(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "dealId")
	if err != nil {
		return err
	}
	var req struct {
		Notes string `json:"notes"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	rev, err := h.deps.AddOns.RequestDDReview(r.Context(), userID, id, req.Notes)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, rev)
	return nil
}

func (h *handlers) getDDReview(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "dealId")
	if err != nil {
		return err
	}
	rev, err := h.deps.AddOns.DDReviewForDeal(r.Context(), userID, id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"review": rev})
	return nil
}

func (h *handlers) consentDDReview(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "dealId")
	if err != nil {
		return err
	}
	rev, err := h.deps.AddOns.ConsentDDReview(r.Context(), userID, id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, rev)
	return nil
}

// cancelDDReview is the buyer's cancel. It never grants admin rights: the
// service checks that the caller is the buyer who asked for the review.
func (h *handlers) cancelDDReview(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "requestId")
	if err != nil {
		return err
	}
	if err := h.deps.AddOns.CancelDDReview(r.Context(), userID, id, false); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) adminCancelDDReview(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "requestId")
	if err != nil {
		return err
	}
	if err := h.deps.AddOns.CancelDDReview(r.Context(), userID, id, true); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) reviewerRoom(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "requestId")
	if err != nil {
		return err
	}
	room, err := h.deps.AddOns.ReviewerRoom(r.Context(), userID, id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, room)
	return nil
}

// uploadDeliverable stores a reviewer's report. Multipart field "file", 10 MB at most.
func (h *handlers) uploadDeliverable(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "requestId")
	if err != nil {
		return err
	}
	const max = 10 << 20
	r.Body = http.MaxBytesReader(w, r.Body, max+512)
	if err := r.ParseMultipartForm(max); err != nil {
		return apierr.Validation("Upload a PDF, PNG or JPEG under 10 MB.")
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return apierr.Validation("Choose a file to upload.")
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, max+1))
	if err != nil {
		return err
	}
	if err := h.deps.AddOns.UploadDeliverable(r.Context(), userID, id, header.Filename, data); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) downloadDeliverable(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "requestId")
	if err != nil {
		return err
	}
	name, ct, data, err := h.deps.AddOns.Deliverable(r.Context(), userID, id)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = w.Write(data) //nolint:gosec // an attachment whose type was sniffed from the bytes; nosniff is set
	return nil
}

// ---- staff and admin ----

func (h *handlers) adminServiceRequests(w http.ResponseWriter, r *http.Request, _ uuid.UUID) error {
	rows, err := h.deps.AddOns.ServiceRequests(r.Context(), r.URL.Query().Get("status"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": rows})
	return nil
}

func (h *handlers) adminAssignServiceRequest(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	id, err := uuidParam(r, "requestId")
	if err != nil {
		return err
	}
	var req struct {
		AssigneeID uuid.UUID `json:"assigneeId"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := h.deps.AddOns.AssignDDReview(r.Context(), actor, id, req.AssigneeID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) adminLeads(w http.ResponseWriter, r *http.Request, _ uuid.UUID) error {
	rows, err := h.deps.AddOns.ManagedLeads(r.Context(), r.URL.Query().Get("status"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": rows})
	return nil
}

func (h *handlers) adminLeadStatus(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	id, err := uuidParam(r, "leadId")
	if err != nil {
		return err
	}
	var req struct {
		Status string `json:"status"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := h.deps.AddOns.SetLeadStatus(r.Context(), actor, id, req.Status); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) adminManagedTerms(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	id, err := uuidParam(r, "listingId")
	if err != nil {
		return err
	}
	var req struct {
		FeeBps   *int       `json:"feeBps"`
		BrokerID *uuid.UUID `json:"brokerId"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := h.deps.AddOns.SetManagedTerms(r.Context(), actor, id, req.FeeBps, req.BrokerID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) brokerListing(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	id, err := uuidParam(r, "listingId")
	if err != nil {
		return err
	}
	view, err := h.deps.AddOns.BrokerView(r.Context(), actor, id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, view)
	return nil
}

// addOnRoutes are the signed-in add-on routes.
func (h *handlers) addOnRoutes(r chi.Router) {
	r.Get("/studio/products/{productId}/valuation-report", withUser(h.studioValuationReport))
	r.Get("/studio/products/{productId}/reviewer-activity", withUser(h.reviewerActivity))
	r.Post("/studio/products/{productId}/managed-sale-lead", withUser(h.createManagedLead))
	r.Post("/deals/{dealId}/dd-review", withUser(h.requestDDReview))
	r.Get("/deals/{dealId}/dd-review", withUser(h.getDDReview))
	r.Post("/deals/{dealId}/dd-review/consent", withUser(h.consentDDReview))
	r.Post("/service-requests/{requestId}/cancel", withUser(h.cancelDDReview))
	r.Get("/service-requests/{requestId}/data-room", h.withStaffTwoFactor(h.reviewerRoom))
	r.Post("/service-requests/{requestId}/deliverable", h.withStaffTwoFactor(func(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
		// Only staff can deliver a report, so it is a staff write.
		if err := h.adminStepUp(r.Context(), userID); err != nil {
			return err
		}
		return h.uploadDeliverable(w, r, userID)
	}))
	r.Get("/service-requests/{requestId}/deliverable", h.withStaffTwoFactor(h.downloadDeliverable))
}

// addOnAdminRoutes are mounted in the staff group (reads) and the admin group (changes).
func (h *handlers) addOnStaffRoutes(r chi.Router) {
	r.Get("/service-requests", withUser(h.adminServiceRequests))
	r.Get("/leads", withUser(h.adminLeads))
	r.Get("/managed-listings/{listingId}", withUser(h.brokerListing))
}

func (h *handlers) addOnAdminRoutes(r chi.Router) {
	r.Post("/service-requests/{requestId}/assign", withUser(h.adminAssignServiceRequest))
	r.Post("/service-requests/{requestId}/cancel", withUser(h.adminCancelDDReview))
	r.Post("/leads/{leadId}/status", withUser(h.adminLeadStatus))
	r.Put("/listings/{listingId}/managed-terms", withUser(h.adminManagedTerms))
}

// reviewerActivity is the seller's log of what reviewers opened.
func (h *handlers) reviewerActivity(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "productId")
	if err != nil {
		return err
	}
	rows, err := h.deps.AddOns.ReviewerActivity(r.Context(), userID, id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": rows})
	return nil
}
