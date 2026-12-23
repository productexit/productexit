package service

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/stripebilling"
)

// Deleting an account ends what it pays for. A cancellation Stripe refuses is
// tried again, and the deletion doesn't wait for it.
func TestDeletedAccountsSubscriptionIsCancelled(t *testing.T) {
	acc, _ := newTestAccount(t)
	pool, ctx := acc.pool, t.Context()
	answer := http.StatusInternalServerError
	var cancelled []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || !strings.HasPrefix(r.URL.Path, "/subscriptions/") {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		cancelled = append(cancelled, strings.TrimPrefix(r.URL.Path, "/subscriptions/"))
		w.WriteHeader(answer)
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	acc.WithBilling(NewBillingService(pool, stripebilling.New("sk_test_x", srv.URL), BillingOptions{}))

	leaver, stayer := newUser(t, pool, "Leaver"), newUser(t, pool, "Stayer")
	cleanupUsers(t, pool, leaver, stayer)
	sub := func(user uuid.UUID) string {
		id := "sub_" + uuid.NewString()
		exec(t, pool, `INSERT INTO entitlements (user_id, product_key, subject_type, subject_id, source, stripe_ref)
			VALUES ($1, 'dd_review', 'user', $1, 'subscription', $2)`, user, id)
		t.Cleanup(func() { exec(t, pool, `DELETE FROM entitlements WHERE stripe_ref = $1`, id) })
		return id
	}
	gone, kept := sub(leaver), sub(stayer)
	revoked := func(id string) bool {
		return countRows(t, pool, `SELECT count(*) FROM entitlements WHERE stripe_ref = $1 AND revoked_at IS NOT NULL`, id) == 1
	}

	exec(t, pool, `UPDATE users SET deletion_scheduled_for = now() - interval '1 minute' WHERE id = $1`, leaver)
	acc.purgeDue(ctx)
	if deleted, _ := acc.testUserState(t, leaver); !deleted {
		t.Fatal("the account was not deleted")
	}
	if len(cancelled) != 1 || cancelled[0] != gone || revoked(gone) {
		t.Fatalf("after Stripe failed: calls = %v, revoked = %v; want one call and still open", cancelled, revoked(gone))
	}
	answer = http.StatusOK
	acc.purgeDue(ctx)
	acc.purgeDue(ctx)
	if len(cancelled) != 2 || !revoked(gone) || revoked(kept) {
		t.Fatalf("calls = %v, revoked = %v, the other person's = %v; want one retry", cancelled, revoked(gone), revoked(kept))
	}

	// One already cancelled at Stripe is done.
	lateSub := sub(leaver)
	answer = http.StatusNotFound
	acc.purgeDue(ctx)
	if !revoked(lateSub) {
		t.Fatal("a subscription Stripe no longer has is still open")
	}
}
