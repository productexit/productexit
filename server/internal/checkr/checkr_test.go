package checkr

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestValidSignature(t *testing.T) {
	body := []byte(`{"type":"report.completed"}`)
	secret := "client-secret"
	mac := sign(secret, body)
	if !ValidSignature(secret, mac, body) {
		t.Fatal("expected a matching signature")
	}
	if ValidSignature(secret, mac, []byte(`{"type":"report.completed"} `)) {
		t.Fatal("expected a mismatched body to fail")
	}
	if ValidSignature("", mac, body) || ValidSignature(secret, "", body) || ValidSignature(secret, "zz", body) {
		t.Fatal("expected empty or malformed signatures to fail")
	}
}

func TestParseEventAndNextStatus(t *testing.T) {
	body := []byte(`{
		"type": "report.completed",
		"data": {"object": {"id": "rep_1", "status": "complete", "result": "clear", "candidate_id": "can_1", "ssn": "should-be-ignored"}}
	}`)
	ev, err := ParseEvent(body)
	if err != nil {
		t.Fatal(err)
	}
	if ev.CandidateID != "can_1" || ev.ReportID != "rep_1" || ev.Result != "clear" {
		t.Fatalf("event: %+v", ev)
	}
	next, changed := NextStatus("pending", ev)
	if next != "clear" || !changed {
		t.Fatalf("clear: %s %v", next, changed)
	}
	if next, changed = NextStatus("clear", ev); next != "clear" || changed {
		t.Fatalf("already clear: %s %v", next, changed)
	}

	consider := Event{Type: "report.completed", Result: "consider"}
	if next, changed = NextStatus("pending", consider); next != "consider" || !changed {
		t.Fatalf("consider: %s %v", next, changed)
	}
	if next, changed = NextStatus("clear", Event{Type: "report.disputed"}); next != "pending" || !changed {
		t.Fatalf("dispute: %s %v", next, changed)
	}
	if next, changed = NextStatus("pending", Event{Type: "invitation.expired"}); next != "expired" || !changed {
		t.Fatalf("expired: %s %v", next, changed)
	}
	if _, changed = NextStatus("clear", Event{Type: "invitation.completed"}); changed {
		t.Fatal("a late invitation event should not remove a clear result")
	}
}

func TestCreateInvitation(t *testing.T) {
	var gotAuth, gotPath string
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"id": "inv_1",
			"invitation_url": "https://apply.checkr.com/invite/try-checkr/abc/test",
			"expires_at": "2026-12-01T00:00:00Z",
			"candidate_id": "can_1"
		}`)
	}))
	defer srv.Close()

	inv, err := New("test-key", srv.URL).CreateInvitation(context.Background(), "can_1", "tasker_standard", "", "CA", "")
	if err != nil {
		t.Fatal(err)
	}
	if inv.ID != "inv_1" || inv.URL == "" || !inv.ExpiresAt.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("invitation: %+v", inv)
	}
	user, pass, ok := parseBasic(gotAuth)
	if !ok || user != "test-key" || pass != "" {
		t.Fatalf("auth: %s", gotAuth)
	}
	if gotPath != "/invitations" {
		t.Fatalf("path: %s", gotPath)
	}
	locs, _ := got["work_locations"].([]any)
	if len(locs) != 1 {
		t.Fatalf("work locations: %#v", got["work_locations"])
	}
	loc := locs[0].(map[string]any)
	if loc["state"] != "CA" || loc["country"] != "US" || loc["city"] != nil {
		t.Fatalf("location: %#v", loc)
	}
	if _, ok := got["ssn"]; ok {
		t.Fatal("invitation request must not include an SSN")
	}
}

func TestAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusUnprocessableEntity)
	}))
	defer srv.Close()
	_, err := New("k", srv.URL).CreateCandidate(context.Background(), "A", "B", "a@b.co", "id")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusUnprocessableEntity {
		t.Fatalf("got %v", err)
	}
}

func sign(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func parseBasic(header string) (string, string, bool) {
	raw, ok := strings.CutPrefix(header, "Basic ")
	if !ok {
		return "", "", false
	}
	dec, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return "", "", false
	}
	user, pass, ok := strings.Cut(string(dec), ":")
	return user, pass, ok
}
