// Package auth provides password hashing, JWT access tokens, and refresh tokens.
package auth

import "github.com/alexedwards/argon2id"

// HashPassword returns an Argon2id hash of password.
func HashPassword(password string) (string, error) {
	return argon2id.CreateHash(password, argon2id.DefaultParams)
}

// VerifyPassword reports whether password matches hash.
func VerifyPassword(password, hash string) (bool, error) {
	return argon2id.ComparePasswordAndHash(password, hash)
}
