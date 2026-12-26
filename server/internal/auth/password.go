// Package auth provides password hashing, JWT access tokens, and refresh tokens.
package auth

import (
	"context"
	"time"

	"github.com/alexedwards/argon2id"

	"github.com/productexit/productexit/server/internal/gate"
)

// Each hash needs 64 MB, so only two run at a time; the rest wait. After ten
// seconds a caller gets a 503 instead (gate.Busy).
var hashing = gate.New(2, 10*time.Second).Using(64 << 20)

// HashPassword returns an Argon2id hash of password.
func HashPassword(password string) (string, error) {
	leave, err := hashing.Enter(context.Background())
	if err != nil {
		return "", err
	}
	defer leave()
	return argon2id.CreateHash(password, argon2id.DefaultParams)
}

// VerifyPassword reports whether password matches hash.
func VerifyPassword(password, hash string) (bool, error) {
	leave, err := hashing.Enter(context.Background())
	if err != nil {
		return false, err
	}
	defer leave()
	return argon2id.ComparePasswordAndHash(password, hash)
}
