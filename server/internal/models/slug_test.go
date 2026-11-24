package models

import (
	"testing"

	"github.com/google/uuid"
)

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{
		"Invoicely":            "invoicely",
		"  Acme  Analytics!! ": "acme-analytics",
		"Ünïcode & Co.":        "n-code-co",
		"---":                  "",
		"a/b\\c<script>":       "a-b-c-script",
		"A very long listing name that keeps going and going": "a-very-long-listing-name-that-keeps-going-and-goin",
	} {
		if got := Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestListingPathAndRef(t *testing.T) {
	id := uuid.MustParse("a1b2c3d4-1111-4222-8333-444455556666")
	if got := ListingPath(id, "Invoicely", false); got != "/listings/invoicely-a1b2c3d4" {
		t.Fatal(got)
	}
	// A hidden identity never leaks into the URL.
	if got := ListingPath(id, "Invoicely", true); got != "/listings/saas-business-a1b2c3d4" {
		t.Fatal(got)
	}
	if got := ListingPath(id, "!!!", false); got != "/listings/saas-business-a1b2c3d4" {
		t.Fatal(got)
	}

	exact, short, ok := ParseListingRef(id.String())
	if !ok || exact != id || short != "a1b2c3d4" {
		t.Fatalf("uuid ref: %v %s %v", exact, short, ok)
	}
	for _, ref := range []string{"invoicely-a1b2c3d4", "saas-business-A1B2C3D4", "a1b2c3d4", "x-y-z-a1b2c3d4"} {
		exact, short, ok := ParseListingRef(ref)
		if !ok || exact != uuid.Nil || short != "a1b2c3d4" {
			t.Errorf("ref %q: %v %s %v", ref, exact, short, ok)
		}
	}
	for _, ref := range []string{"", "invoicely", "invoicely-a1b2c3d", "invoicely-a1b2c3d4e", "invoicely-g1b2c3d4"} {
		if _, _, ok := ParseListingRef(ref); ok {
			t.Errorf("ref %q should not parse", ref)
		}
	}
}
