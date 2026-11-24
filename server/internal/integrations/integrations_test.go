package integrations

import (
	"strings"
	"testing"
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
