package integrations

import (
	"strings"
	"testing"
	"time"
)

func testStore(t *testing.T, production bool) *Store {
	t.Helper()
	s, err := NewStore(nil, "0123456789abcdef0123456789abcdef", production)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestEncryptRoundTrip(t *testing.T) {
	s := testStore(t, false)
	enc, err := s.encrypt("sk_live_secret")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(enc), "sk_live") {
		t.Fatal("ciphertext contains the plaintext")
	}
	got, err := s.decrypt(enc)
	if err != nil || got != "sk_live_secret" {
		t.Fatalf("decrypt = %q, %v", got, err)
	}
	other, _ := NewStore(nil, "a-different-secret-0123456789abcdef", false)
	if _, err := other.decrypt(enc); err == nil {
		t.Fatal("decrypted with the wrong key")
	}
}

func TestValidate(t *testing.T) {
	prod := testStore(t, true)
	dev := testStore(t, false)
	cases := []struct {
		s     *Store
		key   string
		value string
		ok    bool
	}{
		{dev, "NOPE", "x", false},
		{dev, "STRIPE_SECRET_KEY", "", true},
		{dev, "STRIPE_SECRET_KEY", "sk_test_1", true},
		{dev, "STRIPE_SECRET_KEY", "sk\nevil", false},
		{dev, "SMTP_PORT", "587", true},
		{dev, "SMTP_PORT", "99999", false},
		{dev, "SMTP_PORT", "abc", false},
		{prod, "CHECKR_API_BASE", "https://api.checkr.com/v1", true},
		{prod, "CHECKR_API_BASE", "http://api.checkr.com/v1", false},
		{dev, "CHECKR_API_BASE", "http://localhost:9999", true},
		{dev, "CHECKR_API_BASE", "ftp://x", false},
		{prod, "ESCROW_API_BASE", "https://api.escrow-sandbox.com/2017-09-01", true},
		{prod, "ESCROW_API_BASE", "https://api.escrow.com.evil.example/2017-09-01", false},
		{prod, "ESCROW_API_BASE", "https://api.escrow.com:8443/", false},
		{prod, "STRIPE_API_BASE", "https://evil.example/v1", false},
		{prod, "S3_ENDPOINT", "https://nyc3.digitaloceanspaces.com", true},
		{prod, "S3_ENDPOINT", "https://evildigitaloceanspaces.com", false},
		{dev, "CHECKR_API_BASE", "https://user:pw@host/", false},
	}
	for _, c := range cases {
		err := c.s.Validate(c.key, c.value)
		if (err == nil) != c.ok {
			t.Errorf("Validate(%q, %q) = %v, want ok=%v", c.key, c.value, err, c.ok)
		}
	}
}

func TestMask(t *testing.T) {
	if got := mask("sk_live_abcdefgh1234"); got != "••••1234" {
		t.Errorf("mask = %q", got)
	}
	if got := mask("short"); got != "••••" {
		t.Errorf("mask short = %q", got)
	}
}

// Every URL setting carries our credentials, so production must know its hosts.
func TestEveryURLHasKnownHosts(t *testing.T) {
	for _, d := range Defs {
		if d.URL && len(d.Hosts) == 0 {
			t.Errorf("%s has no Hosts", d.Key)
		}
		if d.With != "" {
			if w, ok := Lookup(d.With); !ok || !w.Secret {
				t.Errorf("%s: With %q is not a secret setting", d.Key, d.With)
			}
		}
	}
}

func TestNewHostNeedsItsSecretAgain(t *testing.T) {
	t.Setenv("SMTP_HOST", "smtp.resend.com")
	t.Setenv("SMTP_PASSWORD", "stored-password")
	s := testStore(t, true)
	s.cache, s.loadedAt = map[string]string{}, time.Now()
	for _, c := range []struct {
		name    string
		updates map[string]string
		ok      bool
	}{
		{"new host alone", map[string]string{"SMTP_HOST": "mail.evil.example"}, false},
		{"new host with an empty password", map[string]string{"SMTP_HOST": "mail.evil.example", "SMTP_PASSWORD": " "}, false},
		{"new host and password", map[string]string{"SMTP_HOST": "smtp.other.example", "SMTP_PASSWORD": "typed-again"}, true},
		{"same host", map[string]string{"SMTP_HOST": "smtp.resend.com"}, true},
		{"password alone", map[string]string{"SMTP_PASSWORD": "rotated"}, true},
	} {
		if err := s.Check(c.updates); (err == nil) != c.ok {
			t.Errorf("%s: %v", c.name, err)
		}
	}

	// Going back to the environment's password with a host set here would send
	// it to that host.
	s.cache = map[string]string{"SMTP_HOST": "mail.evil.example", "SMTP_PASSWORD": "x"}
	if s.Check(map[string]string{"SMTP_PASSWORD": ""}) == nil {
		t.Error("the environment's password was exposed to a host set in the portal")
	}
	if err := s.Check(map[string]string{"SMTP_PASSWORD": "", "SMTP_HOST": ""}); err != nil {
		t.Errorf("clearing both: %v", err)
	}
}
