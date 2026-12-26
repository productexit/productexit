package service

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/repos"
)

func TestAdminAccountsSort(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	admin, adminID := NewAdminService(pool), newStaff(t, pool, "admin")
	tag := uuid.NewString()[:8]
	a, b, c := newUser(t, pool, "a "+tag), newUser(t, pool, "B "+tag), newUser(t, pool, "c "+tag)
	cleanupUsers(t, pool, a, b, c)
	set := func(id uuid.UUID, email, joined, kyc string, suspended bool) {
		exec(t, pool, `UPDATE users SET email = $2, created_at = $3::text::timestamptz, kyc_status = $4,
			suspended_at = CASE WHEN $5 THEN now() END WHERE id = $1`, id, email+tag+"@example.com", joined, kyc, suspended)
	}
	set(a, "z", "2026-01-02", "unverified", false)
	set(b, "x", "2026-01-03", "verified", true)
	set(c, "y", "2026-01-01", "pending", false)

	for _, tc := range []struct {
		column    string
		asc, desc []uuid.UUID
	}{
		{"", []uuid.UUID{a, b, c}, []uuid.UUID{a, b, c}},
		{"name", []uuid.UUID{a, b, c}, []uuid.UUID{c, b, a}},
		{"email", []uuid.UUID{b, c, a}, []uuid.UUID{a, c, b}},
		{"joined", []uuid.UUID{c, a, b}, []uuid.UUID{b, a, c}},
		{"identity", []uuid.UUID{b, c, a}, []uuid.UUID{a, c, b}},
		{"status", []uuid.UUID{a, c, b}, []uuid.UUID{b, a, c}}, // ties stay by name
	} {
		for _, desc := range []bool{false, true} {
			want := tc.asc
			if desc {
				want = tc.desc
			}
			var got []uuid.UUID
			for offset := range 3 {
				page, err := admin.SearchUsers(ctx, adminID, repos.AdminUserFilter{
					Query: tag, Sort: repos.AdminSort{Column: tc.column, Desc: desc}}, 1, offset)
				if err != nil {
					t.Fatalf("%q: %v", tc.column, err)
				}
				for _, u := range page.Users {
					got = append(got, u.ID)
				}
			}
			if !slices.Equal(got, want) {
				t.Errorf("sort %q desc=%v = %v, want %v", tc.column, desc, got, want)
			}
		}
	}
	_, err := admin.SearchUsers(ctx, adminID, repos.AdminUserFilter{Sort: repos.AdminSort{Column: "password_hash"}}, 0, 0)
	wantCode(t, err, "VALIDATION_FAILED")
}

func TestAdminListingsSort(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	admin, adminID := NewAdminService(pool), newStaff(t, pool, "admin")
	tag := uuid.NewString()[:8]
	s1, s2 := newUser(t, pool, "Zed"), newUser(t, pool, "amy")
	cleanupUsers(t, pool, s1, s2)
	a := readyDraft(t, pool, s1, "a "+tag).Listing.ID
	b := readyDraft(t, pool, s2, "B "+tag).Listing.ID
	c := readyDraft(t, pool, s2, "c "+tag).Listing.ID
	set := func(id uuid.UUID, created, status string, price int, currency string) {
		exec(t, pool, `UPDATE listings SET created_at = $2::text::timestamptz, status = $3, asking_price_cents = $4, currency = $5,
			published_at = CASE WHEN $3 = 'published' THEN now() END
			WHERE id = $1`, id, created, status, price, currency)
	}
	set(a, "2026-01-01", "published", 300_000, "EUR")
	set(b, "2026-01-03", "draft", 100_000, "EUR")
	// No feed quotes this code, so its price can't be compared and comes last.
	set(c, "2026-01-02", "pending_review", 200_000, "XTS")
	exec(t, pool, `INSERT INTO listing_flags (listing_id, source, reason) VALUES ($1, 'system', 'new_seller'), ($1, 'system', 'price_high'), ($2, 'system', 'new_seller')`, c, a)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM listing_flags WHERE listing_id = ANY($1)`, []uuid.UUID{a, c})
	})
	exec(t, pool, `INSERT INTO offers (listing_id, buyer_id, amount_cents, currency, status) VALUES ($1, $2, 1000, 'EUR', 'declined')`, b, s1)

	for _, tc := range []struct {
		column    string
		asc, desc []uuid.UUID
	}{
		{"", []uuid.UUID{b, c, a}, []uuid.UUID{b, c, a}},
		{"name", []uuid.UUID{a, b, c}, []uuid.UUID{c, b, a}},
		{"seller", []uuid.UUID{b, c, a}, []uuid.UUID{a, b, c}}, // ties stay newest first
		{"status", []uuid.UUID{b, c, a}, []uuid.UUID{a, c, b}},
		{"price", []uuid.UUID{b, a, c}, []uuid.UUID{a, b, c}},
		{"offers", []uuid.UUID{c, a, b}, []uuid.UUID{b, c, a}},
		{"flags", []uuid.UUID{b, a, c}, []uuid.UUID{c, a, b}},
	} {
		for _, desc := range []bool{false, true} {
			want := tc.asc
			if desc {
				want = tc.desc
			}
			f := repos.AdminListingFilter{Query: tag, Limit: 1, Sort: repos.AdminSort{Column: tc.column, Desc: desc}}
			var got []uuid.UUID
			for range 4 {
				page, err := repos.AdminListings(ctx, pool, f)
				if err != nil {
					t.Fatalf("%q: %v", tc.column, err)
				}
				for _, l := range page.Listings {
					got = append(got, l.ID)
				}
				if f.Cursor = page.NextCursor; f.Cursor == "" {
					break
				}
			}
			if !slices.Equal(got, want) {
				t.Errorf("sort %q desc=%v = %v, want %v", tc.column, desc, got, want)
			}
		}
	}
	_, err := admin.Listings(ctx, adminID, AdminListingQuery{Sort: repos.AdminSort{Column: "nope"}})
	wantCode(t, err, "VALIDATION_FAILED")
}
