package httpserver

import (
	"io"
	"net/http"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/service"
)

func (h *handlers) buyerService() (*service.BuyerService, error) {
	if h.deps.Buyers == nil {
		return nil, apierr.Unavailable("Buyer profiles are not configured.")
	}
	return h.deps.Buyers, nil
}

func (h *handlers) getBuyerProfile(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	buyers, err := h.buyerService()
	if err != nil {
		return err
	}
	profile, err := buyers.Get(r.Context(), userID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]models.BuyerProfile{"profile": profile})
	return nil
}

func (h *handlers) saveBuyerProfile(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	buyers, err := h.buyerService()
	if err != nil {
		return err
	}
	var in service.BuyerProfileInput
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	profile, err := buyers.Save(r.Context(), userID, in)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]models.BuyerProfile{"profile": profile})
	return nil
}

func (h *handlers) uploadProof(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	buyers, err := h.buyerService()
	if err != nil {
		return err
	}
	const maxProof = int64(models.MaxProofDocumentBytes)
	r.Body = http.MaxBytesReader(w, r.Body, maxProof+512)
	if err := r.ParseMultipartForm(maxProof); err != nil {
		return apierr.Validation("Upload a PDF or image under 10 MB.")
	}
	file, header, err := r.FormFile("statement")
	if err != nil {
		return apierr.Validation("Choose a statement to upload.")
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, maxProof+1))
	if err != nil {
		return apierr.Validation("Upload a PDF or image under 10 MB.")
	}
	name := ""
	if header != nil {
		name = header.Filename
	}
	profile, err := buyers.UploadProof(r.Context(), userID, name, data)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]models.BuyerProfile{"profile": profile})
	return nil
}

func (h *handlers) adminProofs(w http.ResponseWriter, r *http.Request, _ uuid.UUID) error {
	buyers, err := h.buyerService()
	if err != nil {
		return err
	}
	proofs, err := buyers.ListProofs(r.Context(), r.URL.Query().Get("status"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string][]models.AdminProof{"proofs": proofs})
	return nil
}

func (h *handlers) adminProofDocument(w http.ResponseWriter, r *http.Request, _ uuid.UUID) error {
	buyers, err := h.buyerService()
	if err != nil {
		return err
	}
	id, err := uuidParam(r, "proofId")
	if err != nil {
		return err
	}
	doc, err := buyers.ProofDocument(r.Context(), id)
	if err != nil {
		return err
	}
	serveFile(w, r, doc.Filename, doc.ContentType, doc.Data, "inline")
	return nil
}

func (h *handlers) adminReviewProof(w http.ResponseWriter, r *http.Request, adminID uuid.UUID) error {
	buyers, err := h.buyerService()
	if err != nil {
		return err
	}
	id, err := uuidParam(r, "proofId")
	if err != nil {
		return err
	}
	var in struct {
		Decision string `json:"decision"`
		Tier     string `json:"tier"`
		Reason   string `json:"reason"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	proof, err := buyers.ReviewProof(r.Context(), adminID, id, in.Decision, in.Tier, in.Reason)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]models.AdminProof{"proof": proof})
	return nil
}
