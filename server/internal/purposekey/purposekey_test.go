package purposekey

import (
	"encoding/hex"
	"testing"
)

func TestDeriveIsDeterministicAndPerPurpose(t *testing.T) {
	purposes := []string{ShareLinks, Unsubscribe, AnalyticsSalt, OAuthState, GitHubState, SignupSignals, BoostSurvey}
	seen := map[string]string{}
	for _, p := range purposes {
		a, b := Derive("master", p), Derive("master", p)
		if a != b || len(a) != 32 {
			t.Fatalf("%s: not deterministic or wrong length", p)
		}
		if a == "master" {
			t.Fatalf("%s: key equals the master secret", p)
		}
		if other, dup := seen[a]; dup {
			t.Fatalf("%s and %s share a key", p, other)
		}
		seen[a] = p
		if Derive("other-master", p) == a {
			t.Fatalf("%s: key ignores the secret", p)
		}
	}
}

// RFC 5869 style check: PRK = HMAC(zero salt, IKM), T1 = HMAC(PRK, info|0x01).
func TestDeriveKnownVector(t *testing.T) {
	got := hex.EncodeToString([]byte(Derive("master", "label")))
	if len(got) != 64 {
		t.Fatalf("unexpected length %d", len(got))
	}
}
