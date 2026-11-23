package auth

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

const testSecret = "0123456789abcdef0123456789abcdef"

func TestSignAndVerify(t *testing.T) {
	s := NewSigner(testSecret, time.Minute)
	id := uuid.New()

	token, exp, err := s.Sign(id, "a@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if time.Until(exp) <= 0 {
		t.Fatal("expiry should be in the future")
	}

	claims, err := s.Verify(token)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := claims.UserID()
	if got != id || claims.Email != "a@example.com" {
		t.Fatalf("claims = %+v", claims)
	}
}

func TestVerifyRejectsExpired(t *testing.T) {
	s := NewSigner(testSecret, time.Minute)
	s.now = func() time.Time { return time.Now().Add(-time.Hour) }
	token, _, _ := s.Sign(uuid.New(), "a@example.com")

	s.now = time.Now
	if _, err := s.Verify(token); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("err = %v, want ErrInvalidToken", err)
	}
}

func TestVerifyRejectsWrongSecret(t *testing.T) {
	token, _, _ := NewSigner(testSecret, time.Minute).Sign(uuid.New(), "a@example.com")
	other := NewSigner("ffffffffffffffffffffffffffffffff", time.Minute)
	if _, err := other.Verify(token); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("err = %v, want ErrInvalidToken", err)
	}
}

func TestPasswordHash(t *testing.T) {
	hash, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := VerifyPassword("correct horse battery", hash); !ok {
		t.Fatal("expected match")
	}
	if ok, _ := VerifyPassword("wrong", hash); ok {
		t.Fatal("expected mismatch")
	}
}

func TestRefreshTokenHash(t *testing.T) {
	raw, hash, err := NewRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	if raw == "" || HashRefreshToken(raw) != hash {
		t.Fatal("hash should be deterministic for the raw token")
	}
}
