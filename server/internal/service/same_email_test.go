package service

import (
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/auth"
)

// ſ (U+017F) folds to s but isn't one: it makes another mailbox.

func TestVerifyEmailLinkForALookalikeAddress(t *testing.T) {
	f := newVerifyFixture(t)
	token := f.lastToken(t, 0)
	address := "user-" + uuid.NewString() + "@example.com"
	exec(t, f.svc.pool, `UPDATE users SET email = $2 WHERE id = $1`, f.id, address)
	exec(t, f.svc.pool, `UPDATE email_verification_tokens SET email = $2 WHERE user_id = $1`, f.id, strings.Replace(address, "s", "\u017f", 1))
	wantCode(t, f.svc.VerifyEmail(context.Background(), f.id, token), CodeVerifyTokenInvalid)
	if f.verified(t) {
		t.Fatal("a link to another address confirmed this one")
	}
}

func TestTeamInviteForALookalikeAddress(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	teams := NewTeamService(pool, slog.New(slog.DiscardHandler), nil, "https://productexit.test")
	owner, guest := newUser(t, pool, "Owner"), newUser(t, pool, "Guest")
	cleanupUsers(t, pool, owner, guest)
	address := "user-" + uuid.NewString() + "@example.com"
	exec(t, pool, `UPDATE users SET email = $2 WHERE id = $1`, guest, address)
	token := uuid.NewString()
	exec(t, pool, `WITH team AS (INSERT INTO buyer_teams (owner_id) VALUES ($1) RETURNING id)
		INSERT INTO buyer_team_invites (team_id, email, token_hash, invited_by, expires_at)
		SELECT id, $2, $3, $1, now() + interval '1 day' FROM team`, owner, strings.Replace(address, "s", "\u017f", 1), auth.HashRefreshToken(token))
	_, err := teams.Accept(ctx, guest, token)
	wantCode(t, err, CodeTeamInviteEmail)
}
