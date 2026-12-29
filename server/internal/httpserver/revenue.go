package httpserver

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/service"
	"github.com/productexit/productexit/server/internal/turnstile"
	"github.com/productexit/productexit/server/internal/valuation"
)

// connectStripe serves POST /studio/products/{productId}/sources/stripe/connect.
func (h *handlers) connectStripe(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, err := uuidParam(r, "productId")
	if err != nil {
		return err
	}
	url, err := h.deps.Revenue.StripeAuthorizeURL(r.Context(), userID, productID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": url})
	return nil
}

// sourceKind maps the {kind} path segment to a source kind.
func sourceKind(r *http.Request) (string, error) {
	switch k := chi.URLParam(r, "kind"); k {
	case "stripe", "paddle", "lemon_squeezy", "dodo_payments":
		return k, nil
	default:
		return "", apierr.NotFound("Unknown source.")
	}
}

// connectAPIKeySource serves POST /studio/products/{productId}/sources/{kind}/api-key
// for stripe, paddle, lemon_squeezy and dodo_payments. The key is never echoed back.
func (h *handlers) connectAPIKeySource(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, err := uuidParam(r, "productId")
	if err != nil {
		return err
	}
	kind, err := sourceKind(r)
	if err != nil {
		return err
	}
	var req struct {
		APIKey string `json:"apiKey"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := h.deps.Revenue.ConnectAPIKey(r.Context(), userID, productID, kind, req.APIKey); err != nil {
		return err
	}
	p, err := h.deps.Studio.Product(r.Context(), userID, productID)
	if err != nil {
		return err
	}
	writeProduct(w, http.StatusOK, p)
	return nil
}

// disconnectAPIKeySource serves DELETE /studio/products/{productId}/sources/{kind}.
func (h *handlers) disconnectAPIKeySource(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, err := uuidParam(r, "productId")
	if err != nil {
		return err
	}
	kind, err := sourceKind(r)
	if err != nil {
		return err
	}
	if err := h.deps.Revenue.DisconnectAPIKey(r.Context(), userID, productID, kind); err != nil {
		return err
	}
	p, err := h.productAfterDisconnect(r.Context(), userID, productID)
	if err != nil {
		return err
	}
	writeProduct(w, http.StatusOK, p)
	return nil
}

// disconnectStripe serves DELETE /studio/products/{productId}/sources/stripe.
func (h *handlers) disconnectStripe(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, err := uuidParam(r, "productId")
	if err != nil {
		return err
	}
	if err := h.deps.Revenue.DisconnectStripe(r.Context(), userID, productID); err != nil {
		return err
	}
	p, err := h.productAfterDisconnect(r.Context(), userID, productID)
	if err != nil {
		return err
	}
	writeProduct(w, http.StatusOK, p)
	return nil
}

// productAfterDisconnect is the Studio product for the caller, or their
// archive copy when a sale has already moved ownership to the buyer.
func (h *handlers) productAfterDisconnect(ctx context.Context, userID, productID uuid.UUID) (models.StudioProduct, error) {
	p, err := h.deps.Studio.Product(ctx, userID, productID)
	if err == nil {
		return p, nil
	}
	var apiErr *apierr.Error
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
		return h.deps.Studio.ArchiveProduct(ctx, userID, productID)
	}
	return models.StudioProduct{}, err
}

// stripeCallback serves GET /api/v1/oauth/stripe/callback. It has no bearer
// token (the browser was redirected here by Stripe), so the signed state is
// what authenticates it. It always answers with a redirect to the listing page.
func (h *handlers) stripeCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("error") != "" { // the seller declined on Stripe's page
		productID, _, _ := h.deps.Revenue.StateProduct(q.Get("state"))
		http.Redirect(w, r, service.RedirectAfterConnect(productID, "declined"), http.StatusFound)
		return
	}
	productID, err := h.deps.Revenue.StripeCallback(r.Context(), q.Get("code"), q.Get("state"))
	outcome := "connected"
	if err != nil {
		outcome = "error"
		var ae *apierr.Error
		if errors.As(err, &ae) && ae.Code == "SOURCE_ALREADY_LINKED" {
			outcome = "already_linked"
		}
		h.deps.Logger.WarnContext(r.Context(), "stripe connect callback failed", "err", err)
	}
	http.Redirect(w, r, service.RedirectAfterConnect(productID, outcome), http.StatusFound)
}

// stripeConnectWebhook serves POST /api/v1/webhooks/stripe/connect.
func (h *handlers) stripeConnectWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		apierr.Write(w, r, apierr.BadRequest("Invalid Stripe event."))
		return
	}
	if err := h.deps.Revenue.HandleConnectWebhook(r.Context(), body, r.Header.Get("Stripe-Signature")); err != nil {
		apierr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// calculateValuation serves POST /api/v1/valuation. Nothing is stored.
func (h *handlers) calculateValuation(w http.ResponseWriter, r *http.Request) {
	var in struct {
		valuation.Inputs
		TurnstileToken string `json:"turnstileToken"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		apierr.Write(w, r, err)
		return
	}
	if err := h.verifyTurnstile(r, in.TurnstileToken, turnstile.ActionValuation); err != nil {
		apierr.Write(w, r, err)
		return
	}
	res, err := h.deps.Valuation.Calculate(r.Context(), in.Inputs)
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": res})
}

// valuationReport serves POST /api/v1/valuation/report: the visitor leaves an
// email and gets the report. This is the only call that stores their inputs.
func (h *handlers) valuationReport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email            string `json:"email"`
		ConsentMarketing bool   `json:"consentMarketing"`
		// SubscribeDigest is separate from ConsentMarketing, which installed
		// apps send for "occasional tips": that isn't asking for the digest.
		SubscribeDigest bool             `json:"subscribeDigest"`
		Inputs          valuation.Inputs `json:"inputs"`
		TurnstileToken  string           `json:"turnstileToken"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		apierr.Write(w, r, err)
		return
	}
	if err := h.verifyTurnstile(r, req.TurnstileToken, turnstile.ActionValuationReport); err != nil {
		apierr.Write(w, r, err)
		return
	}
	res, err := h.deps.Valuation.CaptureLead(r.Context(), req.Email, req.Inputs, req.ConsentMarketing)
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	if req.SubscribeDigest {
		h.subscribeFromValuation(r, req.Email)
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"result": res})
}

// subscribeFromValuation emails the digest's confirmation link. The report has
// been accepted by now, so a failure here is logged and never returned.
func (h *handlers) subscribeFromValuation(r *http.Request, rawEmail string) {
	svc, err := h.newsletterService()
	var email string
	if err == nil {
		email, err = service.NormalizeNewsletterEmail(rawEmail)
	}
	if err == nil {
		err = h.checkLimit(r, "newsletter_email", email)
	}
	if err == nil {
		err = svc.Subscribe(r.Context(), email, "valuation")
	}
	if err != nil {
		h.deps.Logger.WarnContext(r.Context(), "digest signup from the valuation report failed", "err", err)
	}
}

// adminValuationLeads serves GET /api/v1/admin/valuation-leads.
func (h *handlers) adminValuationLeads(w http.ResponseWriter, r *http.Request, _ uuid.UUID) error {
	limit, err := int64Param(r.URL.Query(), "limit")
	if err != nil {
		return err
	}
	offset, err := int64Param(r.URL.Query(), "offset")
	if err != nil {
		return err
	}
	leads, total, err := h.deps.Valuation.Leads(r.Context(), int(limit), int(offset))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"leads": leads, "total": total})
	return nil
}
