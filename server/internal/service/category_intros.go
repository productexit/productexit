package service

import (
	"context"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"

	"github.com/productexit/productexit/server/internal/models"
)

// maxCategoryIntro matches category_pages.intro's CHECK and UpdateIntro.
const maxCategoryIntro = 1200

// LoadCategoryIntros reads the shipped intros, one <category>.md per category
// under dir: plain text, a blank line between paragraphs. Every category needs
// a file, and an unknown, empty or over-long one is an error, so a bad edit
// stops startup (like a malformed guide) instead of shipping a broken page.
func LoadCategoryIntros(fsys fs.FS, dir string) (map[string]string, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", dir, err)
	}
	out := make(map[string]string, len(models.Categories))
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || path.Ext(name) != ".md" {
			continue
		}
		slug := strings.TrimSuffix(name, ".md")
		if !models.Valid(slug, models.Categories) {
			return nil, fmt.Errorf("category intro %s: unknown category %q", name, slug)
		}
		b, err := fs.ReadFile(fsys, path.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
		intro := normalizeIntro(string(b))
		if n := len([]rune(intro)); n == 0 || n > maxCategoryIntro {
			return nil, fmt.Errorf("category intro %s: %d characters, want 1 to %d", name, n, maxCategoryIntro)
		}
		if strings.ContainsAny(intro, "<>") {
			return nil, fmt.Errorf("category intro %s: plain text only", name)
		}
		out[slug] = intro
	}
	for _, c := range models.Categories {
		if _, ok := out[c]; !ok {
			return nil, fmt.Errorf("category intro for %q is missing", c)
		}
	}
	return out, nil
}

// normalizeIntro joins the lines of each paragraph and keeps one blank line
// between paragraphs, so the stored text is the same however the file wraps.
func normalizeIntro(s string) string {
	return strings.Join(IntroParagraphs(s), "\n\n")
}

var blankLine = regexp.MustCompile(`\r?\n[ \t]*\r?\n`)

// IntroParagraphs splits an intro on blank lines, collapsing whitespace inside
// each paragraph. Admin-written intros without blank lines are one paragraph.
func IntroParagraphs(s string) []string {
	var out []string
	for _, block := range blankLine.Split(s, -1) {
		if p := strings.Join(strings.Fields(block), " "); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// legacyIntroSQL is the one-line placeholder migration 025 wrote for every
// category (rebranded by 031). It is the only text the shipped intros replace.
const legacyIntroSQL = `'Software businesses for sale in ' || replace(category_pages.category, '_', ' ') ||
	'. Every listing on Product Exit shows the seller''s figures, marks what Product Exit has verified, and closes through an escrow-protected handover.'`

// ApplyShippedIntros writes the shipped intros where a category has none yet
// or still has migration 025's placeholder that no admin has touched. An intro
// saved through PUT /admin/categories/{slug} is never overwritten, and neither
// is one this loader already wrote: change a live intro through the admin
// endpoint. Safe to run on every start and on several instances at once.
func (s *CategoryService) ApplyShippedIntros(ctx context.Context, intros map[string]string) (int, error) {
	applied := 0
	for _, c := range models.Categories {
		intro, ok := intros[c]
		if !ok {
			continue
		}
		tag, err := s.pool.Exec(ctx, `
			INSERT INTO category_pages (category, intro) VALUES ($1, $2)
			ON CONFLICT (category) DO UPDATE SET intro = EXCLUDED.intro, updated_at = now()
			 WHERE category_pages.updated_by IS NULL AND category_pages.intro = `+legacyIntroSQL, c, intro)
		if err != nil {
			return applied, fmt.Errorf("apply intro for %s: %w", c, err)
		}
		applied += int(tag.RowsAffected())
	}
	return applied, nil
}
