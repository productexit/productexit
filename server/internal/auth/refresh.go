package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
)

// NewRefreshToken returns a random opaque token and its hash. Only the hash
// is stored; the raw token goes to the client in an httpOnly cookie.
func NewRefreshToken() (raw, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, HashRefreshToken(raw), nil
}

// NewRefreshNonce returns the random input for one rotation.
func NewRefreshNonce() ([]byte, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	return b, nil
}

// SuccessorRefreshToken derives the token that replaces prev. It is
// HMAC-SHA256 keyed by the previous raw token over a stored random nonce, so the
// same successor can be handed out again to someone who presents prev, without
// ever storing a raw token. The database holds the nonce but not prev, and the
// holder of prev doesn't have the nonce, so neither can compute it alone.
func SuccessorRefreshToken(prev string, nonce []byte) (raw, hash string) {
	mac := hmac.New(sha256.New, []byte(prev))
	mac.Write([]byte("productexit/refresh-successor/v1\x00"))
	mac.Write(nonce)
	raw = base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return raw, HashRefreshToken(raw)
}

// HashRefreshToken hashes a raw refresh token for storage and lookup.
func HashRefreshToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
