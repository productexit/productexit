package httpserver

import (
	"bytes"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/service"
)

// ndaRoutes are the authenticated NDA routes: buyers read and sign a listing's
// NDA; sellers configure it and decide who sees the confidential details.
func (h *handlers) ndaRoutes(r chi.Router) {
	r.Get("/listings/{listingId}/nda", withUser(func(w http.ResponseWriter, r *http.Request, _ uuid.UUID) error {
		id, err := uuidParam(r, "listingId")
		if err != nil {
			return err
		}
		a, err := h.deps.NDAs.Agreement(r.Context(), id)
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, map[string]any{"agreement": a})
		return nil
	}))
	r.Get("/listings/{listingId}/nda/document", withUser(func(w http.ResponseWriter, r *http.Request, _ uuid.UUID) error {
		id, err := uuidParam(r, "listingId")
		if err != nil {
			return err
		}
		d, err := h.deps.NDAs.Document(r.Context(), id)
		if err != nil {
			return err
		}
		serveFile(w, r, d.Filename, d.ContentType, d.Data, "inline")
		return nil
	}))
	r.Post("/listings/{listingId}/nda/sign", withUser(func(w http.ResponseWriter, r *http.Request, u uuid.UUID) error {
		id, err := uuidParam(r, "listingId")
		if err != nil {
			return err
		}
		var in service.Signing
		if err := decodeJSON(w, r, &in); err != nil {
			return err
		}
		h.stampSigning(r, &in)
		if err := h.deps.NDAs.Sign(r.Context(), id, u, in); err != nil {
			return err
		}
		d, err := h.deps.Listings.Detail(r.Context(), id, &u)
		if err != nil {
			return err
		}
		if err := h.deps.Listings.ApplyDisplay(r.Context(), &d, r.URL.Query().Get("currency")); err != nil {
			return err
		}
		writeJSON(w, http.StatusCreated, map[string]any{"listing": d})
		return nil
	}))

	r.Put("/studio/products/{productId}/nda", h.productAction(func(r *http.Request, w http.ResponseWriter, u, p uuid.UUID) (models.StudioProduct, error) {
		var in struct {
			Mode   string   `json:"mode"`
			Hidden []string `json:"hidden"`
		}
		if err := decodeJSON(w, r, &in); err != nil {
			return models.StudioProduct{}, err
		}
		return h.deps.Studio.SetNDA(r.Context(), u, p, in.Mode, in.Hidden)
	}))
	r.With(h.limitUser("upload_user")).Post("/studio/products/{productId}/nda/document", h.productAction(h.uploadNDADocument))
	r.Post("/studio/products/{productId}/nda/document/confirm-blanks", h.productAction(func(r *http.Request, _ http.ResponseWriter, u, p uuid.UUID) (models.StudioProduct, error) {
		return h.deps.Studio.ConfirmNDABlanks(r.Context(), u, p)
	}))

	r.Get("/studio/ndas", withUser(func(w http.ResponseWriter, r *http.Request, u uuid.UUID) error {
		ndas, err := h.deps.NDAs.ForSeller(r.Context(), u)
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, map[string]any{"ndas": ndas})
		return nil
	}))
	r.Post("/studio/ndas/{signatureId}/approve", h.decideNDA(true))
	r.Post("/studio/ndas/{signatureId}/decline", h.decideNDA(false))
	r.Get("/studio/ndas/{signatureId}/document", withUser(func(w http.ResponseWriter, r *http.Request, u uuid.UUID) error {
		id, err := uuidParam(r, "signatureId")
		if err != nil {
			return err
		}
		f, err := h.deps.NDAs.SignedDocument(r.Context(), u, id)
		if err != nil {
			return err
		}
		serveFile(w, r, f.Filename, f.ContentType, f.Data, "attachment")
		return nil
	}))
}

// ndaTemplate returns the built-in NDA with placeholders, so sellers can read
// it before choosing it. Public: it holds nothing about any listing.
func (h *handlers) ndaTemplate(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"text": service.BuiltinNDAText(service.NDAParties{
		Discloser: "[Seller's name]", ListingID: "[listing]", ListingURL: "[listing link]",
	})})
}

func (h *handlers) decideNDA(approve bool) http.HandlerFunc {
	return withUser(func(w http.ResponseWriter, r *http.Request, u uuid.UUID) error {
		id, err := uuidParam(r, "signatureId")
		if err != nil {
			return err
		}
		nda, err := h.deps.NDAs.Decide(r.Context(), u, id, approve)
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, map[string]any{"nda": nda})
		return nil
	})
}

func (h *handlers) uploadNDADocument(r *http.Request, w http.ResponseWriter, userID, productID uuid.UUID) (models.StudioProduct, error) {
	r.Body = http.MaxBytesReader(w, r.Body, models.MaxNDADocumentBytes+64<<10)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		return models.StudioProduct{}, apierr.Validation("Upload a PDF under 10 MB.")
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	file, header, err := r.FormFile("file")
	if err != nil {
		return models.StudioProduct{}, apierr.Validation("Choose a PDF to upload.")
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, models.MaxNDADocumentBytes+1))
	if err != nil {
		return models.StudioProduct{}, err
	}
	confirm := r.FormValue("confirmBlanks") == "true"
	return h.deps.Studio.UploadNDADocumentConfirmed(r.Context(), userID, productID, header.Filename, data, confirm)
}

// serveFile sends stored bytes. The sandbox CSP keeps a crafted PDF or text
// file from running script on our origin.
func serveFile(w http.ResponseWriter, r *http.Request, filename, contentType string, data []byte, disposition string) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": filename}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
}
