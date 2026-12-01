package resend

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestParseHardBounceComplaintAndSoftBounce(t *testing.T) {
	hard, err := Parse([]byte(`{
		"type": "email.bounced",
		"data": {
			"to": ["Alex <Alex@Example.com>"],
			"bounce": {"type": "Permanent", "message": "550 5.1.1 alex@example.com unknown"}
		}
	}`))
	if err != nil || hard.Ignore || hard.Reason != ReasonHardBounce || len(hard.Emails) != 1 || hard.Emails[0] != "alex@example.com" {
		t.Fatalf("hard bounce: %+v %v", hard, err)
	}
	if strings.Contains(hard.Summary, "@") || !strings.Contains(hard.Summary, "[redacted]") {
		t.Fatalf("summary kept an address: %q", hard.Summary)
	}

	soft, err := Parse([]byte(`{"type":"email.bounced","data":{"to":["a@b.test"],"bounce":{"type":"Transient","message":"mailbox full"}}}`))
	if err != nil || !soft.Ignore || soft.Reason != "" {
		t.Fatalf("soft bounce should be ignored: %+v %v", soft, err)
	}

	complaint, err := Parse([]byte(`{"type":"email.complained","data":{"email":"Pat <pat@example.com>"}}`))
	if err != nil || complaint.Ignore || complaint.Reason != ReasonComplaint || complaint.Emails[0] != "pat@example.com" {
		t.Fatalf("complaint: %+v %v", complaint, err)
	}

	other, err := Parse([]byte(`{"type":"email.delivered","data":{"to":["a@b.test"]}}`))
	if err != nil || !other.Ignore {
		t.Fatalf("delivered should be ignored: %+v %v", other, err)
	}
	if _, err := Parse([]byte(`{`)); !BadBody(err) {
		t.Fatalf("bad json: %v", err)
	}
}

func TestVerifySignature(t *testing.T) {
	raw := bytesRepeat(24)
	secret := "whsec_" + base64.StdEncoding.EncodeToString(raw)
	body := []byte(`{"type":"email.bounced","data":{"to":["a@b.test"],"bounce":{"type":"Permanent"}}}`)
	now := time.Unix(1_700_000_000, 0)
	h := Headers{ID: "msg_test", Timestamp: strconv.FormatInt(now.Unix(), 10)}
	h.Signature = sign(raw, h, body)

	if err := Verify(secret, h, body, false, now); err != nil {
		t.Fatal(err)
	}
	// A second, wrong signature in the header still accepts the good one.
	h.Signature = "v1,AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA= " + h.Signature
	if err := Verify(secret, h, body, false, now); err != nil {
		t.Fatal(err)
	}
	h.Signature = sign(raw, h, []byte(`tampered`))
	if err := Verify(secret, h, body, false, now); !BadSignature(err) {
		t.Fatalf("tampered body: %v", err)
	}
	h.Signature = sign(raw, h, body)
	if err := Verify(secret, h, body, false, now.Add(10*time.Minute)); !Stale(err) {
		t.Fatalf("stale: %v", err)
	}
	if err := Verify("", Headers{}, body, false, now); !NotConfigured(err) {
		t.Fatalf("missing secret: %v", err)
	}
	if err := Verify("", Headers{}, body, true, now); err != nil {
		t.Fatalf("unsigned development: %v", err)
	}
	if err := Verify("not-base64", h, body, false, now); !BadSignature(err) {
		t.Fatalf("bad secret: %v", err)
	}
}

func sign(key []byte, h Headers, body []byte) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(h.ID + "." + h.Timestamp + "."))
	mac.Write(body)
	return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func bytesRepeat(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = 0xab
	}
	return b
}
