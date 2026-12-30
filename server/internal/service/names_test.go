package service

import (
	"testing"

	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/models"
)

func TestRequirePlainName(t *testing.T) {
	for _, ok := range []string{"Alex Rivera", "Dr.Smith", "J.R.R. Tolkien", "O’Brien-Łukasz", "山田 太郎", "St. John", "Anne Marie Jr."} {
		if err := requirePlainName(ok); err != nil {
			t.Errorf("%q refused: %v", ok, err)
		}
	}
	for _, bad := range []string{"Alex\nYour account is locked", "Alex\r\nBcc: x", "a\u2028b", "a\u202eb", "https://evil.test", "Go to www.evil.test", "Win at prize-draw.com now", "Evil.IO"} {
		if requirePlainName(bad) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestValidEmailIsAnAddressOnly(t *testing.T) {
	if err := validEmail("alex+tag@example.com"); err != nil {
		t.Error(err)
	}
	for _, bad := range []string{"", "alex", "alex rivera <alex@example.com>", "<alex@example.com>", "alex@example.com\nbcc: x@example.com"} {
		if validEmail(bad) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

// A name from before the rule doesn't block an unrelated edit, and a new one is
// refused before anything (such as the email address) is saved.
func TestOldNamesDoNotBlockOtherEdits(t *testing.T) {
	pool := newTestPool(t)
	ctx := t.Context()
	id := newUser(t, pool, "Old")
	cleanupUsers(t, pool, id)
	exec(t, pool, `UPDATE users SET first_name = 'Jo', last_name = 'Acme.io', display_name = 'Jo Acme.io' WHERE id = $1`, id)
	svc := NewProfileService(pool, nil, ProfileOptions{})
	if _, err := svc.Update(ctx, id, "Jo", "Acme.io", "Hello", nil); err != nil {
		t.Fatal(err)
	}
	wantCode(t, svc.CheckText(ctx, id, "Jo", "evil.com", "Hello", nil), "VALIDATION_FAILED")
}

// The notice that somebody changed something can't be rewritten first.
func TestSecurityAlertCannotBeEdited(t *testing.T) {
	pool := newTestPool(t)
	admin := newStaff(t, pool, models.RoleAdmin)
	cleanupUsers(t, pool, admin)
	_, err := NewAdminService(pool).SaveEmailTemplate(t.Context(), admin, emailtpl.AdminSecurityAlert, emailtpl.Content{Subject: "Hi", Body: "Nothing to see"})
	wantCode(t, err, "CONFLICT")
}
