package service

import (
	"regexp"
	"strings"
	"testing"
)

// L-7: the Cookie Policy draft must list everything the site keeps in the
// browser. Add a key here, and to migration 078's successor, whenever the SPA
// or the server starts storing something new.
func TestCookiePolicyDraftInventory(t *testing.T) {
	sql := migrationSQL(t, "078_cookie_policy_draft.sql")
	if strings.Contains(sql, "published_at") && !strings.Contains(sql, "x.published_at IS NULL") {
		t.Fatal("the cookie policy migration must only insert a draft")
	}
	bodies := regexp.MustCompile(`(?s)\$md\$(.*?)\$md\$`).FindAllStringSubmatch(sql, -1)
	if len(bodies) != 1 {
		t.Fatalf("expected one body, got %d", len(bodies))
	}
	body := bodies[0][1]
	if !strings.Contains(body, "DRAFT FOR LEGAL REVIEW") || !strings.Contains(body, "[COMPANY LEGAL NAME]") {
		t.Error("a counsel draft must say it is a draft and leave the company name open")
	}
	if strings.Contains(body, "{{") {
		t.Error("a counsel draft uses a live placeholder")
	}
	for _, key := range []string{
		"bts_refresh", "/api/v1/auth", // httpserver.refreshCookieName / refreshCookiePath
		"pe-auth-epoch", "productexit.cookieNoticeDismissed", "productexit.onboarding.buyer.",
		"productexit.onboarding.seller.", "productexit-photos", "productexit.referralCode",
		"productexit.verifyEmailToken", "productexit.teamInviteToken", "productexit.valuation-prefill",
		"productexit.pendingWatch", "pe.github.return",
	} {
		if !strings.Contains(body, "`"+key) {
			t.Errorf("the cookie policy draft doesn't list %s", key)
		}
	}
}
