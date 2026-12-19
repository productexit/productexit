package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/auth"
)

// Integration tests for rotated refresh token reuse. See newTestAuthService.

const refreshPassword = "a-long-password"

type refreshFixture struct {
	svc   *AuthService
	email string
	// first is the session whose token the tests rotate. other is a second device.
	first, other Session
}

func newRefreshFixture(t *testing.T) refreshFixture {
	t.Helper()
	svc := newTestAuthService(t)
	ctx := context.Background()
	email := "refresh-" + uuid.NewString() + "@example.com"
	first, err := svc.Signup(ctx, email, refreshPassword, "Rae Refresh")
	if err != nil {
		t.Fatal(err)
	}
	other, err := svc.Login(ctx, email, refreshPassword)
	if err != nil {
		t.Fatal(err)
	}
	return refreshFixture{svc: svc, email: email, first: first, other: other}
}

func (f refreshFixture) refresh(t *testing.T, token string) Session {
	t.Helper()
	sess, err := f.svc.Refresh(context.Background(), token)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	return sess
}

func (f refreshFixture) refused(t *testing.T, token string) {
	t.Helper()
	_, err := f.svc.Refresh(context.Background(), token)
	wantCode(t, err, "UNAUTHORIZED")
}

func (f refreshFixture) count(t *testing.T, where string) int {
	t.Helper()
	var n int
	if err := f.svc.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM refresh_tokens WHERE user_id = $1 AND (`+where+`)`, f.first.User.ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// ageRotation moves a token's rotation into the past.
func (f refreshFixture) ageRotation(t *testing.T, token, age string) {
	t.Helper()
	tag, err := f.svc.pool.Exec(context.Background(),
		`UPDATE refresh_tokens SET revoked_at = clock_timestamp() - $2::interval WHERE token_hash = $1 AND revoked_at IS NOT NULL`,
		auth.HashRefreshToken(token), age)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("age rotation: rows = %d, err = %v", tag.RowsAffected(), err)
	}
}

func TestRefreshReuseInsideWindowReturnsSameSuccessor(t *testing.T) {
	f := newRefreshFixture(t)
	next := f.refresh(t, f.first.RefreshToken)
	rows := f.count(t, "true")
	f.ageRotation(t, f.first.RefreshToken, "20 seconds")

	again := f.refresh(t, f.first.RefreshToken)
	if again.RefreshToken != next.RefreshToken {
		t.Fatal("reuse must return the successor already issued")
	}
	if d := again.RefreshExpiresAt.Sub(next.RefreshExpiresAt); d.Abs().Milliseconds() > 1 {
		t.Fatalf("reuse must not extend the session: %v", d)
	}
	if again.AccessToken == "" || again.User.ID != f.first.User.ID {
		t.Fatalf("session = %+v", again)
	}
	if got := f.count(t, "true"); got != rows {
		t.Fatalf("reuse created tokens: %d, want %d", got, rows)
	}
	// Reuse didn't slide the window forward.
	if f.count(t, "revoked_at < now() - interval '15 seconds'") != 1 {
		t.Fatal("reuse moved the rotation time")
	}
	// Only hashes are stored.
	if f.count(t, "token_hash IN ('"+next.RefreshToken+"', '"+f.first.RefreshToken+"')") != 0 {
		t.Fatal("a raw token was stored")
	}
	// The successor works, and so does the other device.
	f.refresh(t, next.RefreshToken)
	f.refresh(t, f.other.RefreshToken)
}

func TestRefreshReuseOutsideWindowRevokesEverything(t *testing.T) {
	f := newRefreshFixture(t)
	next := f.refresh(t, f.first.RefreshToken)
	f.ageRotation(t, f.first.RefreshToken, "31 seconds")

	f.refused(t, f.first.RefreshToken)
	if n := f.count(t, "revoked_at IS NULL OR grace_nonce IS NOT NULL"); n != 0 {
		t.Fatalf("live or reusable tokens left = %d", n)
	}
	f.refused(t, next.RefreshToken)
	f.refused(t, f.other.RefreshToken)
}

func TestRefreshReuseAfterSuccessorRotatedRevokesEverything(t *testing.T) {
	f := newRefreshFixture(t)
	second := f.refresh(t, f.first.RefreshToken)
	third := f.refresh(t, second.RefreshToken)
	if f.count(t, "grace_nonce IS NOT NULL") != 1 {
		t.Fatal("only the latest rotation should be reusable")
	}
	// Still inside the window, but two generations old.
	f.refused(t, f.first.RefreshToken)
	f.refused(t, third.RefreshToken)
	f.refused(t, f.other.RefreshToken)
}

func TestRefreshReuseIsBounded(t *testing.T) {
	f := newRefreshFixture(t)
	next := f.refresh(t, f.first.RefreshToken)
	for range maxRefreshGraceUses {
		if got := f.refresh(t, f.first.RefreshToken); got.RefreshToken != next.RefreshToken {
			t.Fatal("successor changed")
		}
	}
	f.refused(t, f.first.RefreshToken)
	f.refused(t, next.RefreshToken)
}

func TestRefreshConcurrent(t *testing.T) {
	f := newRefreshFixture(t)
	const tabs = 8
	var wg sync.WaitGroup
	results := make([]Session, tabs)
	errs := make([]error, tabs)
	start := make(chan struct{})
	for i := range tabs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results[i], errs[i] = f.svc.Refresh(context.Background(), f.first.RefreshToken)
		}()
	}
	close(start)
	wg.Wait()
	for i := range tabs {
		if errs[i] != nil {
			t.Fatalf("tab %d: %v", i, errs[i])
		}
		if results[i].RefreshToken != results[0].RefreshToken {
			t.Fatal("tabs got different successors")
		}
	}
	// signup + other device + one successor.
	if total, live := f.count(t, "true"), f.count(t, "revoked_at IS NULL"); total != 3 || live != 2 {
		t.Fatalf("tokens = %d, live = %d", total, live)
	}
	f.refresh(t, results[0].RefreshToken)
	f.refresh(t, f.other.RefreshToken)
}

func TestRefreshReuseAfterLogout(t *testing.T) {
	// Logging out with the current cookie, or with the one before it (the
	// response that replaced it was lost), both end the session for good.
	for _, tc := range []string{"successor", "rotated"} {
		t.Run(tc, func(t *testing.T) {
			f := newRefreshFixture(t)
			next := f.refresh(t, f.first.RefreshToken)
			cookie := next.RefreshToken
			if tc == "rotated" {
				cookie = f.first.RefreshToken
			}
			if err := f.svc.Logout(context.Background(), cookie); err != nil {
				t.Fatal(err)
			}
			// Logout leaves other devices alone.
			f.refresh(t, f.other.RefreshToken)
			if n := f.count(t, "token_hash = '"+auth.HashRefreshToken(next.RefreshToken)+"' AND revoked_at IS NULL"); n != 0 {
				t.Fatal("successor survived logout")
			}
			f.refused(t, f.first.RefreshToken)
			f.refused(t, next.RefreshToken)
		})
	}
}

func TestRefreshReuseAfterPasswordChange(t *testing.T) {
	// Whether the password change keeps this session or another one, no earlier
	// token can be reused afterwards.
	for _, tc := range []string{"keeps this session", "keeps another session"} {
		t.Run(tc, func(t *testing.T) {
			f := newRefreshFixture(t)
			next := f.refresh(t, f.first.RefreshToken)
			keep := next.RefreshToken
			if tc == "keeps another session" {
				keep = f.other.RefreshToken
			}
			if err := f.svc.ChangePassword(context.Background(), f.first.User.ID, refreshPassword, "another-long-pw", keep); err != nil {
				t.Fatal(err)
			}
			if n := f.count(t, "grace_nonce IS NOT NULL"); n != 0 {
				t.Fatalf("reuse still open on %d tokens", n)
			}
			if n := f.count(t, "revoked_at IS NULL"); n != 1 {
				t.Fatalf("live tokens = %d, want only the kept one", n)
			}
			// This token was rotated, and the password change closed its grace, so
			// the replay is reuse and ends the session that was kept.
			f.refused(t, f.first.RefreshToken)
			f.refused(t, keep)
			if n := f.count(t, "revoked_at IS NULL OR grace_nonce IS NOT NULL"); n != 0 {
				t.Fatalf("rotation reuse left sessions alive: %d", n)
			}
		})
	}
}

func TestPasswordChangeRevokedTokenDoesNotEndKeptSession(t *testing.T) {
	f := newRefreshFixture(t)
	ctx := context.Background()
	if err := f.svc.ChangePassword(ctx, f.first.User.ID, refreshPassword, "another-long-pw", f.first.RefreshToken); err != nil {
		t.Fatal(err)
	}
	// The other device's token was revoked by the change, not by rotation.
	f.refused(t, f.other.RefreshToken)
	if n := f.count(t, "revoked_at IS NULL"); n != 1 {
		t.Fatalf("live tokens after rejected refresh = %d, want the kept session", n)
	}
	kept := f.refresh(t, f.first.RefreshToken)
	if kept.User.ID != f.first.User.ID || kept.RefreshToken == "" {
		t.Fatalf("kept session = %+v", kept)
	}
	// Replaying the revoked token again still leaves that successor alone.
	f.refused(t, f.other.RefreshToken)
	f.refresh(t, kept.RefreshToken)
}

// changePasswordDuring changes the first session's password, sending keep as the
// refresh cookie. meanwhile runs after the request has started and before it
// commits: the breach check, part of the slow work, calls it.
func (f refreshFixture) changePasswordDuring(t *testing.T, keep string, meanwhile func()) {
	t.Helper()
	calls := 0
	hibp := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		calls++
		meanwhile()
	}))
	defer hibp.Close()
	f.svc.WithBreachChecker(NewBreachCheckerAt(hibp.URL))
	defer f.svc.WithBreachChecker(nil)
	if err := f.svc.ChangePassword(context.Background(), f.first.User.ID, refreshPassword, "another-long-pw", keep); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("breach check calls = %d, want 1", calls)
	}
}

func TestPasswordChangeKeepsASuccessorMadeMeanwhile(t *testing.T) {
	// The first answer was lost, and a retry refreshes while that request still runs.
	for _, rotations := range []int{1, 2} {
		t.Run(fmt.Sprintf("%d rotations", rotations), func(t *testing.T) {
			f := newRefreshFixture(t)
			latest := f.first.RefreshToken
			f.changePasswordDuring(t, f.first.RefreshToken, func() {
				for range rotations {
					sess, err := f.svc.Refresh(context.Background(), latest)
					if err != nil {
						t.Errorf("refresh meanwhile: %v", err)
						return
					}
					latest = sess.RefreshToken
				}
			})
			if n := f.count(t, "revoked_at IS NULL"); n != 1 {
				t.Fatalf("live tokens = %d, want only the successor", n)
			}
			if n := f.count(t, "grace_nonce IS NOT NULL"); n != 0 {
				t.Fatalf("reuse still open on %d tokens", n)
			}
			f.refresh(t, latest)
			f.refused(t, f.other.RefreshToken)
		})
	}
}

func TestPasswordChangeKeepsNothingAfterALogoutMeanwhile(t *testing.T) {
	f := newRefreshFixture(t)
	f.changePasswordDuring(t, f.first.RefreshToken, func() {
		if err := f.svc.Logout(context.Background(), f.first.RefreshToken); err != nil {
			t.Errorf("logout meanwhile: %v", err)
		}
	})
	if n := f.count(t, "revoked_at IS NULL"); n != 0 {
		t.Fatalf("live tokens = %d, want none", n)
	}
}

func TestPasswordChangeKeepsNothingForASpentToken(t *testing.T) {
	// Someone who stole the token and already rotated it must not stay signed in.
	f := newRefreshFixture(t)
	next := f.refresh(t, f.first.RefreshToken)
	f.changePasswordDuring(t, f.first.RefreshToken, func() {})
	if n := f.count(t, "revoked_at IS NULL OR grace_nonce IS NOT NULL"); n != 0 {
		t.Fatalf("usable tokens = %d, want none", n)
	}
	f.refused(t, next.RefreshToken)
}

func TestPasswordChangeKeepsNothingForAnotherUsersToken(t *testing.T) {
	f, stranger := newRefreshFixture(t), newRefreshFixture(t)
	f.changePasswordDuring(t, stranger.first.RefreshToken, func() {})
	if n := f.count(t, "revoked_at IS NULL"); n != 0 {
		t.Fatalf("live tokens = %d, want none", n)
	}
	stranger.refresh(t, stranger.first.RefreshToken)
	stranger.refresh(t, stranger.other.RefreshToken)
}

func TestPasswordChangeWithoutACookieRevokesEverything(t *testing.T) {
	f := newRefreshFixture(t)
	f.changePasswordDuring(t, "", func() {})
	if n := f.count(t, "revoked_at IS NULL"); n != 0 {
		t.Fatalf("live tokens = %d, want none", n)
	}
	f.refused(t, f.first.RefreshToken)
	f.refused(t, f.other.RefreshToken)
}

func TestRefreshPreMigrationRevocationDoesNotEndOtherSessions(t *testing.T) {
	// Migration 055 added replaced_by. A token revoked before that has the
	// column NULL whether rotation or a password change revoked it, so a
	// replay is rejected without taking the rest of the family with it.
	f := newRefreshFixture(t)
	next := f.refresh(t, f.first.RefreshToken)
	tag, err := f.svc.pool.Exec(context.Background(), `
		UPDATE refresh_tokens
		SET replaced_by = NULL, grace_nonce = NULL
		WHERE token_hash = $1 AND revoked_at IS NOT NULL`,
		auth.HashRefreshToken(f.first.RefreshToken))
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("strip successor: rows = %d, err = %v", tag.RowsAffected(), err)
	}
	f.refused(t, f.first.RefreshToken)
	f.refresh(t, next.RefreshToken)
	f.refresh(t, f.other.RefreshToken)
}

func TestRefreshReuseAfterRevocation(t *testing.T) {
	cases := map[string]string{
		// Revocations by other services all go through RevokeAllRefreshTokens
		// (password reset, suspension, deletion); these check the user state too,
		// in case a token were left live.
		"suspended": `UPDATE users SET suspended_at = now() WHERE id = $1`,
		"deleted":   `UPDATE users SET deleted_at = now() WHERE id = $1`,
		"expired":   `UPDATE refresh_tokens SET expires_at = now() - interval '1 second' WHERE user_id = $1 AND revoked_at IS NULL`,
	}
	for name, sql := range cases {
		t.Run(name, func(t *testing.T) {
			f := newRefreshFixture(t)
			f.refresh(t, f.first.RefreshToken)
			if _, err := f.svc.pool.Exec(context.Background(), sql, f.first.User.ID); err != nil {
				t.Fatal(err)
			}
			_, err := f.svc.Refresh(context.Background(), f.first.RefreshToken)
			if name == "suspended" {
				wantCode(t, err, CodeAccountSuspended)
				return
			}
			wantCode(t, err, "UNAUTHORIZED")
		})
	}
}

func TestRefreshReuseAfterPasswordReset(t *testing.T) {
	f := newResetFixture(t)
	ctx := context.Background()
	sess, err := f.svc.Login(ctx, f.email, "old-long-password")
	if err != nil {
		t.Fatal(err)
	}
	next, err := f.svc.Refresh(ctx, sess.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.ConfirmPasswordReset(ctx, f.request(t, f.email), "new-long-password"); err != nil {
		t.Fatal(err)
	}
	f.svc.mailWG.Wait()
	_, err = f.svc.Refresh(ctx, sess.RefreshToken)
	wantCode(t, err, "UNAUTHORIZED")
	_, err = f.svc.Refresh(ctx, next.RefreshToken)
	wantCode(t, err, "UNAUTHORIZED")
}

func TestRefreshReuseAfterAdminSuspensionAndReinstatement(t *testing.T) {
	f := newPortalFixture(t)
	ctx := context.Background()
	sess, err := f.auth.Login(ctx, f.email, "a-long-password")
	if err != nil {
		t.Fatal(err)
	}
	next, err := f.auth.Refresh(ctx, sess.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.admin.Suspend(ctx, f.adminID, f.userID, "Testing"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.admin.Reinstate(ctx, f.adminID, f.userID); err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{sess.RefreshToken, next.RefreshToken} {
		_, err = f.auth.Refresh(ctx, token)
		wantCode(t, err, "UNAUTHORIZED")
	}
}

func TestRefreshReuseAfterDeletionRequest(t *testing.T) {
	acc, authSvc := newTestAccount(t)
	ctx := context.Background()
	sess, err := authSvc.Signup(ctx, "refresh-del-"+uuid.NewString()+"@example.com", refreshPassword, "Dee Leted")
	if err != nil {
		t.Fatal(err)
	}
	next, err := authSvc.Refresh(ctx, sess.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := acc.RequestDeletion(ctx, sess.User.ID, refreshPassword, "DELETE"); err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{sess.RefreshToken, next.RefreshToken} {
		_, err = authSvc.Refresh(ctx, token)
		wantCode(t, err, "UNAUTHORIZED")
	}
}

// A rotation racing a revocation must not leave its successor alive.
func TestRefreshRacingRevocation(t *testing.T) {
	f := newRefreshFixture(t)
	ctx := context.Background()
	for i := range 15 {
		sess, err := f.svc.Login(ctx, f.email, refreshPassword)
		if err != nil {
			t.Fatal(err)
		}
		logoutOnly := i%2 == 0
		var wg sync.WaitGroup
		var next Session
		var refreshErr, revokeErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			next, refreshErr = f.svc.Refresh(ctx, sess.RefreshToken)
		}()
		go func() {
			defer wg.Done()
			if logoutOnly {
				revokeErr = f.svc.Logout(ctx, sess.RefreshToken)
				return
			}
			revokeErr = f.svc.ChangePassword(ctx, sess.User.ID, refreshPassword, "another-long-pw", "")
			if revokeErr == nil {
				revokeErr = f.svc.ChangePassword(ctx, sess.User.ID, "another-long-pw", refreshPassword, "")
			}
		}()
		wg.Wait()
		if revokeErr != nil {
			t.Fatal(revokeErr)
		}
		if refreshErr == nil {
			f.refused(t, next.RefreshToken)
		} else {
			wantCode(t, refreshErr, "UNAUTHORIZED")
		}
		f.refused(t, sess.RefreshToken)
	}
}
