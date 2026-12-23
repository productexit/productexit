package service

import (
	"context"
	"regexp"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// Every payment processor a seller can connect gets its own checklist entry.
func TestHandoverListsEveryProcessor(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller)
	p := readyDraft(t, pool, seller, "Processors")
	exec(t, pool, `DELETE FROM product_sources WHERE product_id = $1`, p.ID)

	// The kinds come from the database, so a new connector fails here until it has an entry.
	var check string
	if err := pool.QueryRow(ctx, `SELECT pg_get_constraintdef(oid) FROM pg_constraint
		WHERE conrelid = 'product_sources'::regclass AND contype = 'c' AND pg_get_constraintdef(oid) LIKE '%lemon_squeezy%'`).Scan(&check); err != nil {
		t.Fatal(err)
	}
	notProcessors := []string{"github", "domain", "plausible", "google_analytics"}
	var want []string
	for _, m := range regexp.MustCompile(`'([a-z_]+)'`).FindAllStringSubmatch(check, -1) {
		if !slices.Contains(notProcessors, m[1]) {
			exec(t, pool, `INSERT INTO product_sources (product_id, kind, external_ref) VALUES ($1, $2, $3)`, p.ID, m[1], "ref-"+m[1]+"-"+p.ID.String())
			want = append(want, sourceName(m[1])+" account")
		}
	}

	var items []repos.NewHandoverItem
	if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) (err error) {
		items, err = handoverTemplate(ctx, tx, p.ID, models.AssetWebApp)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var got, codes []string
	for _, it := range items {
		if it.Kind != "payment_processor" {
			continue
		}
		got, codes = append(got, it.Title), append(codes, it.Code)
		if it.Detail == "" || len(it.Detail) > 200 {
			t.Errorf("%s detail = %q", it.Title, it.Detail)
		}
	}
	slices.Sort(want)
	sorted := slices.Sorted(slices.Values(got))
	if len(want) < 4 || !slices.Equal(sorted, want) {
		t.Fatalf("processors = %v, want %v", sorted, want)
	}
	if !slices.Equal(codes, []string{"S", "P", "LS", "DP"}) {
		t.Fatalf("codes = %v", codes)
	}
}
