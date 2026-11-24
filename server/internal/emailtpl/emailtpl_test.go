package emailtpl

import (
	"strings"
	"testing"
)

func TestDefaultsRenderWithSamples(t *testing.T) {
	for _, d := range All() {
		if err := d.Validate(d.Subject, d.Body); err != nil {
			t.Errorf("%s default is invalid: %v", d.Key, err)
		}
	}
}

func TestRenderFillsVariables(t *testing.T) {
	d, _ := Lookup(AccountSuspended)
	subject, body, err := Render("Hi {{.Name}}\n there", d.Body, map[string]string{"Name": "Alex", "Email": "a@x.io", "Reason": "spam <b>"})
	if err != nil {
		t.Fatal(err)
	}
	if subject != "Hi Alex there" {
		t.Errorf("subject = %q", subject)
	}
	if !strings.Contains(body, "spam <b>") { // plain text: nothing is HTML-escaped
		t.Errorf("body = %q", body)
	}
}

func TestValidateRejects(t *testing.T) {
	d, _ := Lookup(AccountReinstated)
	cases := map[string][2]string{
		"empty subject":    {" ", "body"},
		"empty body":       {"s", " "},
		"unknown variable": {"s", "Hello {{.Reason}}"},
		"broken syntax":    {"s", "Hello {{.Name"},
		"too long":         {"s", strings.Repeat("x", MaxBodyLen+1)},
	}
	for name, c := range cases {
		if err := d.Validate(c[0], c[1]); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}
