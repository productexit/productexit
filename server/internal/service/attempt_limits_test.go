package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/ratelimit"
)

// limitAttempts turns the real limits on for a test and clears the user's
// counters afterwards.
func limitAttempts(t *testing.T, authSvc *AuthService, userID uuid.UUID) {
	t.Helper()
	authSvc.WithAttemptLimits(ratelimit.NewPolicy(ratelimit.NewPostgres(authSvc.pool), nil))
	t.Cleanup(func() {
		_, _ = authSvc.pool.Exec(context.Background(), `DELETE FROM rate_limits WHERE key LIKE '%' || $1`, userID.String())
	})
}

// Every signed-in endpoint that takes a second factor draws on one budget, and
// once it is gone even the right code is refused.
func TestSecondFactorGuessesShareOneLimit(t *testing.T) {
	mfa, authSvc := newTestMFA(t)
	ctx := context.Background()
	sess, err := authSvc.Signup(ctx, "guess-"+uuid.NewString()+"@example.com", "a-long-password", "Guess")
	if err != nil {
		t.Fatal(err)
	}
	userID := sess.User.ID
	t.Cleanup(func() { cleanupMFAUser(t, mfa, userID) })
	markEmailVerified(t, mfa, userID)
	limitAttempts(t, authSvc, userID)
	clock := time.Now().Truncate(30 * time.Second)
	mfa.now = func() time.Time { return clock }

	setup, err := mfa.StartSetup(ctx, userID, "a-long-password")
	if err != nil {
		t.Fatal(err)
	}
	wrong := func() string { // never one of the three codes valid now
		for _, c := range []string{"000000", "111111", "222222", "333333"} {
			if c != codeAt(t, setup.Secret, clock) && c != codeAt(t, setup.Secret, clock.Add(-30*time.Second)) &&
				c != codeAt(t, setup.Secret, clock.Add(30*time.Second)) {
				return c
			}
		}
		panic("unreachable")
	}
	_, err = mfa.ConfirmSetup(ctx, userID, wrong())
	wantCode(t, err, CodeMFAInvalid)
	if _, err := mfa.ConfirmSetup(ctx, userID, codeAt(t, setup.Secret, clock)); err != nil {
		t.Fatal(err)
	}

	// Right codes and requests with no code don't use the budget up, however many.
	limit := ratelimit.Defaults["second_factor_user"].Limit
	for i := range limit * 2 {
		clock = clock.Add(30 * time.Second)
		if err := mfa.VerifyStepUp(ctx, userID, codeAt(t, setup.Secret, clock), ""); err != nil {
			t.Fatalf("step-up %d: %v", i+1, err)
		}
		wantCode(t, mfa.VerifyStepUp(ctx, userID, "", ""), "VALIDATION_FAILED")
	}

	guesses := []func() error{
		func() error { return mfa.VerifyStepUp(ctx, userID, wrong(), "") },
		func() error { return mfa.Disable(ctx, userID, wrong(), "") },
		func() error { _, err := mfa.RegenerateRecoveryCodes(ctx, userID, wrong(), ""); return err },
		func() error { return mfa.VerifyStepUp(ctx, userID, "", "AAAAA-AAAAA") },
	}
	for i := 1; i < limit; i++ { // one was spent confirming setup
		wantCode(t, guesses[i%len(guesses)](), CodeMFAInvalid)
	}
	for _, guess := range guesses {
		wantCode(t, guess(), "RATE_LIMITED")
	}
	_, err = mfa.ConfirmSetup(ctx, userID, wrong())
	wantCode(t, err, "RATE_LIMITED")
	clock = clock.Add(30 * time.Second)
	wantCode(t, mfa.VerifyStepUp(ctx, userID, codeAt(t, setup.Secret, clock), ""), "RATE_LIMITED")

	// The owner can still sign in: the login challenge has its own limits.
	login, err := authSvc.LoginFrom(ctx, sess.User.Email, "a-long-password", LoginMeta{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mfa.CompleteLogin(ctx, login.MFAToken, codeAt(t, setup.Secret, clock), ""); err != nil {
		t.Fatalf("login after the signed-in limit: %v", err)
	}
}

// Changing the password, changing the email and deleting the account all check
// the current password, and share one budget of wrong guesses.
func TestCurrentPasswordGuessesShareOneLimit(t *testing.T) {
	acc, authSvc := newTestAccount(t)
	ctx := context.Background()
	const pw = "a-long-password"
	sess, err := authSvc.Signup(ctx, "pw-guess-"+uuid.NewString()+"@example.com", pw, "Guess")
	if err != nil {
		t.Fatal(err)
	}
	userID := sess.User.ID
	limitAttempts(t, authSvc, userID)
	limit := ratelimit.Defaults["password_check_user"].Limit
	newEmail := "pw-guess-new-" + uuid.NewString() + "@example.com"

	// An ordinary profile save sends the same address and no password.
	for range limit * 2 {
		if _, err := authSvc.ChangeEmail(ctx, userID, sess.User.Email, ""); err != nil {
			t.Fatal(err)
		}
	}
	guesses := []func(string) error{
		func(p string) error { return authSvc.ChangePassword(ctx, userID, p, "another-long-password", "") },
		func(p string) error { _, err := authSvc.ChangeEmail(ctx, userID, newEmail, p); return err },
		func(p string) error { _, err := acc.RequestDeletion(ctx, userID, p, "DELETE"); return err },
	}
	for i := range limit {
		wantCode(t, guesses[i%len(guesses)]("wrong-password!"), "VALIDATION_FAILED")
	}
	for _, guess := range guesses {
		wantCode(t, guess(pw), "RATE_LIMITED")
	}
	if _, err := authSvc.ChangeEmail(ctx, userID, sess.User.Email, ""); err != nil {
		t.Fatalf("a profile save is limited: %v", err)
	}
}
