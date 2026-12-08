package service

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/productexit/productexit/server/content"
	"github.com/productexit/productexit/server/internal/models"
)

func TestShippedCategoryIntrosLoad(t *testing.T) {
	intros, err := LoadCategoryIntros(content.CategoryIntros, "categories")
	if err != nil {
		t.Fatal(err)
	}
	if len(intros) != len(models.Categories) {
		t.Fatalf("%d intros for %d categories", len(intros), len(models.Categories))
	}
	for c, intro := range intros {
		if n := len(IntroParagraphs(intro)); n < 1 || n > 3 {
			t.Errorf("%s: %d paragraphs, want 1 to 3", c, n)
		}
		// No invented figures: an intro describes the category, it doesn't quote prices or statistics.
		if strings.ContainsAny(intro, "$€£%") {
			t.Errorf("%s: intro quotes a price or a statistic", c)
		}
	}
}

func TestLoadCategoryIntrosRejectsBadFiles(t *testing.T) {
	all := func() fstest.MapFS {
		fsys := fstest.MapFS{}
		for _, c := range models.Categories {
			fsys["c/"+c+".md"] = &fstest.MapFile{Data: []byte("First line\nwrapped.\n\n  Second   paragraph.\n")}
		}
		return fsys
	}
	got, err := LoadCategoryIntros(all(), "c")
	if err != nil {
		t.Fatal(err)
	}
	if got["finance"] != "First line wrapped.\n\nSecond paragraph." {
		t.Fatalf("normalized = %q", got["finance"])
	}

	cases := map[string]func(fstest.MapFS){
		"unknown":  func(f fstest.MapFS) { f["c/crypto.md"] = &fstest.MapFile{Data: []byte("x")} },
		"missing":  func(f fstest.MapFS) { delete(f, "c/legal.md") },
		"empty":    func(f fstest.MapFS) { f["c/legal.md"] = &fstest.MapFile{Data: []byte(" \n\n ")} },
		"too long": func(f fstest.MapFS) { f["c/legal.md"] = &fstest.MapFile{Data: []byte(strings.Repeat("a", 1201))} },
		"markup":   func(f fstest.MapFS) { f["c/legal.md"] = &fstest.MapFile{Data: []byte("<b>hi</b>")} },
	}
	for name, mutate := range cases {
		fsys := all()
		mutate(fsys)
		if _, err := LoadCategoryIntros(fsys, "c"); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestIntroParagraphs(t *testing.T) {
	got := IntroParagraphs("One\r\n\r\nTwo  words\n   \n\n\nThree")
	if strings.Join(got, "|") != "One|Two words|Three" {
		t.Fatalf("got %q", got)
	}
	if got := IntroParagraphs("Admin wrote one line."); len(got) != 1 {
		t.Fatalf("got %q", got)
	}
}

// ApplyShippedIntros replaces only a missing row or migration 025's untouched
// placeholder, never an admin's text. Runs against the shared dev database, so
// it restores the row it borrows.
func TestApplyShippedIntros(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	const cat = models.CategoryOther
	var orig string
	var origBy *string
	hadRow := pool.QueryRow(ctx, `SELECT intro, updated_by::text FROM category_pages WHERE category = $1`, cat).Scan(&orig, &origBy) == nil
	t.Cleanup(func() {
		if hadRow {
			_, _ = pool.Exec(context.Background(), `INSERT INTO category_pages (category, intro, updated_by) VALUES ($1, $2, $3::uuid)
				ON CONFLICT (category) DO UPDATE SET intro = EXCLUDED.intro, updated_by = EXCLUDED.updated_by`, cat, orig, origBy)
		} else {
			_, _ = pool.Exec(context.Background(), `DELETE FROM category_pages WHERE category = $1`, cat)
		}
	})
	svc := NewCategoryService(pool)
	read := func() string {
		var s string
		if err := pool.QueryRow(ctx, `SELECT intro FROM category_pages WHERE category = $1`, cat).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	// The placeholder migration 025 wrote is replaced.
	placeholder := "Software businesses for sale in other. Every listing on Product Exit shows the seller's figures, marks what Product Exit has verified, and closes through an escrow-protected handover."
	if _, err := pool.Exec(ctx, `INSERT INTO category_pages (category, intro) VALUES ($1, $2)
		ON CONFLICT (category) DO UPDATE SET intro = EXCLUDED.intro, updated_by = NULL`, cat, placeholder); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApplyShippedIntros(ctx, map[string]string{cat: "Shipped v1."}); err != nil {
		t.Fatal(err)
	}
	if got := read(); got != "Shipped v1." {
		t.Fatalf("placeholder not replaced: %q", got)
	}

	// Once written (by the loader or anyone), it stays.
	if n, err := svc.ApplyShippedIntros(ctx, map[string]string{cat: "Shipped v2."}); err != nil || n != 0 || read() != "Shipped v1." {
		t.Fatalf("rewrote an intro: n=%d err=%v intro=%q", n, err, read())
	}

	// An admin's edit is never overwritten, even one that matches the placeholder text.
	admin := insertUser(t, pool, "category-admin")
	if _, err := svc.UpdateIntro(ctx, admin, cat, placeholder); err != nil {
		t.Fatal(err)
	}
	if n, err := svc.ApplyShippedIntros(ctx, map[string]string{cat: "Shipped v3."}); err != nil || n != 0 || read() != placeholder {
		t.Fatalf("overwrote an admin edit: n=%d err=%v", n, err)
	}

	// A missing row is filled.
	if _, err := pool.Exec(ctx, `DELETE FROM category_pages WHERE category = $1`, cat); err != nil {
		t.Fatal(err)
	}
	if n, err := svc.ApplyShippedIntros(ctx, map[string]string{cat: "Shipped v4."}); err != nil || n != 1 || read() != "Shipped v4." {
		t.Fatalf("missing row: n=%d err=%v", n, err)
	}
}
