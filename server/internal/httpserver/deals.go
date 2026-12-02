package httpserver

import (
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/service"
)

func (h *handlers) listDeals(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	deals, err := h.deps.Deals.List(r.Context(), userID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"deals": deals})
	return nil
}

// dealAction wraps deal-room handlers: parse IDs, run, return the refreshed deal.
func (h *handlers) dealAction(params []string, fn func(w http.ResponseWriter, r *http.Request, userID uuid.UUID, ids []uuid.UUID) (models.Deal, error)) http.HandlerFunc {
	return withUser(func(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
		parsed, err := ids(r, params...)
		if err != nil {
			return err
		}
		d, err := fn(w, r, userID, parsed)
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, map[string]any{"deal": d})
		return nil
	})
}

type textBody struct {
	Body string `json:"body"`
}

func (h *handlers) dealRoutes(r chi.Router) {
	deal := []string{"dealId"}
	item := []string{"dealId", "itemId"}

	r.Get("/deals", withUser(h.listDeals))
	r.Get("/deals/{dealId}", h.dealAction(deal, func(_ http.ResponseWriter, r *http.Request, u uuid.UUID, id []uuid.UUID) (models.Deal, error) {
		return h.deps.Deals.Get(r.Context(), u, id[0])
	}))
	r.Post("/deals/{dealId}/agreements/{kind}/sign", h.dealAction(deal, func(w http.ResponseWriter, r *http.Request, u uuid.UUID, id []uuid.UUID) (models.Deal, error) {
		var in service.Signing
		if r.ContentLength != 0 {
			if err := decodeJSON(w, r, &in); err != nil {
				return models.Deal{}, err
			}
		}
		h.stampSigning(r, &in)
		return h.deps.Deals.SignAgreement(r.Context(), u, id[0], chi.URLParam(r, "kind"), in)
	}))
	r.Put("/deals/{dealId}/agreement-fields/{key}", h.dealAction(deal, func(w http.ResponseWriter, r *http.Request, u uuid.UUID, id []uuid.UUID) (models.Deal, error) {
		var in struct {
			Value string `json:"value"`
		}
		if err := decodeJSON(w, r, &in); err != nil {
			return models.Deal{}, err
		}
		return h.deps.Deals.SetAgreementField(r.Context(), u, id[0], chi.URLParam(r, "key"), in.Value)
	}))
	r.Post("/deals/{dealId}/escrow", h.dealAction(deal, func(_ http.ResponseWriter, r *http.Request, u uuid.UUID, id []uuid.UUID) (models.Deal, error) {
		escrow, err := h.escrowService()
		if err != nil {
			return models.Deal{}, err
		}
		return escrow.Start(r.Context(), u, id[0])
	}))
	r.Post("/deals/{dealId}/escrow/refresh", h.dealAction(deal, func(_ http.ResponseWriter, r *http.Request, u uuid.UUID, id []uuid.UUID) (models.Deal, error) {
		escrow, err := h.escrowService()
		if err != nil {
			return h.deps.Deals.Get(r.Context(), u, id[0])
		}
		return escrow.Refresh(r.Context(), u, id[0])
	}))
	r.Post("/deals/{dealId}/items/{itemId}/send", h.dealAction(item, func(w http.ResponseWriter, r *http.Request, u uuid.UUID, id []uuid.UUID) (models.Deal, error) {
		var in struct {
			Note string `json:"note"`
		}
		if r.ContentLength != 0 { // the note is optional
			if err := decodeJSON(w, r, &in); err != nil {
				return models.Deal{}, err
			}
		}
		return h.deps.Deals.MarkSent(r.Context(), u, id[0], id[1], in.Note)
	}))
	r.Post("/deals/{dealId}/items/{itemId}/unsend", h.dealAction(item, func(_ http.ResponseWriter, r *http.Request, u uuid.UUID, id []uuid.UUID) (models.Deal, error) {
		return h.deps.Deals.Unsend(r.Context(), u, id[0], id[1])
	}))
	r.Post("/deals/{dealId}/items/{itemId}/confirm", h.dealAction(item, func(_ http.ResponseWriter, r *http.Request, u uuid.UUID, id []uuid.UUID) (models.Deal, error) {
		return h.deps.Deals.Confirm(r.Context(), u, id[0], id[1])
	}))
	r.Post("/deals/{dealId}/items/{itemId}/unconfirm", h.dealAction(item, func(_ http.ResponseWriter, r *http.Request, u uuid.UUID, id []uuid.UUID) (models.Deal, error) {
		return h.deps.Deals.Unconfirm(r.Context(), u, id[0], id[1])
	}))
	r.Post("/deals/{dealId}/messages", h.dealAction(deal, func(w http.ResponseWriter, r *http.Request, u uuid.UUID, id []uuid.UUID) (models.Deal, error) {
		var in textBody
		if err := decodeJSON(w, r, &in); err != nil {
			return models.Deal{}, err
		}
		return h.deps.Deals.PostMessage(r.Context(), u, id[0], in.Body)
	}))
	r.Post("/deals/{dealId}/issues", h.dealAction(deal, func(w http.ResponseWriter, r *http.Request, u uuid.UUID, id []uuid.UUID) (models.Deal, error) {
		var in struct {
			Reason string `json:"reason"`
		}
		if err := decodeJSON(w, r, &in); err != nil {
			return models.Deal{}, err
		}
		return h.deps.Deals.RaiseIssue(r.Context(), u, id[0], in.Reason)
	}))
	r.Post("/deals/{dealId}/loi", h.dealAction(deal, func(w http.ResponseWriter, r *http.Request, u uuid.UUID, id []uuid.UUID) (models.Deal, error) {
		var in service.LOIInput
		if err := decodeJSON(w, r, &in); err != nil {
			return models.Deal{}, err
		}
		return h.deps.Deals.EditLOI(r.Context(), u, id[0], in)
	}))
	r.Post("/deals/{dealId}/loi/sign", h.dealAction(deal, func(w http.ResponseWriter, r *http.Request, u uuid.UUID, id []uuid.UUID) (models.Deal, error) {
		var in service.Signing
		if err := decodeJSON(w, r, &in); err != nil {
			return models.Deal{}, err
		}
		h.stampSigning(r, &in)
		return h.deps.Deals.SignLOI(r.Context(), u, id[0], in)
	}))
	r.Post("/deals/{dealId}/loi/proceed", h.dealAction(deal, func(_ http.ResponseWriter, r *http.Request, u uuid.UUID, id []uuid.UUID) (models.Deal, error) {
		return h.deps.Deals.Proceed(r.Context(), u, id[0])
	}))
	r.Post("/deals/{dealId}/loi/proceed/confirm", h.dealAction(deal, func(_ http.ResponseWriter, r *http.Request, u uuid.UUID, id []uuid.UUID) (models.Deal, error) {
		return h.deps.Deals.ConfirmProceed(r.Context(), u, id[0])
	}))
	r.Post("/deals/{dealId}/loi/walk-away", h.dealAction(deal, func(w http.ResponseWriter, r *http.Request, u uuid.UUID, id []uuid.UUID) (models.Deal, error) {
		var in struct {
			Reason string `json:"reason"`
		}
		if err := decodeJSON(w, r, &in); err != nil {
			return models.Deal{}, err
		}
		return h.deps.Deals.WalkAway(r.Context(), u, id[0], in.Reason)
	}))
	r.Post("/deals/{dealId}/exclusivity", h.dealAction(deal, func(w http.ResponseWriter, r *http.Request, u uuid.UUID, id []uuid.UUID) (models.Deal, error) {
		var in service.ExclusivityInput
		if err := decodeJSON(w, r, &in); err != nil {
			return models.Deal{}, err
		}
		h.stampSigning(r, &in.Signing)
		return h.deps.Deals.ProposeExclusivity(r.Context(), u, id[0], in)
	}))
	r.Post("/deals/{dealId}/exclusivity/sign", h.dealAction(deal, func(w http.ResponseWriter, r *http.Request, u uuid.UUID, id []uuid.UUID) (models.Deal, error) {
		var in service.Signing
		if err := decodeJSON(w, r, &in); err != nil {
			return models.Deal{}, err
		}
		h.stampSigning(r, &in)
		return h.deps.Deals.SignExclusivity(r.Context(), u, id[0], in)
	}))
}

func (h *handlers) escrowService() (*service.EscrowService, error) {
	if h.deps.Escrow == nil {
		return nil, apierr.Unavailable("Escrow funding is not configured.")
	}
	return h.deps.Escrow, nil
}

// escrowWebhook takes Escrow.com's notifications. The secret token in the
// path authenticates them; the body only names the transaction to re-fetch.
func (h *handlers) escrowWebhook(w http.ResponseWriter, r *http.Request) {
	escrow, err := h.escrowService()
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		apierr.Write(w, r, apierr.BadRequest("Invalid webhook body."))
		return
	}
	if err := escrow.HandleWebhook(r.Context(), chi.URLParam(r, "token"), body); err != nil {
		apierr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}
