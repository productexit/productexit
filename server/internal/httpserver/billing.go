package httpserver

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/service"
)

func (h *handlers) billing() (*service.BillingService, error) {
	if h.deps.Billing == nil {
		return nil, apierr.Unavailable("Payments are not configured.")
	}
	return h.deps.Billing, nil
}

// billingPublicRoutes: the catalog is public so pricing pages need no account.
func (h *handlers) billingPublicRoutes(r chi.Router) {
	r.Get("/billing/products", h.billingCatalog)
}

func (h *handlers) billingRoutes(r chi.Router) {
	r.With(h.limitUser("checkout_user")).Post("/billing/checkout", withUser(h.billingCheckout))
	r.Get("/billing/checkout/{sessionId}", withUser(h.billingCheckoutStatus))
	r.Get("/me/billing", withUser(h.myBilling))
	r.With(h.limitUser("checkout_user")).Post("/me/billing/portal", withUser(h.billingPortal))
}

func (h *handlers) billingAdminRoutes(r chi.Router) {
	r.Get("/billing/products", withUser(h.adminBillingProducts))
	r.Put("/billing/products/{key}", withUser(h.adminSaveBillingProduct))
	r.Get("/billing/entitlements", withUser(h.adminEntitlements))
	r.Post("/billing/entitlements", withUser(h.adminGrantEntitlement))
	r.Post("/billing/entitlements/{entitlementId}/revoke", withUser(h.adminRevokeEntitlement))
}

func (h *handlers) billingCatalog(w http.ResponseWriter, r *http.Request) {
	billing, err := h.billing()
	if err == nil {
		var items any
		if items, err = billing.Catalog(r.Context(), true); err == nil {
			writeJSON(w, http.StatusOK, map[string]any{"products": items})
			return
		}
	}
	apierr.Write(w, r, err)
}

func (h *handlers) billingCheckout(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	billing, err := h.billing()
	if err != nil {
		return err
	}
	var req struct {
		ProductKey string `json:"productKey"`
		Context    struct {
			ProductID  *uuid.UUID `json:"productId"`
			ReturnPath string     `json:"returnPath"`
		} `json:"context"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	res, err := billing.Checkout(r.Context(), userID, service.CheckoutInput{
		ProductKey: req.ProductKey, ProductID: req.Context.ProductID, ReturnPath: req.Context.ReturnPath,
	})
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, res)
	return nil
}

func (h *handlers) billingCheckoutStatus(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	billing, err := h.billing()
	if err != nil {
		return err
	}
	st, err := billing.CheckoutStatus(r.Context(), userID, chi.URLParam(r, "sessionId"))
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, st)
	return nil
}

func (h *handlers) myBilling(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	billing, err := h.billing()
	if err != nil {
		return err
	}
	b, err := billing.Mine(r.Context(), userID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, b)
	return nil
}

func (h *handlers) billingPortal(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	billing, err := h.billing()
	if err != nil {
		return err
	}
	url, err := billing.PortalURL(r.Context(), userID)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"url": url})
	return nil
}

func (h *handlers) adminBillingProducts(w http.ResponseWriter, r *http.Request, _ uuid.UUID) error {
	billing, err := h.billing()
	if err != nil {
		return err
	}
	items, err := billing.Catalog(r.Context(), false)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"products": items})
	return nil
}

func (h *handlers) adminSaveBillingProduct(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	billing, err := h.billing()
	if err != nil {
		return err
	}
	var req struct {
		Name        string         `json:"name"`
		Description string         `json:"description"`
		Kind        string         `json:"kind"`
		AmountCents int64          `json:"amountCents"`
		Currency    string         `json:"currency"`
		Interval    string         `json:"interval"`
		Active      bool           `json:"active"`
		Metadata    map[string]any `json:"metadata"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	p, err := billing.SaveProduct(r.Context(), actorID, chi.URLParam(r, "key"), service.ProductInput{
		Name: req.Name, Description: req.Description, Kind: req.Kind, AmountCents: req.AmountCents,
		Currency: req.Currency, Interval: req.Interval, Active: req.Active, Metadata: req.Metadata,
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, p)
	return nil
}

func (h *handlers) adminEntitlements(w http.ResponseWriter, r *http.Request, _ uuid.UUID) error {
	userID, err := uuid.Parse(r.URL.Query().Get("userId"))
	if err != nil {
		return apierr.Validation("userId is required.")
	}
	items, err := h.deps.Entitlements.ForUser(r.Context(), userID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"entitlements": items})
	return nil
}

func (h *handlers) adminGrantEntitlement(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	var req struct {
		UserID      uuid.UUID  `json:"userId"`
		ProductKey  string     `json:"productKey"`
		SubjectType string     `json:"subjectType"`
		SubjectID   uuid.UUID  `json:"subjectId"`
		EndsAt      *time.Time `json:"endsAt"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	e, err := h.deps.Entitlements.Grant(r.Context(), actorID, service.GrantInput{
		UserID: req.UserID, ProductKey: req.ProductKey, SubjectType: req.SubjectType, SubjectID: req.SubjectID, EndsAt: req.EndsAt,
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, e)
	return nil
}

func (h *handlers) adminRevokeEntitlement(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	id, err := uuidParam(r, "entitlementId")
	if err != nil {
		return err
	}
	e, err := h.deps.Entitlements.Revoke(r.Context(), actorID, id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, e)
	return nil
}

// stripeWebhook is one endpoint for everything Stripe sends. Identity events
// go to the identity service; the rest (checkout, invoices, subscriptions,
// refunds) to billing. Each verifies the signature itself.
func (h *handlers) stripeWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		apierr.Write(w, r, apierr.BadRequest("Invalid Stripe event."))
		return
	}
	var head struct {
		Type string `json:"type"`
	}
	_ = json.Unmarshal(body, &head)
	sig := r.Header.Get("Stripe-Signature")
	if strings.HasPrefix(head.Type, "identity.") {
		identity, err := h.identityService()
		if err == nil {
			err = identity.HandleWebhook(r.Context(), body, sig)
		}
		if err != nil {
			apierr.Write(w, r, err)
			return
		}
		w.WriteHeader(http.StatusOK)
		return
	}
	billing, err := h.billing()
	if err == nil {
		err = billing.HandleWebhook(r.Context(), body, sig)
	}
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}
