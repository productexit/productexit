package httpserver

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/dnsverify"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/service"
)

func writeProduct(w http.ResponseWriter, status int, p models.StudioProduct) {
	writeJSON(w, status, map[string]any{"product": p})
}

func (h *handlers) studioProducts(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	products, err := h.deps.Studio.Products(r.Context(), userID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"products": products})
	return nil
}

func (h *handlers) createProduct(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	var in service.CreateProductInput
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	p, err := h.deps.Studio.CreateProduct(r.Context(), userID, in)
	if err != nil {
		return err
	}
	writeProduct(w, http.StatusCreated, p)
	return nil
}

// autofillProduct reads a website and returns suggested listing fields.
func (h *handlers) autofillProduct(w http.ResponseWriter, r *http.Request, _ uuid.UUID) error {
	var in struct {
		URL string `json:"url"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	d, err := h.deps.Autofill.Draft(r.Context(), in.URL)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"draft": d})
	return nil
}

// productAction wraps Studio handlers that act on {productId}.
func (h *handlers) productAction(fn func(r *http.Request, w http.ResponseWriter, userID, productID uuid.UUID) (models.StudioProduct, error)) http.HandlerFunc {
	return withUser(func(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
		productID, err := uuidParam(r, "productId")
		if err != nil {
			return err
		}
		p, err := fn(r, w, userID, productID)
		if err != nil {
			return err
		}
		writeProduct(w, http.StatusOK, p)
		return nil
	})
}

func (h *handlers) studioArchive(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	products, err := h.deps.Studio.Archive(r.Context(), userID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"products": products})
	return nil
}

func (h *handlers) studioArchiveProduct(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	productID, err := uuidParam(r, "productId")
	if err != nil {
		return err
	}
	p, err := h.deps.Studio.ArchiveProduct(r.Context(), userID, productID)
	if err != nil {
		return err
	}
	writeProduct(w, http.StatusOK, p)
	return nil
}

func (h *handlers) studioRoutes(r chi.Router) {
	r.Get("/studio/archive", withUser(h.studioArchive))
	r.Get("/studio/archive/{productId}", withUser(h.studioArchiveProduct))
	r.Get("/studio/products", withUser(h.studioProducts))
	r.With(h.limitUser("create_product_user")).Post("/studio/products", withUser(h.createProduct))
	r.Get("/studio/products/{productId}/analytics", withUser(h.listingAnalytics))
	r.With(h.limitUser("autofill_user")).Post("/studio/products/autofill", withUser(h.autofillProduct))
	r.Post("/studio/products/{productId}/sources/stripe/connect", withUser(h.connectStripe))
	r.Delete("/studio/products/{productId}/sources/stripe", withUser(h.disconnectStripe))
	r.With(h.limitUser("revenue_connect_user")).Post("/studio/products/{productId}/sources/plausible/api-key", withUser(h.connectPlausible))
	r.Delete("/studio/products/{productId}/sources/plausible", withUser(h.disconnectPlausible))
	r.With(h.limitUser("revenue_connect_user")).Post("/studio/products/{productId}/sources/{kind}/api-key", withUser(h.connectAPIKeySource))
	r.Delete("/studio/products/{productId}/sources/{kind}", withUser(h.disconnectAPIKeySource))
	r.Get("/studio/listings", withUser(func(w http.ResponseWriter, r *http.Request, u uuid.UUID) error {
		listings, err := h.deps.Studio.Listings(r.Context(), u)
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, map[string]any{"listings": listings})
		return nil
	}))
	r.Get("/studio/offers", withUser(func(w http.ResponseWriter, r *http.Request, u uuid.UUID) error {
		offers, err := h.deps.Offers.ReceivedOffers(r.Context(), u)
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, map[string]any{"offers": offers})
		return nil
	}))
	r.Get("/studio/products/{productId}", h.productAction(func(r *http.Request, _ http.ResponseWriter, u, p uuid.UUID) (models.StudioProduct, error) {
		return h.deps.Studio.Product(r.Context(), u, p)
	}))
	r.Delete("/studio/products/{productId}", withUser(func(w http.ResponseWriter, r *http.Request, u uuid.UUID) error {
		productID, err := uuidParam(r, "productId")
		if err != nil {
			return err
		}
		if err := h.deps.Studio.DeleteProduct(r.Context(), u, productID); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}))
	r.Patch("/studio/products/{productId}", h.productAction(func(r *http.Request, w http.ResponseWriter, u, p uuid.UUID) (models.StudioProduct, error) {
		var in service.UpdateProductInput
		if err := decodeJSON(w, r, &in); err != nil {
			return models.StudioProduct{}, err
		}
		return h.deps.Studio.UpdateProduct(r.Context(), u, p, in)
	}))
	r.Put("/studio/products/{productId}/stats", h.productAction(func(r *http.Request, w http.ResponseWriter, u, p uuid.UUID) (models.StudioProduct, error) {
		var in service.UpdateStatsInput
		if err := decodeJSON(w, r, &in); err != nil {
			return models.StudioProduct{}, err
		}
		return h.deps.Studio.UpdateStats(r.Context(), u, p, in)
	}))
	r.Put("/studio/products/{productId}/channel", h.productAction(h.saveChannel))
	r.With(h.limitUser("upload_user")).Post("/studio/products/{productId}/channel/revenue-review", h.productAction(h.sendChannelReview))
	r.Delete("/studio/products/{productId}/channel/revenue-review", h.productAction(func(r *http.Request, _ http.ResponseWriter, u, p uuid.UUID) (models.StudioProduct, error) {
		return h.deps.Studio.WithdrawChannelReview(r.Context(), u, p)
	}))
	r.Post("/studio/products/{productId}/listing/lower-price", h.productAction(func(r *http.Request, w http.ResponseWriter, u, p uuid.UUID) (models.StudioProduct, error) {
		var in service.LowerPriceInput
		if err := decodeJSON(w, r, &in); err != nil {
			return models.StudioProduct{}, err
		}
		return h.deps.Studio.LowerPrice(r.Context(), u, p, in)
	}))
	r.With(h.limitUser("upload_user")).Post("/studio/products/{productId}/logo", h.productAction(h.uploadLogo))
	r.Delete("/studio/products/{productId}/logo", h.productAction(func(r *http.Request, _ http.ResponseWriter, u, p uuid.UUID) (models.StudioProduct, error) {
		return h.deps.Studio.RemoveLogo(r.Context(), u, p)
	}))
	r.With(h.limitUser("upload_user")).Post("/studio/products/{productId}/images", h.productAction(h.uploadImage))
	r.Put("/studio/products/{productId}/images/order", h.productAction(func(r *http.Request, w http.ResponseWriter, u, p uuid.UUID) (models.StudioProduct, error) {
		var in struct {
			IDs []uuid.UUID `json:"ids"`
		}
		if err := decodeJSON(w, r, &in); err != nil {
			return models.StudioProduct{}, err
		}
		return h.deps.Studio.ReorderImages(r.Context(), u, p, in.IDs)
	}))
	r.Delete("/studio/products/{productId}/images/{imageId}", h.productAction(func(r *http.Request, _ http.ResponseWriter, u, p uuid.UUID) (models.StudioProduct, error) {
		imageID, err := uuidParam(r, "imageId")
		if err != nil {
			return models.StudioProduct{}, err
		}
		return h.deps.Studio.DeleteImage(r.Context(), u, p, imageID)
	}))
	r.Put("/studio/products/{productId}/video", h.productAction(func(r *http.Request, w http.ResponseWriter, u, p uuid.UUID) (models.StudioProduct, error) {
		var in struct {
			URL string `json:"url"`
		}
		if err := decodeJSON(w, r, &in); err != nil {
			return models.StudioProduct{}, err
		}
		return h.deps.Studio.SetVideo(r.Context(), u, p, in.URL)
	}))
	r.Put("/studio/products/{productId}/links", h.productAction(func(r *http.Request, w http.ResponseWriter, u, p uuid.UUID) (models.StudioProduct, error) {
		var in struct {
			Socials map[string]string    `json:"socials"`
			Links   []models.LabeledLink `json:"links"`
		}
		if err := decodeJSON(w, r, &in); err != nil {
			return models.StudioProduct{}, err
		}
		return h.deps.Studio.SetLinks(r.Context(), u, p, in.Socials, in.Links)
	}))
	r.Post("/studio/products/{productId}/domain", h.productAction(func(r *http.Request, w http.ResponseWriter, u, p uuid.UUID) (models.StudioProduct, error) {
		var in struct {
			Domain string `json:"domain"`
		}
		if err := decodeJSON(w, r, &in); err != nil {
			return models.StudioProduct{}, err
		}
		return h.deps.Studio.StartDomainCheck(r.Context(), u, p, in.Domain)
	}))
	r.Put("/studio/products/{productId}/no-domain", h.productAction(func(r *http.Request, w http.ResponseWriter, u, p uuid.UUID) (models.StudioProduct, error) {
		var in struct {
			Kind *string `json:"kind"`
		}
		if err := decodeJSON(w, r, &in); err != nil {
			return models.StudioProduct{}, err
		}
		return h.deps.Studio.SetNoDomain(r.Context(), u, p, in.Kind)
	}))
	r.With(h.limitUser("domain_check_user")).Post("/studio/products/{productId}/domain/check", h.productAction(func(r *http.Request, w http.ResponseWriter, u, p uuid.UUID) (models.StudioProduct, error) {
		var in struct {
			Method dnsverify.Method `json:"method"`
		}
		// A tab opened before the method existed sends no body: that is DNS.
		if r.ContentLength != 0 {
			if err := decodeJSON(w, r, &in); err != nil {
				return models.StudioProduct{}, err
			}
		}
		return h.deps.Studio.CheckDomain(r.Context(), u, p, in.Method)
	}))
	r.Put("/studio/products/{productId}/services", h.productAction(func(r *http.Request, w http.ResponseWriter, u, p uuid.UUID) (models.StudioProduct, error) {
		var in struct {
			Services []models.ProductService `json:"services"`
			None     bool                    `json:"none"`
		}
		if err := decodeJSON(w, r, &in); err != nil {
			return models.StudioProduct{}, err
		}
		return h.deps.Studio.ReplaceServices(r.Context(), u, p, in.Services, in.None)
	}))
	r.Put("/studio/products/{productId}/listing", h.productAction(func(r *http.Request, w http.ResponseWriter, u, p uuid.UUID) (models.StudioProduct, error) {
		var in service.UpdateListingInput
		if err := decodeJSON(w, r, &in); err != nil {
			return models.StudioProduct{}, err
		}
		h.stampSigning(r, &in.Signing)
		return h.deps.Studio.UpdateListing(r.Context(), u, p, in)
	}))
	r.Post("/studio/products/{productId}/listing/confirm-price", h.productAction(func(r *http.Request, _ http.ResponseWriter, u, p uuid.UUID) (models.StudioProduct, error) {
		return h.deps.Studio.ConfirmPrice(r.Context(), u, p)
	}))
	r.Get("/studio/products/{productId}/promotion", withUser(h.studioPromotion))
	r.Post("/studio/products/{productId}/listing/publish", h.productAction(func(r *http.Request, w http.ResponseWriter, u, p uuid.UUID) (models.StudioProduct, error) {
		// The body is optional: without a plan, whatever has been paid for applies.
		var in struct {
			Plan string `json:"plan"`
		}
		if r.ContentLength != 0 {
			if err := decodeJSON(w, r, &in); err != nil {
				return models.StudioProduct{}, err
			}
		}
		return h.deps.Studio.PublishWithPlan(r.Context(), u, p, in.Plan)
	}))
	r.Post("/studio/products/{productId}/listing/withdraw-review", h.productAction(func(r *http.Request, _ http.ResponseWriter, u, p uuid.UUID) (models.StudioProduct, error) {
		return h.deps.Studio.WithdrawFromReview(r.Context(), u, p)
	}))
	r.Post("/studio/products/{productId}/listing/withdraw", h.productAction(func(r *http.Request, _ http.ResponseWriter, u, p uuid.UUID) (models.StudioProduct, error) {
		return h.deps.Studio.WithdrawListing(r.Context(), u, p)
	}))
	r.Post("/studio/products/{productId}/listing/relist", h.productAction(func(r *http.Request, _ http.ResponseWriter, u, p uuid.UUID) (models.StudioProduct, error) {
		return h.deps.Studio.Relist(r.Context(), u, p)
	}))
	r.Post("/studio/products/{productId}/listing/accept-high-bid", withUser(func(w http.ResponseWriter, r *http.Request, u uuid.UUID) error {
		productID, err := uuidParam(r, "productId")
		if err != nil {
			return err
		}
		var in service.Signing
		if err := decodeJSON(w, r, &in); err != nil {
			return err
		}
		h.stampSigning(r, &in)
		dealID, err := h.deps.Studio.AcceptHighBid(r.Context(), u, productID, in)
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusCreated, map[string]any{"dealId": dealID})
		return nil
	}))
}

func (h *handlers) uploadLogo(r *http.Request, w http.ResponseWriter, userID, productID uuid.UUID) (models.StudioProduct, error) {
	const maxLogo = 2 << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxLogo+512)
	if err := r.ParseMultipartForm(maxLogo); err != nil {
		return models.StudioProduct{}, apierr.Validation("Use a JPEG, PNG, or WebP image under 2 MB.")
	}
	file, _, err := r.FormFile("logo")
	if err != nil {
		return models.StudioProduct{}, apierr.Validation("Choose an image to upload.")
	}
	defer func() { _ = file.Close() }()
	data, err := service.ReadAvatar(file)
	if err != nil {
		return models.StudioProduct{}, err
	}
	return h.deps.Studio.SaveLogo(r.Context(), userID, productID, data)
}

// logo serves a product's logo. Logos are public, like profile photos.
func (h *handlers) logo(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "productId")
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	body, contentType, err := h.deps.Studio.OpenLogo(r.Context(), id)
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	serveImage(w, r, body, contentType, "public, max-age=86400", "logo")
}

func (h *handlers) uploadImage(r *http.Request, w http.ResponseWriter, userID, productID uuid.UUID) (models.StudioProduct, error) {
	const maxImage = 2 << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxImage+512)
	if err := r.ParseMultipartForm(maxImage); err != nil {
		return models.StudioProduct{}, apierr.Validation("Use a JPEG, PNG, or WebP image under 2 MB.")
	}
	file, _, err := r.FormFile("image")
	if err != nil {
		return models.StudioProduct{}, apierr.Validation("Choose an image to upload.")
	}
	defer func() { _ = file.Close() }()
	data, err := service.ReadAvatar(file)
	if err != nil {
		return models.StudioProduct{}, err
	}
	return h.deps.Studio.AddImage(r.Context(), userID, productID, data)
}

// productImage serves a gallery image. Public, like logos.
func (h *handlers) productImage(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "imageId")
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	body, contentType, err := h.deps.Studio.OpenImage(r.Context(), id)
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	serveImage(w, r, body, contentType, "public, max-age=31536000, immutable", "image")
}
