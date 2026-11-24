package service

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// CategoryPage is a category landing page.
type CategoryPage struct {
	Category string `json:"category"`
	Label    string `json:"label"`
	Intro    string `json:"intro"`
	Listings int    `json:"listings"`
}

// CategoryService serves category landing pages and lets admins edit their intro.
type CategoryService struct{ pool *pgxpool.Pool }

// NewCategoryService creates a CategoryService.
func NewCategoryService(pool *pgxpool.Pool) *CategoryService { return &CategoryService{pool: pool} }

func (s *CategoryService) page(ctx context.Context, slug string) (CategoryPage, error) {
	p := CategoryPage{Category: slug, Label: models.CategoryLabel(slug)}
	if !models.Valid(slug, models.Categories) {
		return p, apierr.NotFound("Category not found.")
	}
	err := s.pool.QueryRow(ctx, `
		SELECT COALESCE((SELECT intro FROM category_pages WHERE category = $1), ''),
		       (SELECT count(*)::int FROM listings l JOIN products p ON p.id = l.product_id
		         WHERE p.category = $1 AND l.status = 'published' AND COALESCE(l.public_at, l.published_at) <= now())`, slug).Scan(&p.Intro, &p.Listings)
	return p, err
}

// Get returns one category page. Unknown slugs are 404.
func (s *CategoryService) Get(ctx context.Context, slug string) (CategoryPage, error) {
	return s.page(ctx, slug)
}

// List returns every category page.
func (s *CategoryService) List(ctx context.Context) ([]CategoryPage, error) {
	out := make([]CategoryPage, 0, len(models.Categories))
	for _, c := range models.Categories {
		p, err := s.page(ctx, c)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// UpdateIntro saves a category's intro paragraph. Admin only; the caller checks.
func (s *CategoryService) UpdateIntro(ctx context.Context, actorID uuid.UUID, slug, intro string) (CategoryPage, error) {
	if !models.Valid(slug, models.Categories) {
		return CategoryPage{}, apierr.NotFound("Category not found.")
	}
	intro = strings.TrimSpace(intro)
	if err := checkLen("Intro", intro, 1, 1200); err != nil {
		return CategoryPage{}, err
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO category_pages (category, intro, updated_by) VALUES ($1, $2, $3)
			ON CONFLICT (category) DO UPDATE SET intro = EXCLUDED.intro, updated_at = now(), updated_by = EXCLUDED.updated_by`,
			slug, intro, actorID); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "category.intro_updated", "category", uuid.NewSHA1(uuid.NameSpaceOID, []byte(slug)), map[string]any{"category": slug})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return CategoryPage{}, apierr.NotFound("Category not found.")
	}
	if err != nil {
		return CategoryPage{}, err
	}
	return s.page(ctx, slug)
}
