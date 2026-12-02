package service

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/storage"
)

func newTestAccount(t *testing.T) (*AccountService, *AuthService) {
	t.Helper()
	mfa, authSvc := newTestMFA(t) // sets up the pool, migrations and AuthService
	acc := NewAccountService(mfa.pool, authSvc, storage.NewLocal(t.TempDir()), t.TempDir(), "https://productexit.test")
	return acc, authSvc
}

// insertPublishedListing creates a product and a live listing for owner, for
// tests that need a blocker or a counterparty. It returns the listing id.
func insertPublishedListing(t *testing.T, acc *AccountService, owner uuid.UUID) (listingID, productID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	productID = uuid.New()
	listingID = uuid.New()
	if _, err := acc.pool.Exec(ctx, `INSERT INTO products (id, owner_id, name, tagline, category, billing_model, stage, started_on)
		VALUES ($1, $2, 'Test Product', 'A test', 'developer_tools', 'subscription', 'pre_revenue', '2020-01-01')`,
		productID, owner); err != nil {
		t.Fatal(err)
	}
	if _, err := acc.pool.Exec(ctx, `INSERT INTO listings (id, product_id, status, asking_price_cents, currency, published_at)
		VALUES ($1, $2, 'published', 100000, 'USD', now())`, listingID, productID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = acc.pool.Exec(bg, `DELETE FROM conversation_messages WHERE conversation_id IN (SELECT id FROM conversations WHERE listing_id = $1)`, listingID)
		_, _ = acc.pool.Exec(bg, `DELETE FROM conversations WHERE listing_id = $1`, listingID)
		_, _ = acc.pool.Exec(bg, `DELETE FROM deals WHERE listing_id = $1`, listingID)
		_, _ = acc.pool.Exec(bg, `DELETE FROM offers WHERE listing_id = $1`, listingID)
		_, _ = acc.pool.Exec(bg, `DELETE FROM listings WHERE id = $1`, listingID)
		_, _ = acc.pool.Exec(bg, `DELETE FROM products WHERE id = $1`, productID)
	})
	return listingID, productID
}

func TestDeletionRefusedWhileListingLive(t *testing.T) {
	acc, authSvc := newTestAccount(t)
	ctx := context.Background()
	const pw = "a-long-password"
	sess, err := authSvc.Signup(ctx, "del-live-"+uuid.NewString()+"@example.com", pw, "Live Seller")
	if err != nil {
		t.Fatal(err)
	}
	insertPublishedListing(t, acc, sess.User.ID)

	_, err = acc.RequestDeletion(ctx, sess.User.ID, pw, "DELETE")
	wantCode(t, err, CodeDeleteBlock)
	if !strings.Contains(err.Error(), "Withdraw your live listing") {
		t.Fatalf("blocker message does not say what to do: %v", err)
	}
}

func TestLastAdminCannotScheduleDeletion(t *testing.T) {
	acc, authSvc := newTestAccount(t)
	ctx := context.Background()
	const pw = "a-long-password"
	keeper, err := authSvc.Signup(ctx, "last-admin-"+uuid.NewString()+"@example.com", pw, "Last Admin")
	if err != nil {
		t.Fatal(err)
	}
	other, err := authSvc.Signup(ctx, "other-admin-"+uuid.NewString()+"@example.com", pw, "Other Admin")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = acc.pool.Exec(context.Background(), `DELETE FROM users WHERE id = ANY($1)`, []uuid.UUID{keeper.User.ID, other.User.ID})
	})
	withoutOtherAdmins(t, authSvc, uuid.Nil)
	exec(t, acc.pool, `UPDATE users SET platform_role = 'admin' WHERE id = $1`, keeper.User.ID)

	_, err = acc.RequestDeletion(ctx, keeper.User.ID, pw, "DELETE")
	wantCode(t, err, "CONFLICT")
	if !strings.Contains(err.Error(), "at least one admin") {
		t.Fatalf("err = %v", err)
	}
	row, err := loadAccountRow(ctx, acc, keeper.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.DeletionScheduledFor != nil {
		t.Fatal("last admin was scheduled for deletion")
	}
	if _, err := authSvc.Refresh(ctx, keeper.RefreshToken); err != nil {
		t.Fatal("refusal revoked the session")
	}

	exec(t, acc.pool, `UPDATE users SET platform_role = 'admin' WHERE id = $1`, other.User.ID)
	if _, err := acc.RequestDeletion(ctx, keeper.User.ID, pw, "DELETE"); err != nil {
		t.Fatalf("admin with a colleague: %v", err)
	}
	row, err = loadAccountRow(ctx, acc, keeper.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.DeletionScheduledFor == nil {
		t.Fatal("deletion was not scheduled once another admin existed")
	}

	// The other admin is demoted during the grace period. Purging must keep the last one.
	exec(t, acc.pool, `UPDATE users SET platform_role = 'user' WHERE id = $1`, other.User.ID)
	// Due, and earlier than any other scheduled account, so one purge claims this row.
	exec(t, acc.pool, `UPDATE users SET deletion_scheduled_for = LEAST(
		now() - interval '1 minute',
		COALESCE((SELECT MIN(deletion_scheduled_for) FROM users
		           WHERE deletion_scheduled_for IS NOT NULL AND deleted_at IS NULL AND id <> $1),
		         now()) - interval '1 second')
		WHERE id = $1`, keeper.User.ID)
	if _, err := acc.purgeOne(ctx); err != nil {
		t.Fatal(err)
	}
	var role string
	var deletedAt *time.Time
	if err := acc.pool.QueryRow(ctx, `SELECT platform_role, deleted_at, deletion_scheduled_for FROM users WHERE id = $1`, keeper.User.ID).
		Scan(&role, &deletedAt, &row.DeletionScheduledFor); err != nil {
		t.Fatal(err)
	}
	if role != "admin" || deletedAt != nil || row.DeletionScheduledFor != nil {
		t.Fatalf("last admin after purge: role=%s deleted=%v scheduled=%v", role, deletedAt, row.DeletionScheduledFor)
	}
}

func TestDeletionChecksPasswordAndConfirmation(t *testing.T) {
	acc, authSvc := newTestAccount(t)
	ctx := context.Background()
	const pw = "a-long-password"
	sess, err := authSvc.Signup(ctx, "del-check-"+uuid.NewString()+"@example.com", pw, "Checker")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := acc.RequestDeletion(ctx, sess.User.ID, pw, "delete"); err == nil {
		t.Fatal("lower-case confirmation accepted")
	}
	if _, err := acc.RequestDeletion(ctx, sess.User.ID, "wrong-password!", "DELETE"); err == nil {
		t.Fatal("wrong password accepted")
	}
}

func TestDeletionGraceCancelledByLoginThenAnonymised(t *testing.T) {
	acc, authSvc := newTestAccount(t)
	ctx := context.Background()
	const pw = "a-long-password"
	email := "del-grace-" + uuid.NewString() + "@example.com"
	sess, err := authSvc.Signup(ctx, email, pw, "Grace Person")
	if err != nil {
		t.Fatal(err)
	}
	userID := sess.User.ID

	when, err := acc.RequestDeletion(ctx, userID, pw, "DELETE")
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Until(when); d < 13*24*time.Hour || d > 15*24*time.Hour {
		t.Fatalf("grace period = %v, want about 14 days", d)
	}
	// The sessions are revoked: the old refresh token no longer works.
	if _, err := authSvc.Refresh(ctx, sess.RefreshToken); err == nil {
		t.Fatal("refresh still works after deletion was requested")
	}
	// Logging in cancels the request.
	if _, err := authSvc.LoginFrom(ctx, email, pw, LoginMeta{}); err != nil {
		t.Fatal(err)
	}
	u, _ := loadAccountRow(ctx, acc, userID)
	if u.DeletionScheduledFor != nil {
		t.Fatal("login did not cancel the scheduled deletion")
	}

	// A product that was never listed is a draft: the purge removes it.
	draftProduct := uuid.New()
	if _, err := acc.pool.Exec(ctx, `INSERT INTO products (id, owner_id, name, tagline, category, billing_model, stage, started_on)
		VALUES ($1, $2, 'Draft', '', 'developer_tools', 'subscription', 'pre_revenue', '2020-01-01')`, draftProduct, userID); err != nil {
		t.Fatal(err)
	}

	// Ask again and let the grace period pass: the purge anonymises the row.
	if _, err := acc.RequestDeletion(ctx, userID, pw, "DELETE"); err != nil {
		t.Fatal(err)
	}
	if _, err := acc.pool.Exec(ctx, `UPDATE users SET deletion_scheduled_for = now() - interval '1 minute' WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	// Drain the due queue: the shared dev database can hold other due accounts,
	// and purgeOne handles one at a time.
	for range 500 {
		found, err := acc.purgeOne(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !found {
			break
		}
	}
	u, _ = loadAccountRow(ctx, acc, userID)
	if u.DeletedAt == nil || u.DisplayName != "Deleted user" || u.Email != "deleted+"+userID.String()+"@productexit.invalid" {
		t.Fatalf("account not anonymised: %+v", u)
	}
	if _, err := authSvc.LoginFrom(ctx, u.Email, pw, LoginMeta{}); err == nil {
		t.Fatal("anonymised account can still log in")
	}
	if err := authSvc.EnsureActive(ctx, userID); err == nil {
		t.Fatal("anonymised account passes EnsureActive")
	}
	var drafts int
	if err := acc.pool.QueryRow(ctx, `SELECT count(*) FROM products WHERE id = $1`, draftProduct).Scan(&drafts); err != nil {
		t.Fatal(err)
	}
	if drafts != 0 {
		t.Fatal("draft product survived deletion")
	}
}

func TestDeletionDoesNotEmailOtherParties(t *testing.T) {
	acc, authSvc := newTestAccount(t)
	ctx := context.Background()
	seller, err := authSvc.Signup(ctx, "seller-"+uuid.NewString()+"@example.com", "a-long-password", "Seller Name")
	if err != nil {
		t.Fatal(err)
	}
	buyer, err := authSvc.Signup(ctx, "buyer-"+uuid.NewString()+"@example.com", "a-long-password", "Buyer Name")
	if err != nil {
		t.Fatal(err)
	}
	listingID, _ := insertPublishedListing(t, acc, seller.User.ID)
	convID := uuid.New()
	if _, err := acc.pool.Exec(ctx, `INSERT INTO conversations (id, listing_id, buyer_id, seller_id) VALUES ($1, $2, $3, $4)`,
		convID, listingID, buyer.User.ID, seller.User.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := acc.pool.Exec(ctx, `INSERT INTO conversation_messages (conversation_id, sender_id, body) VALUES ($1, $2, 'hello')`,
		convID, seller.User.ID); err != nil {
		t.Fatal(err)
	}

	// The buyer's export shows the seller by id and name, never by email.
	if _, err := acc.RequestExport(ctx, buyer.User.ID); err != nil {
		t.Fatal(err)
	}
	acc.ExportPending(ctx)
	files := exportFiles(t, acc, buyer.User.ID)
	conv := files["conversations.json"]
	if !strings.Contains(conv, seller.User.ID.String()) {
		t.Fatal("conversation export lacks the counterparty id")
	}
	if strings.Contains(conv, seller.User.Email) {
		t.Fatal("conversation export leaks the counterparty's email")
	}
	if strings.Contains(files["profile.json"], "password_hash") {
		t.Fatal("profile export contains the password hash")
	}
	if !strings.Contains(files["README.txt"], "Product Exit data export") {
		t.Fatal("README missing")
	}
}

func TestExportOncePerDayAndExpires(t *testing.T) {
	acc, authSvc := newTestAccount(t)
	ctx := context.Background()
	sess, err := authSvc.Signup(ctx, "export-"+uuid.NewString()+"@example.com", "a-long-password", "Exporter")
	if err != nil {
		t.Fatal(err)
	}
	id, err := acc.RequestExport(ctx, sess.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	// A second request inside 24 hours is refused.
	_, err = acc.RequestExport(ctx, sess.User.ID)
	var apiErr *apierr.Error
	if !errors.As(err, &apiErr) || apiErr.Status != 429 {
		t.Fatalf("second export err = %v, want 429", err)
	}
	// Before the worker runs, the download says so.
	res, err := acc.Download(ctx, sess.User.ID, id)
	if err != nil || res.Status != "queued" {
		t.Fatalf("status before build = %+v, err %v", res, err)
	}
	acc.ExportPending(ctx)
	res, err = acc.Download(ctx, sess.User.ID, id)
	if err != nil || res.Status != "ready" || len(res.Data) == 0 {
		t.Fatalf("download = %+v, err %v", res, err)
	}
	// Someone else gets a 404, not the file.
	other, err := authSvc.Signup(ctx, "other-"+uuid.NewString()+"@example.com", "a-long-password", "Other")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := acc.Download(ctx, other.User.ID, id); err == nil {
		t.Fatal("another user downloaded the export")
	}
	// Past the window it is gone.
	if _, err := acc.pool.Exec(ctx, `UPDATE data_exports SET expires_at = now() - interval '1 minute' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	acc.expireExports(ctx)
	if _, err := acc.Download(ctx, sess.User.ID, id); err == nil {
		t.Fatal("expired export still downloads")
	}
}

func exportFiles(t *testing.T, acc *AccountService, userID uuid.UUID) map[string]string {
	t.Helper()
	ctx := context.Background()
	var id uuid.UUID
	if err := acc.pool.QueryRow(ctx, `SELECT id FROM data_exports WHERE user_id = $1 ORDER BY requested_at DESC LIMIT 1`, userID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	res, err := acc.Download(ctx, userID, id)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(res.Data), int64(len(res.Data)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		out[f.Name] = string(b)
	}
	return out
}

// loadAccountRow reads a user row through the account service's pool.
func loadAccountRow(ctx context.Context, acc *AccountService, id uuid.UUID) (userRow, error) {
	var u userRow
	err := acc.pool.QueryRow(ctx, `SELECT email, display_name, deleted_at, deletion_scheduled_for FROM users WHERE id = $1`, id).
		Scan(&u.Email, &u.DisplayName, &u.DeletedAt, &u.DeletionScheduledFor)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, errors.New("no user")
	}
	return u, err
}

type userRow struct {
	Email                string
	DisplayName          string
	DeletedAt            *time.Time
	DeletionScheduledFor *time.Time
}
