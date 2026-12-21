package apns_test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/productexit/productexit/server/internal/apns"
	"github.com/productexit/productexit/server/internal/apns/apnstest"
)

const (
	sandboxToken    = "aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11"
	productionToken = "bb22bb22bb22bb22bb22bb22bb22bb22bb22bb22bb22bb22bb22bb22bb22bb22"
)

func newClient(t *testing.T, fake *apnstest.Server, now *time.Time) *apns.Client {
	t.Helper()
	key, err := apns.ParseKey(fake.PEM(t))
	if err != nil {
		t.Fatal(err)
	}
	opt := fake.Options()
	if now != nil {
		opt.Now = func() time.Time { return *now }
	}
	return apns.New(apns.Config{KeyID: fake.KeyID, TeamID: fake.TeamID, Key: key}, opt)
}

func TestSendRequest(t *testing.T) {
	fake := apnstest.New(t)
	c := newClient(t, fake, nil)
	ctx := context.Background()
	p := apns.Payload{Title: "New message", Badge: 3, Link: "/messages/abc", ID: "n-1"}
	if err := c.Send(ctx, apns.Device{Token: sandboxToken, Environment: apns.Sandbox}, p); err != nil {
		t.Fatal(err)
	}
	if err := c.Send(ctx, apns.Device{Token: productionToken, Environment: apns.Production}, p); err != nil {
		t.Fatal(err)
	}
	reqs := fake.Requests()
	if len(reqs) != 2 {
		t.Fatalf("requests = %d", len(reqs))
	}
	if reqs[0].Environment != apns.Sandbox || reqs[0].Token != sandboxToken ||
		reqs[1].Environment != apns.Production || reqs[1].Token != productionToken {
		t.Fatalf("hosts: %s %s, %s %s", reqs[0].Environment, reqs[0].Token, reqs[1].Environment, reqs[1].Token)
	}
	r := reqs[0]
	if r.ProtoMajor != 2 {
		t.Errorf("HTTP/%d, want HTTP/2", r.ProtoMajor)
	}
	if got := r.Header.Get("apns-topic"); got != apns.DefaultTopic {
		t.Errorf("apns-topic = %q", got)
	}
	if got := r.Header.Get("apns-push-type"); got != "alert" {
		t.Errorf("apns-push-type = %q", got)
	}
	if r.Title() != "New message" || r.Badge() != 3 || r.Payload["link"] != "/messages/abc" || r.Payload["id"] != "n-1" {
		t.Errorf("payload = %v", r.Payload)
	}
	aps := r.Payload["aps"].(map[string]any)
	alert := aps["alert"].(map[string]any)
	if len(alert) != 1 || aps["sound"] != "default" {
		t.Errorf("aps = %v: want a title only and the default sound", aps)
	}
	if got := r.Header.Get("apns-collapse-id"); got != "n-1" {
		t.Errorf("apns-collapse-id = %q, want the notification id", got)
	}
	if r.Claims["iss"] != fake.TeamID {
		t.Errorf("claims = %v", r.Claims)
	}
}

func TestProviderTokenReusedFor50Minutes(t *testing.T) {
	fake := apnstest.New(t)
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	c := newClient(t, fake, &now)
	send := func() string {
		t.Helper()
		if err := c.Send(context.Background(), apns.Device{Token: sandboxToken, Environment: apns.Sandbox}, apns.Payload{Title: "x"}); err != nil {
			t.Fatal(err)
		}
		reqs := fake.Requests()
		return reqs[len(reqs)-1].JWT
	}
	first := send()
	now = now.Add(49 * time.Minute)
	if send() != first {
		t.Fatal("a new token before 50 minutes")
	}
	now = now.Add(2 * time.Minute)
	second := send()
	if second == first {
		t.Fatal("the token was reused after 50 minutes")
	}
	if iat := fake.Requests()[2].Claims["iat"].(float64); int64(iat) != now.Unix() {
		t.Fatalf("iat = %v, want %d", iat, now.Unix())
	}
}

func TestGoneTokens(t *testing.T) {
	fake := apnstest.New(t)
	c := newClient(t, fake, nil)
	ctx := context.Background()
	fake.Answer(sandboxToken, http.StatusGone, "Unregistered")
	fake.Answer(productionToken, http.StatusBadRequest, "BadDeviceToken")
	for _, d := range []apns.Device{{Token: sandboxToken, Environment: apns.Sandbox}, {Token: productionToken, Environment: apns.Production}} {
		if err := c.Send(ctx, d, apns.Payload{Title: "x"}); !errors.Is(err, apns.ErrGone) {
			t.Errorf("%s: err = %v, want ErrGone", d.Environment, err)
		}
	}
	other := strings.Repeat("cc", 32)
	fake.Answer(other, http.StatusTooManyRequests, "TooManyRequests")
	err := c.Send(ctx, apns.Device{Token: other, Environment: apns.Sandbox}, apns.Payload{Title: "x"})
	var ae *apns.Error
	if !errors.As(err, &ae) || ae.Status != http.StatusTooManyRequests || errors.Is(err, apns.ErrGone) {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), other) {
		t.Fatal("the error names the device token")
	}
}

// Credentials APNs refuses stop new provider tokens for 20 minutes, so a bad
// key doesn't sign a token for every send.
func TestRefusedCredentialsWait20Minutes(t *testing.T) {
	fake, other := apnstest.New(t), apnstest.New(t)
	key, err := apns.ParseKey(other.PEM(t))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	opt := fake.Options()
	opt.Now = func() time.Time { return now }
	c := apns.New(apns.Config{KeyID: fake.KeyID, TeamID: fake.TeamID, Key: key}, opt)
	send := func() error {
		return c.Send(context.Background(), apns.Device{Token: sandboxToken, Environment: apns.Sandbox}, apns.Payload{Title: "x"})
	}
	err = send()
	var ae *apns.Error
	if !errors.As(err, &ae) || ae.Status != http.StatusForbidden || !errors.Is(err, apns.ErrCredentials) || len(fake.Requests()) != 0 {
		t.Fatalf("err = %v, requests %d", err, len(fake.Requests()))
	}
	now = now.Add(19 * time.Minute)
	if err := send(); !errors.Is(err, apns.ErrCredentials) || fake.Hits() != 1 {
		t.Fatalf("within 20 minutes: err = %v, hits %d (want no new request)", err, fake.Hits())
	}
	now = now.Add(2 * time.Minute)
	if err := send(); !errors.Is(err, apns.ErrCredentials) || fake.Hits() != 2 {
		t.Fatalf("after 20 minutes: err = %v, hits %d (want one new try)", err, fake.Hits())
	}
}

func TestRetryable(t *testing.T) {
	for status, want := range map[int]bool{429: true, 500: true, 503: true, 400: false, 403: false, 410: false, 502: false} {
		if got := apns.Retryable(&apns.Error{Status: status}); got != want {
			t.Errorf("%d: retryable = %v", status, got)
		}
	}
	if apns.Retryable(apns.ErrGone) || apns.Retryable(nil) {
		t.Error("gone or nil is retryable")
	}
	if !apns.Retryable(fmt.Errorf("apns: request failed: %w", context.DeadlineExceeded)) {
		t.Error("a timeout is not retryable")
	}
}

func TestParseKey(t *testing.T) {
	fake := apnstest.New(t)
	pemKey := fake.PEM(t)
	for name, raw := range map[string]string{
		"pem":     pemKey,
		"escaped": strings.ReplaceAll(pemKey, "\n", `\n`),
		"base64":  base64.StdEncoding.EncodeToString([]byte(pemKey)),
	} {
		k, err := apns.ParseKey(raw)
		if err != nil || !k.Equal(fake.Key) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, bad := range []string{"", "not a key", "-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----"} {
		if _, err := apns.ParseKey(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}
