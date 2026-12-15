package httpserver

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/service"
)

// seoRender serves GET /api/v1/seo/render?path=: the SPA shell with the page's
// own title, description and Open Graph tags. nginx sends public routes here,
// with the page's own query in X-Original-Query (carried onto a 301 only).
func (h *handlers) seoRender(w http.ResponseWriter, r *http.Request) {
	page, err := h.deps.SEO.RenderWithQuery(r.Context(), r.URL.Query().Get("path"), r.Header.Get("X-Original-Query"))
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	if page.Location != "" {
		http.Redirect(w, r, page.Location, http.StatusMovedPermanently)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=60")
	w.WriteHeader(page.Status)
	_, _ = w.Write([]byte(page.HTML))
	// AI agents read this HTML and never run the SPA, so their visit is
	// counted here. People are counted when the SPA loads the listing.
	if page.ListingID != nil && service.IsAIAgent(r.UserAgent()) {
		h.recordView(r, *page.ListingID)
	}
}

func (h *handlers) robots(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(h.deps.SEO.Robots()))
}

func (h *handlers) sitemapIndex(w http.ResponseWriter, r *http.Request) {
	body, err := h.deps.SEO.SitemapIndex(r.Context())
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(body)) //nolint:gosec // XML built and escaped by encoding/xml, served as application/xml
}

func (h *handlers) sitemap(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSuffix(chi.URLParam(r, "name"), ".xml")
	body, err := h.deps.SEO.Sitemap(r.Context(), name)
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(body)) //nolint:gosec // XML built and escaped by encoding/xml, served as application/xml
}

func (h *handlers) ogImage(w http.ResponseWriter, r *http.Request) {
	b, err := h.deps.SEO.OGImage(r.Context(), chi.URLParam(r, "file"))
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(b) //nolint:gosec // a PNG rendered by us, served as image/png
}

func (h *handlers) listCategories(w http.ResponseWriter, r *http.Request) {
	pages, err := h.deps.Categories.List(r.Context())
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"categories": pages})
}

func (h *handlers) getCategory(w http.ResponseWriter, r *http.Request) {
	page, err := h.deps.Categories.Get(r.Context(), chi.URLParam(r, "category"))
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"category": page})
}

func (h *handlers) updateCategory(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	var req struct {
		Intro string `json:"intro"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	page, err := h.deps.Categories.UpdateIntro(r.Context(), actor, chi.URLParam(r, "category"), req.Intro)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"category": page})
	return nil
}
