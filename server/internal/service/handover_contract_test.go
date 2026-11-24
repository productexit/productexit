package service

import (
	"strings"
	"testing"
)

func TestHandoverContract(t *testing.T) {
	got := HandoverContract(" ShipLog ", 30, 12)
	for _, want := range []string{
		"sale of ShipLog on Product Exit",
		"For 12 months after the sale is completed",
		"will not create, operate, or acquire a product that competes with ShipLog",
		"For 30 days after the buyer confirms the handover",
		"both parties have signed this contract",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("contract missing %q\n%s", want, got)
		}
	}

	none := HandoverContract("", 0, 0)
	if !strings.Contains(none, "sale of this product") ||
		!strings.Contains(none, "not restricted from competing") ||
		!strings.Contains(none, "does not owe support") {
		t.Fatalf("zero terms:\n%s", none)
	}
}

func TestSignatureName(t *testing.T) {
	name, err := signatureName("  Priya   N. ")
	if err != nil || name != "Priya N." {
		t.Fatalf("name = %q %v", name, err)
	}
	if _, err := signatureName(" "); err == nil {
		t.Fatal("a blank signature should fail")
	}
}
