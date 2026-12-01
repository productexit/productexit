package service

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

func TestAdminRoles(t *testing.T) {
	authSvc := newTestAuthService(t)
	adminSvc := NewAdminService(authSvc.pool)
	ctx := context.Background()

	adminSess, err := authSvc.Signup(ctx, "admin-"+uuid.NewString()+"@example.com", "a-long-password", "Ada Admin")
	if err != nil {
		t.Fatalf("signup admin: %v", err)
	}
	userSess, err := authSvc.Signup(ctx, "member-"+uuid.NewString()+"@example.com", "a-long-password", "Mia Member")
	if err != nil {
		t.Fatalf("signup member: %v", err)
	}
	t.Cleanup(func() {
		_, _ = authSvc.pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []uuid.UUID{adminSess.User.ID, userSess.User.ID})
	})

	_, err = adminSvc.ListUsers(ctx, userSess.User.ID, "", 0, 0)
	wantCode(t, err, "FORBIDDEN")
	_, err = adminSvc.SetRole(ctx, userSess.User.ID, adminSess.User.ID, models.RoleAdmin)
	wantCode(t, err, "FORBIDDEN")

	if _, err := authSvc.pool.Exec(ctx, `UPDATE users SET platform_role = 'admin' WHERE id = $1`, adminSess.User.ID); err != nil {
		t.Fatal(err)
	}

	page, err := adminSvc.ListUsers(ctx, adminSess.User.ID, "Mia Member", 0, 0)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if page.Total != 1 || len(page.Users) != 1 || page.Users[0].ID != userSess.User.ID {
		t.Fatalf("list = %+v", page)
	}
	if page.Users[0].PlatformRole != models.RoleUser {
		t.Fatalf("new account role = %s", page.Users[0].PlatformRole)
	}

	verifyEmails(t, authSvc, userSess.User.ID)

	if _, err := authSvc.pool.Exec(ctx, `UPDATE users SET display_name = 'Mia 100%' WHERE id = $1`, userSess.User.ID); err != nil {
		t.Fatal(err)
	}
	// A percent sign in the search is literal, so this matches Mia and nobody else.
	page, err = adminSvc.ListUsers(ctx, adminSess.User.ID, "%", 10, 0)
	if err != nil {
		t.Fatalf("list percent: %v", err)
	}
	if page.Total != 1 || page.Users[0].ID != userSess.User.ID {
		t.Fatalf("percent search = %+v, want only Mia", page)
	}

	updated, err := adminSvc.SetRole(ctx, adminSess.User.ID, userSess.User.ID, models.RoleSupport)
	if err != nil {
		t.Fatalf("grant support: %v", err)
	}
	if updated.PlatformRole != models.RoleSupport {
		t.Fatalf("role = %s", updated.PlatformRole)
	}
	_, err = adminSvc.SetRole(ctx, adminSess.User.ID, userSess.User.ID, "owner")
	wantCode(t, err, "VALIDATION_FAILED")
	_, err = adminSvc.SetRole(ctx, adminSess.User.ID, uuid.New(), models.RoleUser)
	wantCode(t, err, "NOT_FOUND")

	// The dev database may already have an admin. Set them aside so this
	// account is the only one, then put them back.
	withoutOtherAdmins(t, authSvc, adminSess.User.ID)
	_, err = adminSvc.SetRole(ctx, adminSess.User.ID, adminSess.User.ID, models.RoleUser)
	wantCode(t, err, "CONFLICT")

	if _, err := adminSvc.SetRole(ctx, adminSess.User.ID, userSess.User.ID, models.RoleAdmin); err != nil {
		t.Fatalf("grant second admin: %v", err)
	}
	demoted, err := adminSvc.SetRole(ctx, userSess.User.ID, adminSess.User.ID, models.RoleUser)
	if err != nil {
		t.Fatalf("demote: %v", err)
	}
	if demoted.PlatformRole != models.RoleUser {
		t.Fatalf("demoted role = %s", demoted.PlatformRole)
	}

	var audits int
	if err := authSvc.pool.QueryRow(ctx, `
		SELECT count(*) FROM audit_log WHERE action = 'user.role_changed' AND entity_id = $1`,
		userSess.User.ID.String()).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if audits < 2 {
		t.Fatalf("audit rows = %d, want at least 2", audits)
	}
}

func TestEnsureFirstAdmin(t *testing.T) {
	authSvc := newTestAuthService(t)
	adminSvc := NewAdminService(authSvc.pool)
	ctx := context.Background()

	first, err := authSvc.Signup(ctx, "first-"+uuid.NewString()+"@example.com", "a-long-password", "First")
	if err != nil {
		t.Fatal(err)
	}
	second, err := authSvc.Signup(ctx, "second-"+uuid.NewString()+"@example.com", "a-long-password", "Second")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = authSvc.pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []uuid.UUID{first.User.ID, second.User.ID})
	})
	withoutOtherAdmins(t, authSvc, uuid.Nil)
	verifyEmails(t, authSvc, first.User.ID, second.User.ID)

	promoted, err := adminSvc.EnsureFirstAdmin(ctx, "nobody-"+uuid.NewString()+"@example.com")
	if err != nil || promoted {
		t.Fatalf("missing account: promoted=%v err=%v", promoted, err)
	}

	promoted, err = adminSvc.EnsureFirstAdmin(ctx, first.User.Email)
	if err != nil || !promoted {
		t.Fatalf("promote: promoted=%v err=%v", promoted, err)
	}
	got, err := repos.GetUserByID(ctx, authSvc.pool, first.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.PlatformRole != models.RoleAdmin {
		t.Fatalf("role = %s", got.PlatformRole)
	}

	promoted, err = adminSvc.EnsureFirstAdmin(ctx, second.User.Email)
	if err != nil || promoted {
		t.Fatalf("second promote: promoted=%v err=%v", promoted, err)
	}
	got, err = repos.GetUserByID(ctx, authSvc.pool, second.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.PlatformRole != models.RoleUser {
		t.Fatalf("second role = %s, want user", got.PlatformRole)
	}
}

func TestGrantAdmin(t *testing.T) {
	authSvc := newTestAuthService(t)
	adminSvc := NewAdminService(authSvc.pool)
	ctx := context.Background()

	holder, err := authSvc.Signup(ctx, "holder-"+uuid.NewString()+"@example.com", "a-long-password", "Holder")
	if err != nil {
		t.Fatal(err)
	}
	member, err := authSvc.Signup(ctx, "grant-"+uuid.NewString()+"@example.com", "a-long-password", "Grant Me")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = authSvc.pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []uuid.UUID{holder.User.ID, member.User.ID})
	})
	if _, err := authSvc.pool.Exec(ctx, `UPDATE users SET platform_role = 'admin' WHERE id = $1`, holder.User.ID); err != nil {
		t.Fatal(err)
	}

	verifyEmails(t, authSvc, member.User.ID)

	result, err := adminSvc.GrantAdmin(ctx, "")
	if err != nil || result != AdminGrantSkipped {
		t.Fatalf("empty: result=%s err=%v", result, err)
	}
	result, err = adminSvc.GrantAdmin(ctx, "missing-"+uuid.NewString()+"@example.com")
	if err != nil || result != AdminGrantMissing {
		t.Fatalf("missing: result=%s err=%v", result, err)
	}
	result, err = adminSvc.GrantAdmin(ctx, member.User.Email)
	if err != nil || result != AdminGrantPromoted {
		t.Fatalf("promote: result=%s err=%v", result, err)
	}
	got, err := repos.GetUserByID(ctx, authSvc.pool, member.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.PlatformRole != models.RoleAdmin {
		t.Fatalf("role = %s", got.PlatformRole)
	}
	still, err := repos.GetUserByID(ctx, authSvc.pool, holder.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	if still.PlatformRole != models.RoleAdmin {
		t.Fatalf("existing admin role = %s", still.PlatformRole)
	}
	result, err = adminSvc.GrantAdmin(ctx, member.User.Email)
	if err != nil || result != AdminGrantUnchanged {
		t.Fatalf("again: result=%s err=%v", result, err)
	}
}

func TestEnvAdminNeedsAnEligibleAccount(t *testing.T) {
	authSvc := newTestAuthService(t)
	adminSvc := NewAdminService(authSvc.pool)
	ctx := context.Background()
	withoutOtherAdmins(t, authSvc, uuid.Nil)

	// Each case starts from a confirmed account and then breaks one condition,
	// except the first, which is what anyone gets by signing up with an address.
	cases := []struct {
		name, breakSQL string
	}{
		{"unverified", `UPDATE users SET email_verified_at = NULL WHERE id = $1`},
		{"suspended", `UPDATE users SET suspended_at = now(), suspension_reason = 'spam' WHERE id = $1`},
		{"anonymised", `UPDATE users SET deleted_at = now() WHERE id = $1`},
		{"pending deletion", `UPDATE users SET deletion_scheduled_for = now() + interval '14 days' WHERE id = $1`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sess, err := authSvc.Signup(ctx, "claim-"+uuid.NewString()+"@example.com", "a-long-password", "Claimant")
			if err != nil {
				t.Fatal(err)
			}
			id, email := sess.User.ID, sess.User.Email
			t.Cleanup(func() { _, _ = authSvc.pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, id) })
			verifyEmails(t, authSvc, id)
			exec(t, authSvc.pool, tc.breakSQL, id)

			promoted, err := adminSvc.EnsureFirstAdmin(ctx, email)
			if err != nil || promoted {
				t.Fatalf("bootstrap: promoted=%v err=%v", promoted, err)
			}
			result, err := adminSvc.GrantAdmin(ctx, email)
			if err != nil || result != AdminGrantIneligible {
				t.Fatalf("grant: result=%s err=%v", result, err)
			}
			got, err := repos.GetUserByID(ctx, authSvc.pool, id)
			if err != nil {
				t.Fatal(err)
			}
			if got.PlatformRole != models.RoleUser {
				t.Fatalf("role = %s, want user", got.PlatformRole)
			}
			var audits int
			if err := authSvc.pool.QueryRow(ctx, `
				SELECT count(*) FROM audit_log WHERE action = 'user.role_changed' AND entity_id = $1`,
				id.String()).Scan(&audits); err != nil {
				t.Fatal(err)
			}
			if audits != 0 {
				t.Fatalf("audit rows = %d, want none", audits)
			}
		})
	}
}

func TestEnsureFirstAdminIgnoresAnonymisedAdmin(t *testing.T) {
	authSvc := newTestAuthService(t)
	adminSvc := NewAdminService(authSvc.pool)
	ctx := context.Background()

	gone, err := authSvc.Signup(ctx, "gone-"+uuid.NewString()+"@example.com", "a-long-password", "Gone")
	if err != nil {
		t.Fatal(err)
	}
	next, err := authSvc.Signup(ctx, "next-"+uuid.NewString()+"@example.com", "a-long-password", "Next")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = authSvc.pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []uuid.UUID{gone.User.ID, next.User.ID})
	})
	withoutOtherAdmins(t, authSvc, uuid.Nil)
	exec(t, authSvc.pool, `UPDATE users SET platform_role = 'admin', deleted_at = now() WHERE id = $1`, gone.User.ID)
	verifyEmails(t, authSvc, next.User.ID)

	promoted, err := adminSvc.EnsureFirstAdmin(ctx, next.User.Email)
	if err != nil || !promoted {
		t.Fatalf("promoted=%v err=%v", promoted, err)
	}
}

func TestSetRoleStaffNeedsEligibleAccount(t *testing.T) {
	authSvc := newTestAuthService(t)
	adminSvc := NewAdminService(authSvc.pool)
	ctx := context.Background()

	adminSess, err := authSvc.Signup(ctx, "staff-admin-"+uuid.NewString()+"@example.com", "a-long-password", "Staff Admin")
	if err != nil {
		t.Fatal(err)
	}
	member, err := authSvc.Signup(ctx, "staff-member-"+uuid.NewString()+"@example.com", "a-long-password", "Staff Member")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = authSvc.pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []uuid.UUID{adminSess.User.ID, member.User.ID})
	})
	exec(t, authSvc.pool, `UPDATE users SET platform_role = 'admin' WHERE id = $1`, adminSess.User.ID)
	verifyEmails(t, authSvc, adminSess.User.ID)

	restore := func() {
		t.Helper()
		exec(t, authSvc.pool, `UPDATE users SET
			platform_role = 'user',
			email_verified_at = now(),
			suspended_at = NULL,
			suspension_reason = '',
			deletion_scheduled_for = NULL,
			deleted_at = NULL
			WHERE id = $1`, member.User.ID)
	}
	cases := []struct {
		name, sql, mention string
	}{
		{"unverified", `UPDATE users SET email_verified_at = NULL WHERE id = $1`, "not confirmed"},
		{"suspended", `UPDATE users SET suspended_at = now(), suspension_reason = 'spam' WHERE id = $1`, "suspended"},
		{"pending deletion", `UPDATE users SET deletion_scheduled_for = now() + interval '14 days' WHERE id = $1`, "scheduled for deletion"},
		{"deleted", `UPDATE users SET deleted_at = now() WHERE id = $1`, "was deleted"},
	}
	for _, role := range []string{models.RoleSupport, models.RoleAdmin} {
		for _, tc := range cases {
			t.Run(role+" "+tc.name, func(t *testing.T) {
				restore()
				exec(t, authSvc.pool, tc.sql, member.User.ID)
				_, err := adminSvc.SetRole(ctx, adminSess.User.ID, member.User.ID, role)
				wantCode(t, err, "VALIDATION_FAILED")
				if !strings.Contains(err.Error(), tc.mention) {
					t.Fatalf("err = %v, want it to mention %q", err, tc.mention)
				}
				got, err := repos.GetUserByID(ctx, authSvc.pool, member.User.ID)
				if err != nil {
					t.Fatal(err)
				}
				if got.PlatformRole != models.RoleUser {
					t.Fatalf("role = %s, want user", got.PlatformRole)
				}
			})
		}
	}

	restore()
	if _, err := adminSvc.SetRole(ctx, adminSess.User.ID, member.User.ID, models.RoleSupport); err != nil {
		t.Fatal(err)
	}
	exec(t, authSvc.pool, `UPDATE users SET email_verified_at = NULL WHERE id = $1`, member.User.ID)
	demoted, err := adminSvc.SetRole(ctx, adminSess.User.ID, member.User.ID, models.RoleUser)
	if err != nil {
		t.Fatalf("demote unverified: %v", err)
	}
	if demoted.PlatformRole != models.RoleUser {
		t.Fatalf("demoted role = %s", demoted.PlatformRole)
	}

	verifyEmails(t, authSvc, member.User.ID)
	if _, err := adminSvc.SetRole(ctx, adminSess.User.ID, member.User.ID, models.RoleSupport); err != nil {
		t.Fatal(err)
	}
	exec(t, authSvc.pool, `UPDATE users SET suspended_at = now(), suspension_reason = 'spam' WHERE id = $1`, member.User.ID)
	demoted, err = adminSvc.SetRole(ctx, adminSess.User.ID, member.User.ID, models.RoleUser)
	if err != nil {
		t.Fatalf("demote suspended: %v", err)
	}
	if demoted.PlatformRole != models.RoleUser {
		t.Fatalf("demoted role = %s", demoted.PlatformRole)
	}
	_, err = adminSvc.SetRole(ctx, adminSess.User.ID, member.User.ID, models.RoleAdmin)
	wantCode(t, err, "VALIDATION_FAILED")
}

func TestAnonymisedAdminDoesNotCount(t *testing.T) {
	authSvc := newTestAuthService(t)
	adminSvc := NewAdminService(authSvc.pool)
	ctx := context.Background()

	keeper, err := authSvc.Signup(ctx, "count-keep-"+uuid.NewString()+"@example.com", "a-long-password", "Keeper")
	if err != nil {
		t.Fatal(err)
	}
	other, err := authSvc.Signup(ctx, "count-other-"+uuid.NewString()+"@example.com", "a-long-password", "Other")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = authSvc.pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []uuid.UUID{keeper.User.ID, other.User.ID})
	})
	withoutOtherAdmins(t, authSvc, uuid.Nil)
	verifyEmails(t, authSvc, keeper.User.ID, other.User.ID)
	exec(t, authSvc.pool, `UPDATE users SET platform_role = 'admin' WHERE id = ANY($1)`, []uuid.UUID{keeper.User.ID, other.User.ID})

	before, err := repos.CountAdmins(ctx, authSvc.pool)
	if err != nil {
		t.Fatal(err)
	}
	if before != 2 {
		t.Fatalf("admins before = %d, want 2", before)
	}

	placeholder := "deleted+" + other.User.ID.String() + "@productexit.invalid"
	if err := repos.AnonymiseUser(ctx, authSvc.pool, other.User.ID, placeholder); err != nil {
		t.Fatal(err)
	}
	got, err := repos.GetUserByID(ctx, authSvc.pool, other.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.PlatformRole != models.RoleUser || got.DeletedAt == nil {
		t.Fatalf("anonymised account = role %s deleted %v", got.PlatformRole, got.DeletedAt)
	}
	after, err := repos.CountAdmins(ctx, authSvc.pool)
	if err != nil {
		t.Fatal(err)
	}
	if after != 1 {
		t.Fatalf("admins after anonymise = %d, want 1", after)
	}
	_, err = adminSvc.SetRole(ctx, keeper.User.ID, keeper.User.ID, models.RoleUser)
	wantCode(t, err, "CONFLICT")

	// Rows anonymised before the role was cleared still must not count.
	exec(t, authSvc.pool, `UPDATE users SET platform_role = 'admin' WHERE id = $1`, other.User.ID)
	still, err := repos.CountAdmins(ctx, authSvc.pool)
	if err != nil {
		t.Fatal(err)
	}
	if still != 1 {
		t.Fatalf("admins with a deleted admin row = %d, want 1", still)
	}
	_, err = adminSvc.SetRole(ctx, keeper.User.ID, keeper.User.ID, models.RoleUser)
	wantCode(t, err, "CONFLICT")
}

func TestProfileUpdateClearsVerificationForNewAddress(t *testing.T) {
	authSvc := newTestAuthService(t)
	ctx := context.Background()
	sess, err := authSvc.Signup(ctx, "mover-"+uuid.NewString()+"@example.com", "a-long-password", "Mover")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = authSvc.pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, sess.User.ID) })
	verifyEmails(t, authSvc, sess.User.ID)
	profiles := NewProfileService(authSvc.pool, nil, ProfileOptions{})

	same, err := profiles.Update(ctx, sess.User.ID, "Mo", "Ver", strings.ToUpper(sess.User.Email), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if same.EmailVerifiedAt == nil {
		t.Fatal("same address lost its confirmation")
	}
	// As if the address changed between ChangeEmail and the profile write.
	moved, err := profiles.Update(ctx, sess.User.ID, "Mo", "Ver", "other-"+uuid.NewString()+"@example.com", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if moved.EmailVerifiedAt != nil {
		t.Fatal("new address kept the old confirmation")
	}
}

func verifyEmails(t *testing.T, authSvc *AuthService, ids ...uuid.UUID) {
	t.Helper()
	for _, id := range ids {
		if err := repos.MarkEmailVerified(context.Background(), authSvc.pool, id); err != nil {
			t.Fatal(err)
		}
	}
}

// withoutOtherAdmins demotes every admin except keep (uuid.Nil demotes all)
// and restores them when the test ends.
func withoutOtherAdmins(t *testing.T, authSvc *AuthService, keep uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	rows, err := authSvc.pool.Query(ctx, `SELECT id FROM users WHERE platform_role = 'admin' AND id <> $1`, keep)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(ids) == 0 {
		return
	}
	if _, err := authSvc.pool.Exec(ctx, `UPDATE users SET platform_role = 'user' WHERE id = ANY($1)`, ids); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = authSvc.pool.Exec(context.Background(), `UPDATE users SET platform_role = 'admin' WHERE id = ANY($1)`, ids)
	})
}
