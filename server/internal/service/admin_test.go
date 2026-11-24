package service

import (
	"context"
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
