package service

import (
	"context"
	"log/slog"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/escrowcom"
	"github.com/productexit/productexit/server/internal/integrations"
	"github.com/productexit/productexit/server/internal/mailer"
	"github.com/productexit/productexit/server/internal/mailer/mailertest"
	"github.com/productexit/productexit/server/internal/repos"
)

var verifyTokenRE = regexp.MustCompile(`/verify-email\?token=([A-Za-z0-9_-]+)`)

type verifyFixture struct {
	svc   *AuthService
	smtp  *mailertest.Server
	email string
	id    uuid.UUID
}

// newVerifyFixture signs a user up with the mailer attached, so the signup
// confirmation is the first message in the inbox.
func newVerifyFixture(t *testing.T) verifyFixture {
	t.Helper()
	svc := newTestAuthService(t)
	store, err := integrations.NewStore(svc.pool, "0123456789abcdef0123456789abcdef", false)
	if err != nil {
		t.Fatal(err)
	}
	smtp := mailertest.Start(t)
	t.Setenv("SMTP_HOST", smtp.Host)
	t.Setenv("SMTP_PORT", smtp.Port)
	t.Setenv("EMAIL_FROM", "Product Exit <no-reply@example.com>")
	svc.WithMailer(mailer.New(store), "https://app.example/")

	email := "verify-" + uuid.NewString() + "@example.com"
	sess, err := svc.Signup(context.Background(), email, "a-long-password", "Vera Fy")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = svc.pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, sess.User.ID)
	})
	return verifyFixture{svc: svc, smtp: smtp, email: email, id: sess.User.ID}
}

// lastToken waits for background mail and returns the token in the newest
// message, or "" when the inbox has grown by nothing since `before`.
func (f verifyFixture) lastToken(t *testing.T, before int) string {
	t.Helper()
	f.svc.mailWG.Wait()
	msgs := f.smtp.Messages()
	if len(msgs) == before {
		return ""
	}
	m := verifyTokenRE.FindStringSubmatch(msgs[len(msgs)-1])
	if m == nil {
		t.Fatalf("no verify link in %q", msgs[len(msgs)-1])
	}
	return m[1]
}

func (f verifyFixture) verified(t *testing.T) bool {
	t.Helper()
	u, err := f.svc.Me(context.Background(), f.id)
	if err != nil {
		t.Fatal(err)
	}
	return u.EmailVerified
}

func TestSignupSendsVerificationAndLinkConfirms(t *testing.T) {
	f := newVerifyFixture(t)
	ctx := context.Background()
	if f.verified(t) {
		t.Fatal("new account must start unverified")
	}
	tok := f.lastToken(t, 0)
	if tok == "" {
		t.Fatal("no confirmation email after signup")
	}
	if err := f.svc.VerifyEmail(ctx, f.id, tok); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !f.verified(t) {
		t.Fatal("account should be verified")
	}
	wantCode(t, f.svc.VerifyEmail(ctx, f.id, tok), CodeVerifyTokenInvalid) // single use
	wantCode(t, f.svc.VerifyEmail(ctx, f.id, "nope"), CodeVerifyTokenInvalid)
	wantCode(t, f.svc.VerifyEmail(ctx, f.id, ""), CodeVerifyTokenInvalid)
}

func TestVerifyEmailRequiresMatchingSession(t *testing.T) {
	f := newVerifyFixture(t)
	ctx := context.Background()
	tok := f.lastToken(t, 0)
	if tok == "" {
		t.Fatal("no confirmation email after signup")
	}

	// The link alone does nothing, and stays usable.
	wantCode(t, f.svc.VerifyEmail(ctx, uuid.Nil, tok), "UNAUTHORIZED")
	if f.verified(t) {
		t.Fatal("logged-out confirm must not verify")
	}

	other := newUser(t, f.svc.pool, "Other")
	cleanupUsers(t, f.svc.pool, other)
	wantCode(t, f.svc.VerifyEmail(ctx, other, tok), CodeVerifyAccountMismatch)
	if f.verified(t) {
		t.Fatal("another account must not verify this link")
	}

	if err := f.svc.VerifyEmail(ctx, f.id, tok); err != nil {
		t.Fatal(err)
	}
	if !f.verified(t) {
		t.Fatal("matching session should verify")
	}
}

func TestVerifyEmailExpiredLink(t *testing.T) {
	f := newVerifyFixture(t)
	tok := f.lastToken(t, 0)
	exec(t, f.svc.pool, `UPDATE email_verification_tokens SET expires_at = now() - interval '1 second' WHERE user_id = $1`, f.id)
	wantCode(t, f.svc.VerifyEmail(context.Background(), f.id, tok), CodeVerifyTokenInvalid)
	if f.verified(t) {
		t.Fatal("an expired link must not verify")
	}
}

func TestVerifyTokenLifetimeIs48Hours(t *testing.T) {
	f := newVerifyFixture(t)
	var hours float64
	if err := f.svc.pool.QueryRow(context.Background(),
		`SELECT extract(epoch FROM expires_at - created_at) / 3600 FROM email_verification_tokens WHERE user_id = $1`, f.id).Scan(&hours); err != nil {
		t.Fatal(err)
	}
	if hours < 47.9 || hours > 48.1 {
		t.Fatalf("lifetime = %.2fh", hours)
	}
}

func TestResendRateLimits(t *testing.T) {
	f := newVerifyFixture(t)
	ctx := context.Background()
	// Signup just issued a link, so a resend within the minute is refused.
	wantCode(t, f.svc.ResendVerification(ctx, f.id), CodeRateLimited)

	// Age the signup link past the minute: a resend goes through, and a
	// second one straight after does not.
	exec(t, f.svc.pool, `UPDATE email_verification_tokens SET created_at = now() - interval '2 minutes' WHERE user_id = $1`, f.id)
	f.svc.mailWG.Wait()
	before := len(f.smtp.Messages())
	if err := f.svc.ResendVerification(ctx, f.id); err != nil {
		t.Fatal(err)
	}
	if f.lastToken(t, before) == "" {
		t.Fatal("resend sent nothing")
	}
	wantCode(t, f.svc.ResendVerification(ctx, f.id), CodeRateLimited)

	// Five in a day: with five links already issued, even an old minute is refused.
	for range 3 {
		exec(t, f.svc.pool, `UPDATE email_verification_tokens SET created_at = now() - interval '2 minutes' WHERE user_id = $1`, f.id)
		if err := f.svc.ResendVerification(ctx, f.id); err != nil {
			t.Fatal(err)
		}
		f.svc.mailWG.Wait()
	}
	exec(t, f.svc.pool, `UPDATE email_verification_tokens SET created_at = now() - interval '2 minutes' WHERE user_id = $1`, f.id)
	wantCode(t, f.svc.ResendVerification(ctx, f.id), CodeRateLimited)
}

func TestResendIsNoopWhenVerified(t *testing.T) {
	f := newVerifyFixture(t)
	if err := f.svc.VerifyEmail(context.Background(), f.id, f.lastToken(t, 0)); err != nil {
		t.Fatal(err)
	}
	before := len(f.smtp.Messages())
	if err := f.svc.ResendVerification(context.Background(), f.id); err != nil {
		t.Fatal(err)
	}
	if f.lastToken(t, before) != "" {
		t.Fatal("verified account should not get another email")
	}
}

func TestChangeEmail(t *testing.T) {
	f := newVerifyFixture(t)
	ctx := context.Background()
	if err := f.svc.VerifyEmail(ctx, f.id, f.lastToken(t, 0)); err != nil {
		t.Fatal(err)
	}
	newEmail := "changed-" + uuid.NewString() + "@example.com"

	_, err := f.svc.ChangeEmail(ctx, f.id, newEmail, "wrong-password-here")
	wantCode(t, err, "VALIDATION_FAILED")

	before := len(f.smtp.Messages())
	u, err := f.svc.ChangeEmail(ctx, f.id, newEmail, "a-long-password")
	if err != nil {
		t.Fatal(err)
	}
	if u.Email != newEmail || u.EmailVerified {
		t.Fatalf("user = %q verified=%v", u.Email, u.EmailVerified)
	}
	f.svc.mailWG.Wait()
	msgs := f.smtp.Messages()[before:]
	if len(msgs) != 2 {
		t.Fatalf("messages = %d, want a link and a notice", len(msgs))
	}
	var link, notice string
	for _, m := range msgs {
		switch {
		case strings.Contains(m, "To: <"+newEmail+">"):
			link = m
		case strings.Contains(m, "To: <"+f.email+">"):
			notice = m
		}
	}
	if !verifyTokenRE.MatchString(link) {
		t.Fatalf("new address got no confirmation link: %q", link)
	}
	if !strings.Contains(notice, newEmail) {
		t.Fatalf("old address got no notice: %q", notice)
	}
	if err := f.svc.VerifyEmail(ctx, f.id, verifyTokenRE.FindStringSubmatch(link)[1]); err != nil {
		t.Fatalf("verify new address: %v", err)
	}
	if !f.verified(t) {
		t.Fatal("new address should be verified after the link")
	}
}

func TestChangeEmailInvalidatesOldLink(t *testing.T) {
	f := newVerifyFixture(t)
	ctx := context.Background()
	oldTok := f.lastToken(t, 0)
	if _, err := f.svc.ChangeEmail(ctx, f.id, "moved-"+uuid.NewString()+"@example.com", "a-long-password"); err != nil {
		t.Fatal(err)
	}
	wantCode(t, f.svc.VerifyEmail(ctx, f.id, oldTok), CodeVerifyTokenInvalid)
}

func TestChangeEmailTaken(t *testing.T) {
	f := newVerifyFixture(t)
	other := newUser(t, f.svc.pool, "Other")
	cleanupUsers(t, f.svc.pool, other)
	var otherEmail string
	if err := f.svc.pool.QueryRow(context.Background(), `SELECT email FROM users WHERE id = $1`, other).Scan(&otherEmail); err != nil {
		t.Fatal(err)
	}
	_, err := f.svc.ChangeEmail(context.Background(), f.id, otherEmail, "a-long-password")
	wantCode(t, err, CodeEmailTaken)
}

func TestChangeEmailLockedByDeal(t *testing.T) {
	f := newVerifyFixture(t)
	pool := f.svc.pool
	ctx := context.Background()
	seller := newUser(t, pool, "Seller")
	cleanupUsers(t, pool, seller, f.id)

	deal := dealFor(t, pool, seller, f.id)
	for _, status := range []string{"awaiting_signatures", "cancelled"} {
		exec(t, pool, `UPDATE deals SET status = $2 WHERE id = $1`, deal, status)
		if _, err := f.svc.ChangeEmail(ctx, f.id, "free-"+uuid.NewString()+"@example.com", "a-long-password"); err != nil {
			t.Fatalf("status %s should allow the change: %v", status, err)
		}
	}
	exec(t, pool, `UPDATE deals SET status = 'awaiting_funding' WHERE id = $1`, deal)
	_, err := f.svc.ChangeEmail(ctx, f.id, "locked-"+uuid.NewString()+"@example.com", "a-long-password")
	wantCode(t, err, CodeEmailLocked)
}

// dealFor opens a minimal deal between seller and buyer for the lock tests.
func dealFor(t *testing.T, pool *pgxpool.Pool, seller, buyer uuid.UUID) uuid.UUID {
	t.Helper()
	p := publishAuction(t, pool, seller, 100_000, 500_000)
	ctx := context.Background()
	bidID, err := repos.InsertBid(ctx, pool, p.Listing.ID, buyer, 500_000)
	if err != nil {
		t.Fatal(err)
	}
	id, err := repos.CreateDeal(ctx, pool, repos.NewDeal{
		ListingID: p.Listing.ID, BidID: &bidID, BuyerID: buyer, SellerID: seller,
		AmountCents: 500_000, AskingPriceCents: 500_000, Currency: "USD",
		FeeBps: 500, InspectionDays: 7, SupportDays: 30, NonCompeteMonths: 12,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestUnverifiedUsersAreGated(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	var id uuid.UUID
	if err := pool.QueryRow(ctx,
		`INSERT INTO users (email, password_hash, display_name) VALUES ($1, 'x', 'Unverified') RETURNING id`,
		"gate-"+uuid.NewString()+"@example.com").Scan(&id); err != nil {
		t.Fatal(err)
	}
	cleanupUsers(t, pool, id)
	n := uuid.New()

	offers := NewOfferService(pool)
	_, err := offers.MakeOffer(ctx, id, n, MakeOfferInput{AmountCents: 100_00})
	wantCode(t, err, CodeEmailNotVerified)
	_, err = offers.Accept(ctx, id, n, AcceptOfferInput{Signing: esigned("Una Verified")})
	wantCode(t, err, CodeEmailNotVerified)

	wantCode(t, NewAuctionService(pool, slog.New(slog.DiscardHandler)).PlaceBid(ctx, id, n, 100_00), CodeEmailNotVerified)

	msgs := NewMessageService(pool)
	_, err = msgs.Inquire(ctx, id, n, "hello", nil)
	wantCode(t, err, CodeEmailNotVerified)
	_, err = msgs.Reply(ctx, id, n, "hello", nil)
	wantCode(t, err, CodeEmailNotVerified)

	wantCode(t, NewNDAService(pool, nil).Sign(ctx, n, id, esigned("Una Verified")), CodeEmailNotVerified)

	studio := NewStudioService(pool)
	_, err = studio.Publish(ctx, id, n)
	wantCode(t, err, CodeEmailNotVerified)
	_, err = studio.AcceptHighBid(ctx, id, n, esigned("Una Verified"))
	wantCode(t, err, CodeEmailNotVerified)

	esc := NewEscrowService(pool, escrowcom.New("api@productexit.test", "k", "http://127.0.0.1:1"), NewDealService(pool), EscrowOptions{})
	_, err = esc.Start(ctx, id, n)
	wantCode(t, err, CodeEmailNotVerified)

	// Once verified, the same call gets past the gate (and fails on the missing listing).
	exec(t, pool, `UPDATE users SET email_verified_at = now() WHERE id = $1`, id)
	_, err = offers.MakeOffer(ctx, id, n, MakeOfferInput{AmountCents: 100_00})
	if err == nil {
		t.Fatal("expected not found")
	}
	wantCode(t, err, "NOT_FOUND")
}

func TestSkippedEmailVerification(t *testing.T) {
	svc := newTestAuthService(t).WithoutEmailVerification()
	ctx := context.Background()
	sess, err := svc.Signup(ctx, "skip-"+uuid.NewString()+"@example.com", "a-long-password", "Skipper")
	if err != nil {
		t.Fatal(err)
	}
	cleanupUsers(t, svc.pool, sess.User.ID)
	if !sess.User.EmailVerified {
		t.Fatal("signup should count as verified")
	}
	u, err := svc.ChangeEmail(ctx, sess.User.ID, "skip-"+uuid.NewString()+"@example.com", "a-long-password")
	if err != nil || !u.EmailVerified || u.Email == sess.User.Email {
		t.Fatalf("change email: %v %+v", err, u)
	}
	if err := requireVerifiedEmail(ctx, svc.pool, u.ID); err != nil {
		t.Fatal(err)
	}
}
