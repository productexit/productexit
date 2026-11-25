// Package httpserver wires the chi router, middleware, and HTTP handlers.
// Handlers only decode input, call services, and encode output.
package httpserver

import (
	"context"
	"log/slog"
	"net/http"
	"net/netip"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/ratelimit"
	"github.com/productexit/productexit/server/internal/service"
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
	Notifications   *service.NotificationService
	Studio          *service.StudioService
	Revenue         *service.RevenueService
	Valuation       *service.ValuationService
	Autofill        *service.AutofillService
	Deals           *service.DealService
	Escrow          *service.EscrowService
	Auctions        *service.AuctionService
	Profiles        *service.ProfileService
	Identity        *service.IdentityService
	NDAs            *service.NDAService
	Admin           *service.AdminService
	RateLimits      *ratelimit.Policy
	SEO             *service.SEOService
	Categories      *service.CategoryService
	Legal           *service.LegalService
	Watch           *service.WatchService
	Buyers          *service.BuyerService
	DataRoom        *service.DataRoomService
	GitHub          *service.GitHubService
	Billing         *service.BillingService
	Entitlements    *service.EntitlementService
	Promotions      *service.PromotionService
	Analytics       *service.AnalyticsService
	MFA             *service.MFAService
	Account         *service.AccountService
	Referrals       *service.ReferralService
	AddOns          *service.AddOnService
	DealStructures  *service.DealStructuresService
	Sold            *service.SoldService
	Guides          *service.GuideService
	Reviews         *service.ReviewService
	TrustedProxies  []netip.Prefix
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
	r.Get("/r/{code}", h.referralLanding)
	r.Get("/health/ready", h.ready)
	r.Get("/api/openapi.yaml", h.openAPI)

	// Search engines and link scrapers: nginx routes these paths here.
	r.Get("/robots.txt", h.robots)
	r.Get("/sitemap.xml", h.sitemapIndex)
	r.Get("/sitemaps/{name}", h.sitemap)

	r.Route("/api/v1", func(r chi.Router) {
		r.Route("/auth", func(r chi.Router) {
			r.With(h.limitIP("signup_ip")).Post("/signup", h.signup)
			r.With(h.limitIP("login_ip")).Post("/login", h.login)
			r.With(h.limitIP("refresh_ip")).Post("/refresh", h.refresh)
			r.Post("/logout", h.logout)
			r.With(h.limitIP("reset_ip")).Post("/password-reset", h.requestPasswordReset)
			r.Post("/password-reset/confirm", h.confirmPasswordReset)
			r.Post("/verify-email", h.verifyEmail)
			r.With(h.limitIP("login_ip")).Post("/login/mfa", h.mfaLogin)
		})

		// Public marketplace: browsing needs no account.
		r.Get("/settings", h.publicSettings)
		h.billingPublicRoutes(r)
		h.soldPublicRoutes(r)
		r.With(OptionalAuth(d.Signer)).Get("/listings", h.listListings)
		r.With(OptionalAuth(d.Signer)).Get("/listings/facets", h.listingFacets)
		r.Get("/listings/featured", h.featuredListings)
		r.With(OptionalAuth(d.Signer)).Get("/listings/{listingId}", h.getListing)
		r.Get("/seo/render", h.seoRender)
		r.Get("/legal", h.listLegal)
		r.Get("/legal/{kind}", h.getLegal)
		r.Get("/legal/{kind}/versions/{version}", h.getLegal)
		r.Get("/og/listings/{file}", h.ogImage)
		r.Get("/categories", h.listCategories)
		r.Get("/categories/{category}", h.getCategory)
		r.Get("/profiles/{userId}", h.publicProfile)
		r.Get("/avatars/{userId}", h.avatar)
		r.Get("/logos/{productId}", h.logo)
		r.Get("/product-images/{imageId}", h.productImage)
		r.Get("/nda/template", h.ndaTemplate)
		r.Get("/email/unsubscribe", h.unsubscribe)
		r.Post("/email/unsubscribe", h.unsubscribe)
		r.Post("/webhooks/checkr", h.checkrWebhook)
		r.Post("/webhooks/stripe", h.stripeWebhook)
		r.Post("/webhooks/stripe/connect", h.stripeConnectWebhook)
		r.Get("/oauth/stripe/callback", h.stripeCallback)
		r.With(h.limitIP("valuation_ip")).Post("/valuation", h.calculateValuation)
		r.With(h.limitIP("valuation_report_ip")).Post("/valuation/report", h.valuationReport)
		r.Post("/webhooks/escrowcom/{token}", h.escrowWebhook)
		r.Post("/webhooks/github", h.githubWebhook)
		r.With(h.limitIP("csp_report_ip")).Post("/csp-report", h.cspReport)
		r.Get("/managed-sale/threshold", h.managedSaleThreshold)

		// Authenticated routes.
		r.Group(func(r chi.Router) {
			r.Use(RequireAuth(d.Signer))
			r.Use(noStore)
			r.Use(h.requireActive)
			r.Get("/me", h.me)
			r.Patch("/me", withUser(h.updateProfile))
			r.Get("/me/buyer-profile", withUser(h.getBuyerProfile))
			r.Put("/me/buyer-profile", withUser(h.saveBuyerProfile))
			r.With(h.limitUser("upload_user")).Post("/me/proof-of-funds", withUser(h.uploadProof))
			r.Get("/me/settings", withUser(h.getAccountSettings))
			r.Put("/me/settings", withUser(h.updateAccountSettings))
			r.Get("/me/legal/pending", withUser(h.pendingLegal))
			r.Put("/listings/{listingId}/watch", withUser(h.watchListing))
			r.Delete("/listings/{listingId}/watch", withUser(h.unwatchListing))
			r.Get("/me/watchlist", withUser(h.watchlist))
			r.Get("/me/saved-searches", withUser(h.savedSearches))
			r.Post("/me/saved-searches", withUser(h.saveSearch))
			r.Patch("/me/saved-searches/{searchId}", withUser(h.updateSearch))
			r.Delete("/me/saved-searches/{searchId}", withUser(h.deleteSearch))
			r.Post("/me/legal/accept", withUser(h.acceptLegal))
			r.Get("/me/notifications", withUser(h.listNotifications))
			r.Get("/me/notifications/unread-count", withUser(h.unreadNotifications))
			r.Post("/me/notifications/read", withUser(h.markNotificationsRead))
			r.Post("/me/password", withUser(h.changePassword))
			r.Post("/me/verify-email/resend", withUser(h.resendVerification))
			r.With(h.limitUser("upload_user")).Post("/me/avatar", withUser(h.uploadAvatar))
			r.Post("/me/background-check", withUser(h.startBackgroundCheck))
			r.Post("/me/identity-verification", withUser(h.startIdentityVerification))
			r.Post("/me/identity-verification/refresh", withUser(h.refreshIdentityVerification))

			r.With(h.limitUser("offers_user")).Post("/listings/{listingId}/offers", withUser(h.makeOffer))
			r.With(h.limitUser("bids_user")).Post("/listings/{listingId}/bids", withUser(h.placeBid))
			r.Get("/me/offers", withUser(h.myOffers))
			r.Post("/offers/{offerId}/withdraw", withUser(h.withdrawOffer))
			r.Post("/offers/{offerId}/accept", withUser(h.acceptOffer))
			r.Post("/offers/{offerId}/decline", withUser(h.declineOffer))
			r.Post("/offers/{offerId}/counter", withUser(h.counterOffer))
			r.Post("/studio/products/{productId}/listing/counter-high-bid", withUser(h.counterHighBid))
			r.Post("/studio/products/{productId}/listing/show-to-everyone", withUser(h.showToEveryone))
			r.Get("/studio/products/{productId}/listing/share-link", withUser(h.shareLink))
			r.Get("/listings/{listingId}/metrics.csv", withUser(h.exportMetrics))
			r.With(h.limitUser("listing_report")).Post("/listings/{listingId}/report", withUser(h.reportListing))

			h.messageRoutes(r)
			h.studioRoutes(r)
			h.ndaRoutes(r)
			h.dealRoutes(r)
			h.soldDealRoutes(r)
			h.dataRoomRoutes(r)
			h.githubRoutes(r)
			h.billingRoutes(r)
			h.reviewRoutes(r)
			h.mfaRoutes(r)
			h.accountLifecycleRoutes(r)
			h.referralRoutes(r)
			h.addOnRoutes(r)
			h.dealStructureRoutes(r)

			r.Route("/admin", func(r chi.Router) {
				// Support staff can read the queues; only admins can act or change settings.
				r.Group(func(r chi.Router) {
					r.Use(h.requireStaff)
					r.Get("/queues", withUser(h.adminQueues))
					r.Get("/listings", withUser(h.adminListings))
					r.Get("/listings/{listingId}", withUser(h.adminListing))
					r.Get("/disputes", withUser(h.adminDisputes))
					r.Get("/disputes/{disputeId}", withUser(h.adminDispute))
					r.Post("/disputes/{disputeId}/notes", withUser(h.adminDisputeNote))
					r.Get("/message-reports", withUser(h.adminMessageReports))
					r.Get("/review-reports", withUser(h.adminReviewReports))
					h.addOnStaffRoutes(r)
				})
				r.Group(func(r chi.Router) {
					r.Use(h.requireAdmin)
					r.Post("/listings/{listingId}/remove", withUser(h.adminRemoveListing))
					r.Post("/listings/{listingId}/restore", withUser(h.adminRestoreListing))
					r.Post("/listings/{listingId}/approve", withUser(h.adminApproveListing))
					r.Post("/listings/{listingId}/request-changes", withUser(h.adminRequestChanges))
					r.Post("/listing-flags/{flagId}/resolve", withUser(h.adminResolveFlag))
					r.Put("/categories/{category}", withUser(h.updateCategory))
					r.Get("/case-studies", withUser(h.adminCaseStudies))
					r.Post("/case-studies", withUser(h.adminCreateCaseStudy))
					r.Patch("/case-studies/{storyId}", withUser(h.adminPublishCaseStudy))
					r.Get("/legal", withUser(h.adminLegal))
					r.Put("/legal", withUser(h.adminSaveLegal))
					r.Post("/legal/{documentId}/publish", withUser(h.adminPublishLegal))
					r.Delete("/legal/{documentId}", withUser(h.adminDeleteLegalDraft))
					r.Post("/disputes/{disputeId}/resolve", withUser(h.adminResolveDispute))
					r.Post("/message-reports/{messageId}/resolve", withUser(h.adminResolveMessageReport))
					r.Post("/reviews/{reviewId}/hide", withUser(h.adminHideReview))
					r.Post("/reviews/{reviewId}/unhide", withUser(h.adminUnhideReview))
					r.Post("/reviews/{reviewId}/dismiss-reports", withUser(h.adminDismissReviewReports))
					h.billingAdminRoutes(r)
					r.Get("/billing/report", withUser(h.adminBillingReport))
					r.Post("/billing/tasks/{taskId}/complete", withUser(h.adminCompleteTask))
					r.Get("/valuation-leads", withUser(h.adminValuationLeads))
					r.Get("/users", withUser(h.listAdminUsers))
					r.Get("/users/{userId}", withUser(h.getAdminUser))
					r.Patch("/users/{userId}", withUser(h.setUserRole))
					r.Post("/users/{userId}/suspend", withUser(h.suspendUser))
					r.Post("/users/{userId}/reinstate", withUser(h.reinstateUser))
					r.Post("/users/{userId}/mfa/reset", withUser(h.resetUserMFA))
					h.adminReferralRoutes(r)
					h.addOnAdminRoutes(r)
					r.Get("/integrations", withUser(h.listIntegrations))
					r.Put("/integrations", withUser(h.updateIntegrations))
					r.Get("/email-templates", withUser(h.listEmailTemplates))
					r.Put("/email-templates/{key}", withUser(h.saveEmailTemplate))
					r.Delete("/email-templates/{key}", withUser(h.resetEmailTemplate))
					r.Post("/email-templates/{key}/preview", withUser(h.previewEmailTemplate))
					r.Post("/email-templates/{key}/test", withUser(h.testEmailTemplate))
					r.Get("/email-deliveries", withUser(h.listEmailDeliveries))
					r.Get("/proof-of-funds", withUser(h.adminProofs))
					r.Get("/proof-of-funds/{proofId}/document", withUser(h.adminProofDocument))
					r.Post("/proof-of-funds/{proofId}/review", withUser(h.adminReviewProof))
				})
			})
		})
	})

	return r
}

type handlers struct {
	deps Deps
}
