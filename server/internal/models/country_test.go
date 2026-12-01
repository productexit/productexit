package models

import (
	"strings"
	"testing"
)

func TestResidenceCountries(t *testing.T) {
	// 249 officially assigned ISO 3166-1 alpha-2 codes, plus XK (Kosovo).
	if n := ResidenceCountryCount(); n != 250 {
		t.Fatalf("residence countries = %d, want 250", n)
	}
	for code := range residenceCountries {
		if len(code) != 2 {
			t.Fatalf("code %q is not two letters", code)
		}
	}
	for _, code := range []string{"US", "DE", "UA", "RU", "BY", "XK", "GB"} {
		if _, ok := CanonicalResidenceCountry(code); !ok {
			t.Fatalf("%s should be accepted", code)
		}
	}
	if _, ok := CanonicalResidenceCountry("us"); !ok {
		t.Fatal("matching is case-insensitive")
	}
	for _, code := range []string{"", "XX", "USA", "U1", "UK"} {
		if _, ok := CanonicalResidenceCountry(code); ok {
			t.Fatalf("%q should be rejected", code)
		}
	}
	for code := range sanctionedResidenceCountries {
		if _, ok := residenceCountries[code]; !ok {
			t.Fatalf("sanctioned code %s is not a residence country", code)
		}
		if !SanctionedResidence(code) {
			t.Fatalf("%s should be sanctioned", code)
		}
	}
	if SanctionedResidence("US") || SanctionedResidence("ru") || SanctionedResidence("") {
		t.Fatal("only the comprehensive-embargo codes are refused")
	}
	for _, code := range []string{"CU", "IR", "KP", "SY"} {
		if !SanctionedResidence(strings.ToLower(code)) {
			t.Fatalf("%s should be sanctioned", code)
		}
	}
}
