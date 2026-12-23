package httpserver

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/service"
)

// Room for every export at the size cap, plus the dates and multipart framing.
const maxChannelReviewRequestBytes = service.MaxChannelReviewFiles*service.MaxAttachmentBytes + 1<<20

func (h *handlers) saveChannel(r *http.Request, w http.ResponseWriter, userID, productID uuid.UUID) (models.StudioProduct, error) {
	var in service.ChannelInput
	if err := decodeJSON(w, r, &in); err != nil {
		return models.StudioProduct{}, err
	}
	return h.deps.Studio.SaveChannel(r.Context(), userID, productID, in)
}

func (h *handlers) sendChannelReview(r *http.Request, w http.ResponseWriter, userID, productID uuid.UUID) (models.StudioProduct, error) {
	tooMuch := apierr.Validation("Upload 1 to 5 files of up to 10 MB each.")
	r.Body = http.MaxBytesReader(w, r.Body, maxChannelReviewRequestBytes)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		return models.StudioProduct{}, tooMuch
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	if len(r.MultipartForm.File["files"]) > service.MaxChannelReviewFiles {
		return models.StudioProduct{}, tooMuch
	}
	files, err := formFiles(r)
	if err != nil {
		return models.StudioProduct{}, err
	}
	return h.deps.Studio.SendChannelReview(r.Context(), userID, productID, service.ChannelReviewInput{
		PeriodFrom: r.PostFormValue("periodFrom"), PeriodTo: r.PostFormValue("periodTo"), Files: files,
	})
}

func (h *handlers) adminChannelReviews(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	reviews, err := h.deps.Admin.ChannelReviews(r.Context(), actor, r.URL.Query().Get("status"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"reviews": reviews})
	return nil
}

func (h *handlers) adminChannelReviewFile(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	reviewID, fileID, err := twoIDs(r, "reviewId", "fileId")
	if err != nil {
		return err
	}
	f, err := h.deps.Admin.ChannelReviewFile(r.Context(), actor, reviewID, fileID)
	if err != nil {
		return err
	}
	serveFile(w, r, f.Filename, "application/octet-stream", f.Data, "attachment")
	return nil
}

func (h *handlers) adminDecideChannelReview(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	id, err := uuidParam(r, "reviewId")
	if err != nil {
		return err
	}
	var in struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	review, err := h.deps.Admin.DecideChannelReview(r.Context(), actor, id, in.Decision, in.Reason)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"review": review})
	return nil
}

func (h *handlers) adminGetChannelListings(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	out, err := h.deps.Admin.ChannelListings(r.Context(), actor)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (h *handlers) adminSetChannelListings(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	var in struct {
		Enabled *bool `json:"enabled"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	if in.Enabled == nil {
		return apierr.Validation("Say whether channel listings are on or off.")
	}
	out, err := h.deps.Admin.SetChannelListings(r.Context(), actor, *in.Enabled)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}
