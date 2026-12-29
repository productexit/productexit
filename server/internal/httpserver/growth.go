package httpserver

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/service"
	"github.com/productexit/productexit/server/internal/turnstile"
)

// ---- newsletter -----------------------------------------------------------

func (h *handlers) newsletterRoutes(r chi.Router) {
	r.With(h.limitIP("newsletter_ip")).Post("/newsletter", h.subscribeNewsletter)
	r.With(h.limitIP("newsletter_token_ip")).Post("/newsletter/confirm", h.confirmNewsletter)
}

// adminNewsletter serves GET /api/v1/admin/newsletter.
func (h *handlers) adminNewsletter(w http.ResponseWriter, r *http.Request, _ uuid.UUID) error {
	svc, err := h.newsletterService()
	if err != nil {
		return err
	}
	out, err := svc.Overview(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (h *handlers) newsletterService() (*service.NewsletterService, error) {
	if h.deps.Newsletter == nil {
		return nil, apierr.Unavailable("The newsletter is not configured.")
	}
	return h.deps.Newsletter, nil
}

// subscribeNewsletter always answers 202 for a valid address.
func (h *handlers) subscribeNewsletter(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email          string `json:"email"`
		Source         string `json:"source"`
		TurnstileToken string `json:"turnstileToken"`
	}
	err := decodeJSON(w, r, &in)
	if err == nil {
		err = h.verifyTurnstile(r, in.TurnstileToken, turnstile.ActionNewsletter)
	}
	var svc *service.NewsletterService
	if err == nil {
		svc, err = h.newsletterService()
	}
	var email string
	if err == nil {
		email, err = service.NormalizeNewsletterEmail(in.Email)
	}
	if err == nil {
		err = h.checkLimit(r, "newsletter_email", email)
	}
	if err == nil {
		err = svc.Subscribe(r.Context(), email, in.Source)
	}
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
}

func (h *handlers) confirmNewsletter(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	svc, err := h.newsletterService()
	if err == nil {
		err = decodeJSON(w, r, &in)
	}
	if err == nil {
		err = svc.Confirm(r.Context(), in.Token)
	}
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- matchmaking ----------------------------------------------------------

func (h *handlers) matchingRoutes(r chi.Router) {
	r.Get("/studio/products/{productId}/matches", withUser(h.listingMatches))
	r.With(h.limitUser("invite_user")).Post("/studio/products/{productId}/invitations", withUser(h.inviteBuyers))
	r.Get("/me/invitations", withUser(h.myInvitations))
	r.Post("/me/invitations/{invitationId}/decline", withUser(h.declineInvitation))
}

func (h *handlers) matchingService() (*service.MatchingService, error) {
	if h.deps.Matching == nil {
		return nil, apierr.Unavailable("Matchmaking is not configured.")
	}
	return h.deps.Matching, nil
}

func (h *handlers) listingMatches(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	svc, err := h.matchingService()
	if err != nil {
		return err
	}
	productID, err := uuidParam(r, "productId")
	if err != nil {
		return err
	}
	out, err := svc.Matches(r.Context(), userID, productID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (h *handlers) inviteBuyers(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	svc, err := h.matchingService()
	if err != nil {
		return err
	}
	productID, err := uuidParam(r, "productId")
	if err != nil {
		return err
	}
	var in struct {
		Count int `json:"count"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	out, err := svc.Invite(r.Context(), userID, productID, in.Count)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (h *handlers) myInvitations(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	svc, err := h.matchingService()
	if err != nil {
		return err
	}
	out, err := svc.Invitations(r.Context(), userID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string][]models.Invitation{"invitations": out})
	return nil
}

func (h *handlers) declineInvitation(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	svc, err := h.matchingService()
	if err != nil {
		return err
	}
	id, err := uuidParam(r, "invitationId")
	if err != nil {
		return err
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := svc.Decline(r.Context(), userID, id, in.Reason); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---- partner API ----------------------------------------------------------

func (h *handlers) publicAPIService() (*service.PublicAPIService, error) {
	if h.deps.PublicAPI == nil {
		return nil, apierr.Unavailable("The public API is not configured.")
	}
	return h.deps.PublicAPI, nil
}

// publicAPIRoutes mounts the read-only partner API at /public-api/v1.
func (h *handlers) publicAPIRoutes(r chi.Router) {
	r.Route("/public-api/v1", func(r chi.Router) {
		r.Get("/openapi.yaml", h.publicOpenAPI)
		r.Group(func(r chi.Router) {
			r.Use(h.requireAPIKey)
			r.Get("/listings", h.publicAPIListings)
			r.Get("/listings/{listingId}", h.publicAPIListing)
		})
	})
}

func (h *handlers) publicOpenAPI(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/yaml")
	_, _ = w.Write(h.deps.PublicOpenAPISpec)
}

// requireAPIKey checks the Bearer key and counts the request against its limit.
// A user's access token is not an API key.
func (h *handlers) requireAPIKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		svc, err := h.publicAPIService()
		if err == nil {
			secret, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok {
				secret = "" // refused as an invalid key
			}
			var key models.APIKey
			if key, err = svc.Authenticate(r.Context(), secret, models.ScopeListingsRead); err == nil {
				if ok, retry := h.deps.RateLimits.Allow(r.Context(), "api_key:"+key.ID.String(), key.RateLimit, time.Hour); !ok {
					err = apierr.RateLimited(retry)
				}
			}
		}
		if err != nil {
			apierr.Write(w, r, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func (h *handlers) publicAPIListings(w http.ResponseWriter, r *http.Request) {
	f, err := parseListingFilter(r.URL.Query())
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	page, err := h.deps.PublicAPI.Listings(r.Context(), f)
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (h *handlers) publicAPIListing(w http.ResponseWriter, r *http.Request) {
	listing, err := h.deps.PublicAPI.Listing(r.Context(), chi.URLParam(r, "listingId"))
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	w.Header().Set("Link", "<"+listing.URL+`>; rel="canonical"`)
	writeJSON(w, http.StatusOK, listing)
	h.recordAgentView(r, listing.ID) // a partner's app or agent reading one listing
}

// ---- admin: API keys ------------------------------------------------------

func (h *handlers) apiKeyAdminRoutes(r chi.Router) {
	r.Get("/api-keys", withUser(h.listAPIKeys))
	r.Post("/api-keys", withUser(h.createAPIKey))
	r.Post("/api-keys/{keyId}/revoke", withUser(h.revokeAPIKey))
}

func (h *handlers) listAPIKeys(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	svc, err := h.publicAPIService()
	if err != nil {
		return err
	}
	keys, err := svc.Keys(r.Context(), userID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string][]models.APIKey{"keys": keys})
	return nil
}

func (h *handlers) createAPIKey(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	svc, err := h.publicAPIService()
	if err != nil {
		return err
	}
	var in service.CreateAPIKeyInput
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	out, err := svc.CreateKey(r.Context(), userID, in)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}

func (h *handlers) revokeAPIKey(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	svc, err := h.publicAPIService()
	if err != nil {
		return err
	}
	id, err := uuidParam(r, "keyId")
	if err != nil {
		return err
	}
	if err := svc.RevokeKey(r.Context(), userID, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
