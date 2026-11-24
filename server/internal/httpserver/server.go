// Package httpserver wires the chi router, middleware, and HTTP handlers.
// Handlers only decode input, call services, and encode output.
package httpserver

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"github.com/sellbility/sellbility/server/internal/apierr"
	"github.com/sellbility/sellbility/server/internal/auth"
	"github.com/sellbility/sellbility/server/internal/service"
)

// Pinger is satisfied by *pgxpool.Pool.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Deps are the dependencies the HTTP layer needs.
type Deps struct {
	Logger          *slog.Logger
	DB              Pinger
	Auth            *service.AuthService
	Listings        *service.ListingService
	Settings        *service.SettingsService
	Offers          *service.OfferService
	Messages        *service.MessageService
	Studio          *service.StudioService
	Autofill        *service.AutofillService
	Deals           *service.DealService
	Escrow          *service.EscrowService
	Auctions        *service.AuctionService
	Profiles        *service.ProfileService
	Identity        *service.IdentityService
	NDAs            *service.NDAService
	Admin           *service.AdminService
	Signer          *auth.Signer
	PublicWebOrigin string
	CookieSecure    bool
	OpenAPISpec     []byte
}

// NewHandler builds the root HTTP handler.
func NewHandler(d Deps) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(accessLog(d.Logger))
	r.Use(middleware.Recoverer)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{d.PublicWebOrigin},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Authorization", "Content-Type", "X-Request-Id"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		apierr.Write(w, r, apierr.NotFound("No route matches "+r.URL.Path+"."))
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		apierr.Write(w, r, apierr.New(http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed."))
	})

	h := &handlers{deps: d}

	r.Get("/health", h.health)
	r.Get("/health/ready", h.ready)
	r.Get("/api/openapi.yaml", h.openAPI)

	r.Route("/api/v1", func(r chi.Router) {
		r.Route("/auth", func(r chi.Router) {
			r.Post("/signup", h.signup)
			r.Post("/login", h.login)
			r.Post("/refresh", h.refresh)
			r.Post("/logout", h.logout)
		})

		// Public marketplace: browsing needs no account.
		r.Get("/settings", h.publicSettings)
		r.Get("/listings", h.listListings)
		r.Get("/listings/facets", h.listingFacets)
		r.With(OptionalAuth(d.Signer)).Get("/listings/{listingId}", h.getListing)
		r.Get("/profiles/{userId}", h.publicProfile)
		r.Get("/avatars/{userId}", h.avatar)
		r.Get("/logos/{productId}", h.logo)
		r.Get("/product-images/{imageId}", h.productImage)
		r.Get("/nda/template", h.ndaTemplate)
		r.Post("/webhooks/checkr", h.checkrWebhook)
		r.Post("/webhooks/stripe", h.stripeWebhook)
		r.Post("/webhooks/escrowcom/{token}", h.escrowWebhook)

		// Authenticated routes.
		r.Group(func(r chi.Router) {
			r.Use(RequireAuth(d.Signer))
			r.Use(h.requireActive)
			r.Get("/me", h.me)
			r.Patch("/me", withUser(h.updateProfile))
			r.Get("/me/settings", withUser(h.getAccountSettings))
			r.Put("/me/settings", withUser(h.updateAccountSettings))
			r.Post("/me/password", withUser(h.changePassword))
			r.Post("/me/avatar", withUser(h.uploadAvatar))
			r.Post("/me/background-check", withUser(h.startBackgroundCheck))
			r.Post("/me/identity-verification", withUser(h.startIdentityVerification))
			r.Post("/me/identity-verification/refresh", withUser(h.refreshIdentityVerification))

			r.Post("/listings/{listingId}/offers", withUser(h.makeOffer))
			r.Post("/listings/{listingId}/bids", withUser(h.placeBid))
			r.Get("/me/offers", withUser(h.myOffers))
			r.Post("/offers/{offerId}/withdraw", withUser(h.withdrawOffer))
			r.Post("/offers/{offerId}/accept", withUser(h.acceptOffer))
			r.Post("/offers/{offerId}/decline", withUser(h.declineOffer))

			h.messageRoutes(r)
			h.studioRoutes(r)
			h.ndaRoutes(r)
			h.dealRoutes(r)

			r.Route("/admin", func(r chi.Router) {
				r.Use(h.requireAdmin)
				r.Get("/users", withUser(h.listAdminUsers))
				r.Get("/users/{userId}", withUser(h.getAdminUser))
				r.Patch("/users/{userId}", withUser(h.setUserRole))
				r.Post("/users/{userId}/suspend", withUser(h.suspendUser))
				r.Post("/users/{userId}/reinstate", withUser(h.reinstateUser))
				r.Get("/integrations", withUser(h.listIntegrations))
				r.Put("/integrations", withUser(h.updateIntegrations))
				r.Get("/email-templates", withUser(h.listEmailTemplates))
				r.Put("/email-templates/{key}", withUser(h.saveEmailTemplate))
				r.Delete("/email-templates/{key}", withUser(h.resetEmailTemplate))
				r.Post("/email-templates/{key}/preview", withUser(h.previewEmailTemplate))
				r.Post("/email-templates/{key}/test", withUser(h.testEmailTemplate))
			})
		})
	})

	return r
}

type handlers struct {
	deps Deps
}
