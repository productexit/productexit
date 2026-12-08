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
}

func TestSanctionedCountries(t *testing.T) {
	set, invalid := NewSanctionedCountries(DefaultSanctionedCountries)
	if len(invalid) != 0 || len(set) != len(DefaultSanctionedCountries) {
		t.Fatalf("defaults: set %v, invalid %v", set, invalid)
	}
	for _, code := range DefaultSanctionedCountries {
		if !set.Has(strings.ToLower(code)) {
			t.Fatalf("%s should be sanctioned", code)
		}
	}
	if set.Has("US") || set.Has("ru") || set.Has("") {
		t.Fatal("only the listed codes are refused")
	}
	set, invalid = NewSanctionedCountries([]string{" ru ", "by", "XX", "Crimea"})
	if !set.Has("RU") || !set.Has("BY") || len(set) != 2 {
		t.Fatalf("set = %v", set)
	}
	if len(invalid) != 2 || invalid[0] != "XX" || invalid[1] != "Crimea" {
		t.Fatalf("invalid = %v", invalid)
	}
}
