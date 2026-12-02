package service

import (
	"context"
	"log/slog"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/mailer"
	"github.com/productexit/productexit/server/internal/mailer/mailertest"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// grantCatalogItem creates a throwaway catalog entry with the metadata given
// and grants it to the user. It returns the entitlement id.
func grantCatalogItem(t *testing.T, pool *pgxpool.Pool, user uuid.UUID, metadata string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	key := "team_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	exec(t, pool, `INSERT INTO billing_products (key, name, kind, amount_cents, interval, metadata)
		VALUES ($1, 'Team test', 'subscription', 4900, 'month', $2::jsonb)`, key, metadata)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM entitlements WHERE product_key = $1`, key)
		_, _ = pool.Exec(ctx, `DELETE FROM billing_products WHERE key = $1`, key)
	})
	id, err := repos.InsertEntitlement(ctx, pool, models.Entitlement{
		UserID: user, ProductKey: key, SubjectType: models.SubjectUser, SubjectID: user,
		StartsAt: time.Now().Add(-time.Minute), Source: models.EntitlementAdmin,
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestTeamSeats(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	smtp := mailertest.Start(t)
	m := mailer.New(mapSettings{"SMTP_HOST": smtp.Host, "SMTP_PORT": smtp.Port, "EMAIL_FROM": "no-reply@productexit.test"})
	teams := NewTeamService(pool, slog.New(slog.DiscardHandler), m, "https://productexit.test")
	ents := NewEntitlementService(pool)

	owner, alice, bob, stranger := newUser(t, pool, "Owner"), newUser(t, pool, "Alice"), newUser(t, pool, "Bob"), newUser(t, pool, "Stranger")
	cleanupUsers(t, pool, owner, alice, bob, stranger)
	emailOf := func(u uuid.UUID) string {
		var e string
		if err := pool.QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, u).Scan(&e); err != nil {
			t.Fatal(err)
		}
		return e
	}
	pro := func(u uuid.UUID) bool {
		t.Helper()
		ok, err := isMember(ctx, pool, &u)
		if err != nil {
			t.Fatal(err)
		}
		has, err := ents.Has(ctx, u, models.BuyerPro, UserSubject())
		if err != nil || has != ok {
			t.Fatalf("Has and isMember disagree: %v %v %v", has, ok, err)
		}
		return ok
	}
	sent := 0
	tokenFor := func() string {
		t.Helper()
		teams.mailWG.Wait()
		msgs := smtp.Messages()
		if len(msgs) != sent+1 {
			t.Fatalf("want %d emails, got %d", sent+1, len(msgs))
		}
		sent++
		body := strings.ReplaceAll(strings.ReplaceAll(msgs[len(msgs)-1], "=\r\n", ""), "=3D", "=")
		match := regexp.MustCompile(`team/join\?token=([A-Za-z0-9_%\-]+)`).FindStringSubmatch(body)
		if match == nil {
			t.Fatalf("no link in %q", body)
		}
		tok, _ := url.QueryUnescape(match[1])
		return tok
	}

	// Seats come with the owner's own Pro membership.
	_, err := teams.Invite(ctx, owner, emailOf(alice))
	wantCode(t, err, "MEMBERSHIP_REQUIRED")
	plan := grantCatalogItem(t, pool, owner, `{"subject":"user","grants":"buyer_pro","seats":2}`)
	state, err := teams.State(ctx, owner)
	if err != nil || state.Seats != 2 || state.Used != 1 || !state.ProActive {
		t.Fatalf("state = %+v %v", state, err)
	}

	// Invite Alice; the open invitation takes the only free seat.
	if _, err := teams.Invite(ctx, owner, strings.ToUpper(emailOf(alice))); err != nil {
		t.Fatal(err)
	}
	aliceToken := tokenFor()
	var stored string
	if err := pool.QueryRow(ctx, `SELECT token_hash FROM buyer_team_invites WHERE email = $1`, emailOf(alice)).Scan(&stored); err != nil || stored == aliceToken || strings.Contains(stored, aliceToken) {
		t.Fatalf("only a hash is stored: %v", err)
	}
	_, err = teams.Invite(ctx, owner, emailOf(bob))
	wantCode(t, err, CodeTeamFull)

	// Only the invited, verified address can accept, and only once.
	_, err = teams.Accept(ctx, bob, aliceToken)
	wantCode(t, err, CodeTeamInviteEmail)
	exec(t, pool, `UPDATE users SET email_verified_at = NULL WHERE id = $1`, alice)
	_, err = teams.Accept(ctx, alice, aliceToken)
	wantCode(t, err, "EMAIL_NOT_VERIFIED")
	exec(t, pool, `UPDATE users SET email_verified_at = now() WHERE id = $1`, alice)
	if pro(alice) {
		t.Fatal("not a member before accepting")
	}
	got, err := teams.Accept(ctx, alice, aliceToken)
	if err != nil || got.Role != models.TeamRoleMember || !got.Active || got.OwnerName != "Owner" || got.Seats != 0 {
		t.Fatalf("accept = %+v %v", got, err)
	}
	_, err = teams.Accept(ctx, alice, aliceToken)
	wantCode(t, err, CodeTeamInviteInvalid)
	if !pro(alice) {
		t.Fatal("a team member has Pro")
	}
	var joined int
	_ = pool.QueryRow(ctx, `SELECT count(*)::int FROM email_outbox WHERE user_id = $1 AND template_key = $2`, owner, emailtpl.TeamMemberJoined).Scan(&joined)
	if joined != 1 {
		t.Fatalf("owner hears about the join: %d", joined)
	}
	// The member never sees the owner's billing.
	if own, err := repos.ListEntitlements(ctx, pool, alice, true); err != nil || len(own) != 0 {
		t.Fatalf("member billing = %v %v", own, err)
	}

	// A seat add-on makes room for Bob; an expired link doesn't work.
	addOn := grantCatalogItem(t, pool, owner, `{"subject":"user","grants":"buyer_pro_seat","seats":1}`)
	if _, err := teams.Invite(ctx, owner, emailOf(bob)); err != nil {
		t.Fatal(err)
	}
	bobToken := tokenFor()
	exec(t, pool, `UPDATE buyer_team_invites SET expires_at = now() - interval '1 second' WHERE email = $1`, emailOf(bob))
	_, err = teams.Accept(ctx, bob, bobToken)
	wantCode(t, err, CodeTeamInviteInvalid)
	if _, err := teams.Invite(ctx, owner, emailOf(bob)); err != nil {
		t.Fatal(err)
	}
	if _, err := teams.Accept(ctx, bob, tokenFor()); err != nil {
		t.Fatal(err)
	}
	if !pro(bob) {
		t.Fatal("bob has Pro through the add-on seat")
	}

	// Losing the add-on uncovers the latest to join.
	if _, err := ents.Revoke(ctx, owner, addOn); err != nil {
		t.Fatal(err)
	}
	if !pro(alice) || pro(bob) {
		t.Fatalf("alice keeps her seat, bob loses his: %v %v", pro(alice), pro(bob))
	}
	state, _ = teams.State(ctx, owner)
	if state.Role != models.TeamRoleOwner || len(state.Members) != 2 || !state.Members[0].Active || state.Members[1].Active {
		t.Fatalf("owner view = %+v", state)
	}

	// Bob leaves; the owner removes Alice. Access stops at once.
	if err := teams.Leave(ctx, bob); err != nil {
		t.Fatal(err)
	}
	if err := teams.RemoveMember(ctx, owner, alice); err != nil {
		t.Fatal(err)
	}
	if pro(alice) {
		t.Fatal("a removed member loses Pro")
	}
	wantCode(t, teams.RemoveMember(ctx, stranger, alice), "NOT_FOUND")

	// The owner's grace period still covers members; a lapse ends it for all.
	if _, err := teams.Invite(ctx, owner, emailOf(alice)); err != nil {
		t.Fatal(err)
	}
	if _, err := teams.Accept(ctx, alice, tokenFor()); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `UPDATE entitlements SET ends_at = now() - interval '1 hour', grace_until = now() + interval '1 day' WHERE id = $1`, plan)
	if !pro(alice) {
		t.Fatal("covered during the owner's grace period")
	}
	exec(t, pool, `INSERT INTO saved_searches (user_id, name) VALUES ($1, 'All')`, alice)
	aliceSearchIsMember := func() bool {
		t.Helper()
		rows, err := repos.AlertingSearches(ctx, pool, 3, models.BuyerPro)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			if r.UserID == alice {
				return r.Member
			}
		}
		t.Fatal("alice's search is missing")
		return false
	}
	if !aliceSearchIsMember() {
		t.Fatal("a covered member's searches run as a member's")
	}
	exec(t, pool, `UPDATE entitlements SET grace_until = now() - interval '1 minute' WHERE id = $1`, plan)
	if pro(alice) || pro(owner) {
		t.Fatal("the owner's lapse ends the team's access")
	}
	// Free limits apply again to the lapsed member's saved searches.
	if aliceSearchIsMember() {
		t.Fatal("a lapsed member's searches are not member searches")
	}

	// Revoking an invitation spends its link.
	exec(t, pool, `UPDATE entitlements SET grace_until = NULL, ends_at = NULL WHERE id = $1`, plan)
	if err := teams.Leave(ctx, alice); err != nil {
		t.Fatal(err)
	}
	inv, err := teams.Invite(ctx, owner, emailOf(stranger))
	if err != nil {
		t.Fatal(err)
	}
	strangerToken := tokenFor()
	if err := teams.RevokeInvite(ctx, owner, inv.ID); err != nil {
		t.Fatal(err)
	}
	_, err = teams.Accept(ctx, stranger, strangerToken)
	wantCode(t, err, CodeTeamInviteInvalid)
}
