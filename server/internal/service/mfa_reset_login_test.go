package service

import (
	"context"
	"fmt"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/stripeidentity"
)

// lockedOut is an account with two-factor on and no way to give a code, for
// which support has just asked for a reset.
type lockedOut struct {
	mfa      *MFAService
	auth     *AuthService
	identity *IdentityService
	stripe   *fakeStripe
	user     uuid.UUID
	email    string
}

func newLockedOut(t *testing.T, kyc, sessionOnFile string) lockedOut {
	t.Helper()
	mfa, authSvc := newTestMFA(t)
	ctx := t.Context()
	l := lockedOut{mfa: mfa, auth: authSvc, stripe: &fakeStripe{sessions: map[string]*fakeSession{}}, email: "locked-" + uuid.NewString() + "@example.com"}
	srv := httptest.NewServer(l.stripe)
	t.Cleanup(srv.Close)
	l.identity = NewIdentityService(mfa.pool, stripeidentity.New("sk_test_x", srv.URL), IdentityOptions{
		ReturnURL: "https://productexit.test/profile", LoginURL: "https://productexit.test/login", AllowUnsignedWebhooks: true,
	}).WithMFAReset(mfa)
	sess, err := authSvc.Signup(ctx, l.email, "a-long-password", "Locked Out")
	if err != nil {
		t.Fatal(err)
	}
	l.user = sess.User.ID
	t.Cleanup(func() { cleanupMFAUser(t, mfa, l.user) })
	t.Cleanup(func() {
		_, _ = mfa.pool.Exec(context.Background(), `DELETE FROM mfa_reset_requests WHERE user_id = $1`, l.user)
	})
	markEmailVerified(t, mfa, l.user)
	setup, err := mfa.StartSetup(ctx, l.user, "a-long-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mfa.ConfirmSetup(ctx, l.user, codeAt(t, setup.Secret, mfa.now())); err != nil {
		t.Fatal(err)
	}
	exec(t, mfa.pool, `UPDATE users SET kyc_status = $2, stripe_identity_session_id = NULLIF($3, '') WHERE id = $1`, l.user, kyc, sessionOnFile)
	if sessionOnFile != "" {
		l.stripe.sessions[sessionOnFile] = &fakeSession{status: "requires_input"}
	}
	return l
}

func (l lockedOut) login(t *testing.T) Session {
	t.Helper()
	sess, err := l.auth.Login(t.Context(), l.email, "a-long-password")
	if err != nil {
		t.Fatal(err)
	}
	return sess
}

func (l lockedOut) mfaOn(t *testing.T) bool {
	t.Helper()
	st, err := l.mfa.Status(t.Context(), l.user)
	if err != nil {
		t.Fatal(err)
	}
	return st.Enabled
}

// Someone who lost their authenticator can't sign in, so a reset support asked
// for has to be finishable from the sign-in page, with the password alone.
func TestTwoFactorResetFromTheSignInPage(t *testing.T) {
	for _, c := range []struct{ name, kyc, session string }{
		{"verified before", "verified", "vs_old_" + uuid.NewString()},
		{"a check left unfinished", "unverified", "vs_open_" + uuid.NewString()},
		{"never verified", "unverified", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := newLockedOut(t, c.kyc, c.session)
			ctx := t.Context()

			// Nothing to offer until support asks for the reset.
			first := l.login(t)
			if first.MFAResetPending {
				t.Fatal("sign-in offers a reset nobody asked for")
			}
			_, _, err := l.identity.StartReset(ctx, first.MFAToken)
			wantCode(t, err, "CONFLICT")

			if err := l.mfa.ResetForUser(ctx, newStaff(t, l.mfa.pool, "admin"), l.user); err != nil {
				t.Fatal(err)
			}
			_, _, err = l.identity.StartReset(ctx, "not-a-token")
			wantCode(t, err, CodeMFAChallenge)
			sess := l.login(t)
			if !sess.MFAResetPending {
				t.Fatal("sign-in doesn't offer the reset")
			}
			link, done, err := l.identity.StartReset(ctx, sess.MFAToken)
			if err != nil || done || link == "" {
				t.Fatalf("start = %q, %v, %v; want a link", link, done, err)
			}
			var newSession string
			if err := l.mfa.pool.QueryRow(ctx, `SELECT stripe_identity_session_id FROM users WHERE id = $1`, l.user).Scan(&newSession); err != nil {
				t.Fatal(err)
			}
			if newSession == c.session {
				t.Fatal("the check on file when the reset was asked for can't finish it")
			}
			// Clicking again carries on with the same check.
			if again, _, err := l.identity.StartReset(ctx, sess.MFAToken); err != nil || again != link+"/resume" {
				t.Fatalf("second start = %q, %v; want the same check", again, err)
			}
			if !l.mfaOn(t) {
				t.Fatal("two-factor went off before the check")
			}

			l.stripe.sessions[newSession].status = "verified"
			if _, done, err := l.identity.StartReset(ctx, sess.MFAToken); err != nil || !done {
				t.Fatalf("after the check: done = %v, %v", done, err)
			}
			if l.mfaOn(t) {
				t.Fatal("two-factor is still on after the check")
			}
			if in := l.login(t); in.MFARequired || in.AccessToken == "" {
				t.Fatal("sign-in still asks for a code")
			}
		})
	}
}

// Stripe's webhook finishes the reset even if the person never comes back.
func TestIdentityWebhookFinishesATwoFactorReset(t *testing.T) {
	for _, kyc := range []string{"verified", "unverified"} {
		l := newLockedOut(t, kyc, "vs_old_"+uuid.NewString())
		ctx := t.Context()
		if err := l.mfa.ResetForUser(ctx, newStaff(t, l.mfa.pool, "admin"), l.user); err != nil {
			t.Fatal(err)
		}
		if _, _, err := l.identity.StartReset(ctx, l.login(t).MFAToken); err != nil {
			t.Fatal(err)
		}
		var session string
		if err := l.mfa.pool.QueryRow(ctx, `SELECT stripe_identity_session_id FROM users WHERE id = $1`, l.user).Scan(&session); err != nil {
			t.Fatal(err)
		}
		body := fmt.Sprintf(`{"type":"identity.verification_session.verified","data":{"object":{"id":%q,"object":"identity.verification_session","status":"verified"}}}`, session)
		if err := l.identity.HandleWebhook(ctx, []byte(body), ""); err != nil {
			t.Fatal(err)
		}
		if l.mfaOn(t) {
			t.Errorf("%s account: two-factor is still on after the webhook", kyc)
		}
	}
}
