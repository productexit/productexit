package service

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/integrations"
	"github.com/productexit/productexit/server/internal/mailer"
	"github.com/productexit/productexit/server/internal/mailer/mailertest"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

type portalFixture struct {
	auth    *AuthService
	admin   *AdminService
	smtp    *mailertest.Server
	adminID uuid.UUID
	userID  uuid.UUID
	email   string
}

func newPortalFixture(t *testing.T) portalFixture {
	t.Helper()
	authSvc := newTestAuthService(t)
	ctx := context.Background()
	store, err := integrations.NewStore(authSvc.pool, "0123456789abcdef0123456789abcdef", false)
	if err != nil {
		t.Fatal(err)
	}
	smtp := mailertest.Start(t)
	t.Setenv("SMTP_HOST", smtp.Host)
	t.Setenv("SMTP_PORT", smtp.Port)
	t.Setenv("EMAIL_FROM", "Product Exit <no-reply@example.com>")
	adminSvc := NewAdminService(authSvc.pool).WithIntegrations(store, true).WithMailer(mailer.New(store))

	a, err := authSvc.Signup(ctx, "admin-"+uuid.NewString()+"@example.com", "a-long-password", "Ada Admin")
	if err != nil {
		t.Fatal(err)
	}
	email := "member-" + uuid.NewString() + "@example.com"
	u, err := authSvc.Signup(ctx, email, "a-long-password", "Mia Member")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = authSvc.pool.Exec(ctx, `DELETE FROM audit_log WHERE entity_id = ANY($1)`, []string{u.User.ID.String(), a.User.ID.String()})
		_, _ = authSvc.pool.Exec(ctx, `DELETE FROM integration_settings WHERE key LIKE 'CHECKR_%' OR key LIKE 'ESCROW_%'`)
		_, _ = authSvc.pool.Exec(ctx, `DELETE FROM email_templates`)
		_, _ = authSvc.pool.Exec(ctx, `DELETE FROM users WHERE id = ANY($1)`, []uuid.UUID{a.User.ID, u.User.ID})
	})
	if _, err := authSvc.pool.Exec(ctx, `UPDATE users SET platform_role = 'admin' WHERE id = $1`, a.User.ID); err != nil {
		t.Fatal(err)
	}
	return portalFixture{auth: authSvc, admin: adminSvc, smtp: smtp, adminID: a.User.ID, userID: u.User.ID, email: email}
}

func TestSuspendBlocksAccessAndEmailsReason(t *testing.T) {
	f := newPortalFixture(t)
	ctx := context.Background()

	// A live session exists before the suspension.
	sess, err := f.auth.Login(ctx, f.email, "a-long-password")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.auth.EnsureActive(ctx, f.userID); err != nil {
		t.Fatalf("active account: %v", err)
	}

	_, err = f.admin.Suspend(ctx, f.adminID, f.userID, "  ")
	wantCode(t, err, "VALIDATION_FAILED")
	_, err = f.admin.Suspend(ctx, f.userID, f.userID, "nope")
	wantCode(t, err, "FORBIDDEN")
	_, err = f.admin.Suspend(ctx, f.adminID, f.adminID, "self")
	wantCode(t, err, "VALIDATION_FAILED")

	res, err := f.admin.Suspend(ctx, f.adminID, f.userID, "Misleading revenue figures.")
	if err != nil {
		t.Fatalf("suspend: %v", err)
	}
	if res.User.SuspendedAt == nil || !res.EmailSent || res.EmailError != "" {
		t.Fatalf("result = %+v", res)
	}
	msgs := f.smtp.Messages()
	if len(msgs) != 1 || !strings.Contains(msgs[0], "Misleading revenue figures.") || !strings.Contains(msgs[0], "To: <"+f.email+">") {
		t.Fatalf("emails = %q", msgs)
	}

	_, err = f.admin.Suspend(ctx, f.adminID, f.userID, "again")
	wantCode(t, err, "CONFLICT")

	// The old access token's holder is stopped, sign-in is refused with the reason, and the refresh cookie is dead.
	wantCode(t, f.auth.EnsureActive(ctx, f.userID), CodeAccountSuspended)
	_, err = f.auth.Login(ctx, f.email, "a-long-password")
	wantCode(t, err, CodeAccountSuspended)
	if !strings.Contains(err.Error(), "Misleading revenue figures.") {
		t.Fatalf("login error lacks the reason: %v", err)
	}
	_, err = f.auth.Login(ctx, f.email, "wrong-password-here")
	wantCode(t, err, "UNAUTHORIZED") // a wrong password learns nothing about the suspension
	_, err = f.auth.Refresh(ctx, sess.RefreshToken)
	wantCode(t, err, "UNAUTHORIZED")

	// Admins can't be suspended.
	_, err = f.admin.Suspend(ctx, f.adminID, f.adminID, "x")
	wantCode(t, err, "VALIDATION_FAILED")

	detail, err := f.admin.UserDetail(ctx, f.adminID, f.userID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.SuspensionReason != "Misleading revenue figures." || len(detail.Activity) == 0 || detail.Activity[0].Action != "user.suspension_email" {
		t.Fatalf("detail = %+v", detail)
	}

	list, err := f.admin.SearchUsers(ctx, f.adminID, repos.AdminUserFilter{Status: "suspended", Query: f.userID.String()}, 0, 0)
	if err != nil || list.Total != 1 || list.Users[0].ID != f.userID {
		t.Fatalf("suspended search by id = %+v, %v", list, err)
	}

	back, err := f.admin.Reinstate(ctx, f.adminID, f.userID)
	if err != nil || back.User.SuspendedAt != nil || !back.EmailSent {
		t.Fatalf("reinstate = %+v, %v", back, err)
	}
	if _, err := f.auth.Login(ctx, f.email, "a-long-password"); err != nil {
		t.Fatalf("login after reinstating: %v", err)
	}
	_, err = f.admin.Reinstate(ctx, f.adminID, f.userID)
	wantCode(t, err, "CONFLICT")
}

func TestSuspendRefusesAdmins(t *testing.T) {
	f := newPortalFixture(t)
	ctx := context.Background()
	other, err := f.auth.Signup(ctx, "admin2-"+uuid.NewString()+"@example.com", "a-long-password", "Second Admin")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = f.auth.pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, other.User.ID) })
	if _, err := f.auth.pool.Exec(ctx, `UPDATE users SET platform_role = 'admin' WHERE id = $1`, other.User.ID); err != nil {
		t.Fatal(err)
	}
	_, err = f.admin.Suspend(ctx, f.adminID, other.User.ID, "x")
	wantCode(t, err, "CONFLICT")
}

func TestSuspendWithoutEmailSetupStillSuspends(t *testing.T) {
	f := newPortalFixture(t)
	ctx := context.Background()
	f.admin.WithMailer(mailer.New(fixedSettings{})) // nothing configured
	res, err := f.admin.Suspend(ctx, f.adminID, f.userID, "Policy violation.")
	if err != nil {
		t.Fatal(err)
	}
	if res.User.SuspendedAt == nil || res.EmailSent || res.EmailError == "" {
		t.Fatalf("result = %+v", res)
	}
}

type fixedSettings map[string]string

func (f fixedSettings) Get(k string) string { return f[k] }

func TestIntegrationsNeverExposeSecrets(t *testing.T) {
	f := newPortalFixture(t)
	ctx := context.Background()

	_, err := f.admin.Integrations(ctx, f.userID)
	wantCode(t, err, "FORBIDDEN")
	_, err = f.admin.UpdateIntegrations(ctx, f.userID, map[string]string{"CHECKR_API_KEY": "x"})
	wantCode(t, err, "FORBIDDEN")
	_, err = f.admin.UpdateIntegrations(ctx, f.adminID, map[string]string{"NOT_A_KEY": "x"})
	wantCode(t, err, "VALIDATION_FAILED")

	list, err := f.admin.UpdateIntegrations(ctx, f.adminID, map[string]string{
		"CHECKR_API_KEY": "ck_live_supersecret9876",
		"CHECKR_PACKAGE": "driver_pro",
	})
	if err != nil {
		t.Fatal(err)
	}
	var key, pkg *models.IntegrationSetting
	for gi := range list.Groups {
		for si := range list.Groups[gi].Settings {
			switch s := &list.Groups[gi].Settings[si]; s.Key {
			case "CHECKR_API_KEY":
				key = s
			case "CHECKR_PACKAGE":
				pkg = s
			}
		}
	}
	if key == nil || pkg == nil {
		t.Fatal("settings missing from the list")
		return // for staticcheck, which can miss that Fatal ends the test
	}
	if !key.Set || key.Source != integrations.SourceDatabase || key.Value != "" || key.Hint != "••••9876" {
		t.Fatalf("secret entry = %+v", *key)
	}
	if pkg.Value != "driver_pro" {
		t.Fatalf("package entry = %+v", *pkg)
	}

	// The stored value is encrypted, and it is what the services read.
	var enc []byte
	if err := f.auth.pool.QueryRow(ctx, `SELECT value_enc FROM integration_settings WHERE key = 'CHECKR_API_KEY'`).Scan(&enc); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(enc), "supersecret") {
		t.Fatal("secret stored in plaintext")
	}
	if got := f.admin.store.Get("CHECKR_API_KEY"); got != "ck_live_supersecret9876" {
		t.Fatalf("Get = %q", got)
	}

	// The audit log names the keys, never the values.
	var data string
	if err := f.auth.pool.QueryRow(ctx, `SELECT data::text FROM audit_log WHERE action = 'integrations.updated' AND actor_id = $1 ORDER BY id DESC LIMIT 1`, f.adminID).Scan(&data); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(data, "supersecret") || !strings.Contains(data, "CHECKR_API_KEY") {
		t.Fatalf("audit data = %s", data)
	}

	// An empty value clears the override.
	if _, err := f.admin.UpdateIntegrations(ctx, f.adminID, map[string]string{"CHECKR_API_KEY": ""}); err != nil {
		t.Fatal(err)
	}
	if got := f.admin.store.Get("CHECKR_API_KEY"); got == "ck_live_supersecret9876" {
		t.Fatal("override survived clearing")
	}
}

func TestEmailTemplateEditing(t *testing.T) {
	f := newPortalFixture(t)
	ctx := context.Background()

	_, err := f.admin.SaveEmailTemplate(ctx, f.userID, "account_suspended", emailtpl.Content{Subject: "s", Body: "b"})
	wantCode(t, err, "FORBIDDEN")
	_, err = f.admin.SaveEmailTemplate(ctx, f.adminID, "nope", emailtpl.Content{Subject: "s", Body: "b"})
	wantCode(t, err, "NOT_FOUND")
	_, err = f.admin.SaveEmailTemplate(ctx, f.adminID, "account_suspended", emailtpl.Content{Subject: "s", Body: "Hi {{.Nickname}}"})
	wantCode(t, err, "VALIDATION_FAILED")

	saved, err := f.admin.SaveEmailTemplate(ctx, f.adminID, "account_suspended", emailtpl.Content{Subject: "Account on hold, {{.Name}}", Body: "Reason given: {{.Reason}}"})
	if err != nil {
		t.Fatal(err)
	}
	if !saved.Customized || saved.Subject != "Account on hold, {{.Name}}" {
		t.Fatalf("saved = %+v", saved)
	}

	if _, err := f.admin.Suspend(ctx, f.adminID, f.userID, "Chargeback fraud."); err != nil {
		t.Fatal(err)
	}
	msgs := f.smtp.Messages()
	if len(msgs) != 1 || !strings.Contains(msgs[0], "Reason given: Chargeback fraud.") || !strings.Contains(msgs[0], "Account on hold, Mia Member") {
		t.Fatalf("edited template not used: %q", msgs)
	}

	preview, err := f.admin.PreviewEmailTemplate(ctx, f.adminID, "account_suspended", emailtpl.Content{Subject: "Hi {{.Name}}", Body: "Because: {{.Reason}}"})
	if err != nil || preview.Subject != "Hi Alex Rivera" {
		t.Fatalf("preview = %+v, %v", preview, err)
	}

	reset, err := f.admin.ResetEmailTemplate(ctx, f.adminID, "account_suspended")
	if err != nil || reset.Customized || reset.Subject != reset.DefaultSubject {
		t.Fatalf("reset = %+v, %v", reset, err)
	}

	before := len(f.smtp.Messages())
	res, err := f.admin.SendTestEmail(ctx, f.adminID, "account_reinstated", emailtpl.Content{Subject: "Test {{.Name}}", Body: "Hello {{.Name}}"})
	if err != nil {
		t.Fatal(err)
	}
	msgs = f.smtp.Messages()
	if res.SentTo == "" || len(msgs) != before+1 || !strings.Contains(msgs[before], "[Test] Test Alex Rivera") {
		t.Fatalf("test email = %+v %q", res, msgs)
	}
}

// Whoever takes over the platform changes a credential or a role first, so every
// admin hears about both, and mail settings can't be used to silence the notice.
func TestAdminsHearAboutTakeoverChanges(t *testing.T) {
	f := newPortalFixture(t)
	ctx := context.Background()
	if _, err := f.admin.UpdateIntegrations(ctx, f.adminID, map[string]string{"CHECKR_API_KEY": "ck_live_supersecret9876"}); err != nil {
		t.Fatal(err)
	}
	f.admin.alerts.Wait()
	msg := lastMail(t, f)
	if !strings.Contains(msg, "CHECKR_API_KEY") || strings.Contains(msg, "supersecret") {
		t.Fatalf("alert = %s", msg)
	}
	if _, err := f.auth.pool.Exec(ctx, `UPDATE users SET email_verified_at = now() WHERE id = $1`, f.userID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.admin.SetRole(ctx, f.adminID, f.userID, models.RoleSupport); err != nil {
		t.Fatal(err)
	}
	f.admin.alerts.Wait()
	if msg := lastMail(t, f); !strings.Contains(msg, "from user to support") {
		t.Fatalf("alert = %s", msg)
	}
	// The notice about new mail settings goes out over the old ones.
	t.Cleanup(func() {
		_, _ = f.auth.pool.Exec(context.Background(), `DELETE FROM integration_settings WHERE key LIKE 'SMTP_%'`)
	})
	if _, err := f.admin.UpdateIntegrations(ctx, f.adminID, map[string]string{"SMTP_HOST": "mail.attacker.example"}); err != nil {
		t.Fatal(err)
	}
	if msg := lastMail(t, f); !strings.Contains(msg, "SMTP_HOST") {
		t.Fatalf("alert = %s", msg)
	}
}

func lastMail(t *testing.T, f portalFixture) string {
	t.Helper()
	all := f.smtp.Messages()
	if len(all) == 0 {
		t.Fatal("no email was sent")
	}
	return strings.ReplaceAll(all[len(all)-1], "=\r\n", "")
}
