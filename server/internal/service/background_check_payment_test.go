package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/productexit/productexit/server/internal/checkr"
)

// A background check needs a purchase, which a new invitation uses up. An
// invitation that ends without a report reopens on the same purchase, a
// refunded purchase doesn't, and the platform can choose to pay.
func TestBackgroundCheckPayment(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()

	var invitations atomic.Int32
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/candidates":
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "cand_test"})
		case "/invitations":
			n := invitations.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": fmt.Sprintf("inv_%d", n), "invitation_url": "https://apply.checkr.com/invite/x",
				"expires_at": time.Now().Add(7 * 24 * time.Hour),
			})
		default:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	t.Cleanup(fake.Close)
	svc := NewProfileService(pool, checkr.New("test_key", fake.URL), ProfileOptions{Package: "basic"})

	user := newUser(t, pool, "Checked")
	cleanupUsers(t, pool, user)
	exec(t, pool, `UPDATE users SET first_name = 'Pat', last_name = 'Doe' WHERE id = $1`, user)

	var setting []byte
	if err := pool.QueryRow(ctx, `SELECT value FROM platform_settings WHERE key = 'background_check_requires_payment'`).Scan(&setting); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `UPDATE platform_settings SET value = $1 WHERE key = 'background_check_requires_payment'`, setting)
	})
	exec(t, pool, `UPDATE platform_settings SET value = 'true' WHERE key = 'background_check_requires_payment'`)

	offer := func() BackgroundCheckOffer {
		t.Helper()
		o, err := svc.BackgroundCheckOffer(ctx, user)
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	start := func() error {
		_, _, err := svc.StartBackgroundCheck(ctx, user, "CA", "")
		return err
	}

	if o := offer(); !o.Available || !o.PaymentRequired || o.Paid {
		t.Fatalf("before paying: %+v", o)
	}
	if err := start(); !containsCode(err, CodePurchaseRequired) {
		t.Fatalf("start without a purchase: %v", err)
	}
	if invitations.Load() != 0 {
		t.Fatal("Checkr was asked for an invitation before payment")
	}

	exec(t, pool, `INSERT INTO entitlements (user_id, product_key, subject_type, subject_id, source)
		VALUES ($1, 'background_check', 'user', $1, 'admin')`, user)
	if !offer().Paid {
		t.Fatal("an unused purchase should cover the next check")
	}
	if err := start(); err != nil {
		t.Fatal(err)
	}
	var unused int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM entitlements WHERE user_id = $1 AND consumed_at IS NULL`, user).Scan(&unused); err != nil || unused != 0 {
		t.Fatalf("the purchase should be used up: unused = %d, err = %v", unused, err)
	}

	// Expired without a report: reopens on the same purchase.
	exec(t, pool, `UPDATE users SET background_check_status = 'expired' WHERE id = $1`, user)
	if !offer().Paid {
		t.Fatal("an expired, unfinished invitation should be covered")
	}
	if err := start(); err != nil {
		t.Fatalf("reopen after expiry: %v", err)
	}

	// A finished report needs a new purchase.
	exec(t, pool, `UPDATE users SET background_check_status = 'consider', checkr_report_id = 'rep_1' WHERE id = $1`, user)
	if offer().Paid {
		t.Fatal("a finished report must not be covered")
	}
	if err := start(); !containsCode(err, CodePurchaseRequired) {
		t.Fatalf("start after a report: %v", err)
	}

	// A refunded purchase doesn't cover a reopen.
	exec(t, pool, `INSERT INTO entitlements (user_id, product_key, subject_type, subject_id, source)
		VALUES ($1, 'background_check', 'user', $1, 'admin')`, user)
	if err := start(); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `UPDATE entitlements SET revoked_at = now() WHERE user_id = $1`, user)
	exec(t, pool, `UPDATE users SET background_check_status = 'expired' WHERE id = $1`, user)
	if err := start(); !containsCode(err, CodePurchaseRequired) {
		t.Fatalf("reopen on a refunded purchase: %v", err)
	}

	// The platform pays.
	exec(t, pool, `UPDATE platform_settings SET value = 'false' WHERE key = 'background_check_requires_payment'`)
	if o := offer(); o.PaymentRequired {
		t.Fatalf("free checks: %+v", o)
	}
	if err := start(); err != nil {
		t.Fatalf("free check: %v", err)
	}
	if got := invitations.Load(); got != 4 {
		t.Fatalf("invitations = %d, want 4", got)
	}
}
