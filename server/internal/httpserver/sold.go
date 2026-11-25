package httpserver

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/guides"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/service"
)

// soldPublicRoutes are the public record of sales, success stories and guides.
func (h *handlers) soldPublicRoutes(r chi.Router) {
	r.Get("/sold", h.listSold)
	r.Get("/sold/aggregates", h.soldAggregates)
	r.Get("/sold/stories", h.listCaseStudies)
	r.Get("/sold/stories/{storyId}", h.getCaseStudy)
	r.Get("/sold/{saleId}", h.getSale)
	r.Get("/guides", h.listGuides)
	r.Get("/guides/{slug}", h.getGuide)
}

// soldDealRoutes let the parties to a completed deal choose how it's shown.
func (h *handlers) soldDealRoutes(r chi.Router) {
	deal := []string{"dealId"}
	r.Put("/deals/{dealId}/sale-visibility", h.dealAction(deal, func(w http.ResponseWriter, r *http.Request, u uuid.UUID, id []uuid.UUID) (models.Deal, error) {
		var in struct {
			Visibility string `json:"visibility"`
		}
		if err := decodeJSON(w, r, &in); err != nil {
			return models.Deal{}, err
		}
		return h.deps.Sold.SetSaleVisibility(r.Context(), u, id[0], in.Visibility)
	}))
	r.Put("/deals/{dealId}/case-study-consent", h.dealAction(deal, func(w http.ResponseWriter, r *http.Request, u uuid.UUID, id []uuid.UUID) (models.Deal, error) {
		var in struct {
			Consent bool `json:"consent"`
		}
		if err := decodeJSON(w, r, &in); err != nil {
			return models.Deal{}, err
		}
		return h.deps.Sold.SetCaseStudyConsent(r.Context(), u, id[0], in.Consent)
	}))
}

func (h *handlers) listSold(w http.ResponseWriter, r *http.Request) {
	sales, err := h.deps.Sold.Sales(r.Context(), r.URL.Query().Get("category"))
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	setPublicCache(w)
	writeJSON(w, http.StatusOK, map[string]any{"sales": sales})
}

func (h *handlers) getSale(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "saleId"))
	if err != nil {
		apierr.Write(w, r, apierr.NotFound("Sale not found."))
		return
	}
	sale, err := h.deps.Sold.Sale(r.Context(), id)
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	setPublicCache(w)
	writeJSON(w, http.StatusOK, map[string]any{"sale": sale})
}

func (h *handlers) soldAggregates(w http.ResponseWriter, r *http.Request) {
	stats, err := h.deps.Sold.Aggregates(r.Context())
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	setPublicCache(w)
	writeJSON(w, http.StatusOK, map[string]any{"categories": stats, "minSample": models.SoldMinSample})
}

func (h *handlers) listCaseStudies(w http.ResponseWriter, r *http.Request) {
	stories, err := h.deps.Sold.CaseStudies(r.Context())
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	setPublicCache(w)
	writeJSON(w, http.StatusOK, map[string]any{"stories": stories})
}

func (h *handlers) getCaseStudy(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "storyId"))
	if err != nil {
		apierr.Write(w, r, apierr.NotFound("Story not found."))
		return
	}
	story, err := h.deps.Sold.CaseStudy(r.Context(), id)
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	setPublicCache(w)
	writeJSON(w, http.StatusOK, map[string]any{"story": story})
}

// guideSummary is a guide without its body, for the index.
type guideSummary struct {
	Slug        string   `json:"slug"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Date        string   `json:"date"`
	Author      string   `json:"author"`
	Tags        []string `json:"tags"`
}

func summarizeGuide(g guides.Guide) guideSummary {
	tags := g.Tags
	if tags == nil {
		tags = []string{}
	}
	return guideSummary{Slug: g.Slug, Title: g.Title, Description: g.Description,
		Date: g.Date.Format("2006-01-02"), Author: g.Author, Tags: tags}
}

func (h *handlers) listGuides(w http.ResponseWriter, _ *http.Request) {
	list := h.deps.Guides.List()
	out := make([]guideSummary, 0, len(list))
	for _, g := range list {
		out = append(out, summarizeGuide(g))
	}
	setPublicCache(w)
	writeJSON(w, http.StatusOK, map[string]any{"guides": out})
}

func (h *handlers) getGuide(w http.ResponseWriter, r *http.Request) {
	g, err := h.deps.Guides.Get(chi.URLParam(r, "slug"))
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	setPublicCache(w)
	writeJSON(w, http.StatusOK, map[string]any{"guide": map[string]any{
		"slug": g.Slug, "title": g.Title, "description": g.Description, "date": g.Date.Format("2006-01-02"),
		"author": g.Author, "tags": summarizeGuide(g).Tags, "body": g.Body,
	}})
}

// ---- staff ---------------------------------------------------------------

type caseStudyQuoteBody struct {
	Text   string `json:"text"`
	Author string `json:"author"`
	Role   string `json:"role"`
}

func (h *handlers) adminCaseStudies(w http.ResponseWriter, r *http.Request, _ uuid.UUID) error {
	stories, err := h.deps.Sold.AdminCaseStudies(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"stories": stories})
	return nil
}

func (h *handlers) adminCreateCaseStudy(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	var in struct {
		DealID   string               `json:"dealId"`
		Headline string               `json:"headline"`
		Summary  string               `json:"summary"`
		Quotes   []caseStudyQuoteBody `json:"quotes"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	dealID, err := uuid.Parse(in.DealID)
	if err != nil {
		return apierr.Validation("Choose a deal.")
	}
	quotes := make([]models.CaseStudyQuote, 0, len(in.Quotes))
	for _, q := range in.Quotes {
		quotes = append(quotes, models.CaseStudyQuote{Text: q.Text, Author: q.Author, Role: q.Role})
	}
	story, err := h.deps.Sold.CreateCaseStudy(r.Context(), actor, service.CaseStudyInput{
		DealID: dealID, Headline: in.Headline, Summary: in.Summary, Quotes: quotes,
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, map[string]any{"story": story})
	return nil
}

func (h *handlers) adminPublishCaseStudy(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	id, err := uuid.Parse(chi.URLParam(r, "storyId"))
	if err != nil {
		return apierr.NotFound("Story not found.")
	}
	var in struct {
		Published bool `json:"published"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	story, err := h.deps.Sold.SetCaseStudyPublished(r.Context(), actor, id, in.Published)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"story": story})
	return nil
}

// setPublicCache lets CDNs and browsers reuse the public record briefly.
func setPublicCache(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "public, max-age=60")
}
