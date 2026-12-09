// Package purposekey derives one key per purpose from the master secret
// (JWT_SECRET) with HKDF-SHA256 (RFC 5869), so a signing key for one feature is
// never the key for another and rotating one purpose's label rotates only it.
package purposekey

import (
	"crypto/hmac"
	"crypto/sha256"
)

// Purposes. Changing a label invalidates everything signed under it.
const (
	ShareLinks    = "productexit/share-links/v1"
	Unsubscribe   = "productexit/unsubscribe/v1"
	AnalyticsSalt = "productexit/analytics-salt/v1"
	OAuthState    = "productexit/oauth-state-key/v1"
	GitHubState   = "productexit/github-state/v1"
	SignupSignals = "productexit/signup-signals/v1"
	// BoostSurvey signs the "would you boost again" answers in boost_ended.
	BoostSurvey = "productexit/boost-survey/v1"
)

// Derive returns a 32-byte key for purpose from secret (HKDF-SHA256, no salt).
func Derive(secret, purpose string) string {
	// Extract with an all-zero salt, then expand a single block (32 bytes).
	ext := hmac.New(sha256.New, make([]byte, sha256.Size))
	ext.Write([]byte(secret))
	prk := ext.Sum(nil)
	exp := hmac.New(sha256.New, prk)
	exp.Write([]byte(purpose))
	exp.Write([]byte{1})
	return string(exp.Sum(nil))
}
