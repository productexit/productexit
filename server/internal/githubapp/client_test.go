package githubapp

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func testKey(t *testing.T) (*rsa.PrivateKey, string) {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return k, string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)}))
}

func TestKeyFormats(t *testing.T) {
	_, pemKey := testKey(t)
	for name, raw := range map[string]string{
		"pem":     pemKey,
		"escaped": strings.ReplaceAll(strings.TrimSpace(pemKey), "\n", `\n`),
		"base64":  base64.StdEncoding.EncodeToString([]byte(pemKey)),
	} {
		if _, err := New(Config{AppID: "1", PrivateKey: raw}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, bad := range []string{"", "nope", "-----BEGIN RSA PRIVATE KEY-----\nAAAA\n-----END RSA PRIVATE KEY-----"} {
		if _, err := New(Config{AppID: "1", PrivateKey: bad}); err == nil {
			t.Errorf("key %q should be rejected", bad)
		}
	}
}

func TestValidSignature(t *testing.T) {
	body := []byte(`{"action":"deleted"}`)
	mac := hmac.New(sha256.New, []byte("s3cret"))
	mac.Write(body)
	good := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if !ValidSignature("s3cret", good, body) {
		t.Fatal("good signature rejected")
	}
	for _, c := range []struct{ secret, header string }{
		{"other", good}, {"s3cret", "sha256=00"}, {"s3cret", ""}, {"", good}, {"s3cret", strings.TrimPrefix(good, "sha256=")},
	} {
		if ValidSignature(c.secret, c.header, body) {
			t.Errorf("accepted %+v", c)
		}
	}
}

func TestStatsAndTokens(t *testing.T) {
	k, pemKey := testKey(t)
	tokens := 0
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		switch {
		case r.URL.Path == "/app/installations/7/access_tokens":
			if _, err := jwt.Parse(auth, func(*jwt.Token) (any, error) { return &k.PublicKey, nil }, jwt.WithIssuer("42")); err != nil {
				t.Errorf("app jwt: %v", err)
			}
			tokens++
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"token":"inst-token","expires_at":"` + time.Now().Add(time.Hour).UTC().Format(time.RFC3339) + `"}`))
		case r.URL.Path == "/repos/o/r/commits" && r.URL.Query().Get("since") != "":
			w.Header().Set("Link", `<`+srv.URL+`/repos/o/r/commits?per_page=1&page=2>; rel="next", <`+srv.URL+`/repos/o/r/commits?per_page=1&page=137>; rel="last"`)
			_, _ = w.Write([]byte(`[{}]`))
		case r.URL.Path == "/repos/o/r/commits":
			_, _ = w.Write([]byte(`[{"commit":{"committer":{"date":"2026-11-01T10:00:00Z"}}}]`))
		case r.URL.Path == "/repos/o/r/contributors":
			_, _ = w.Write([]byte(`[{},{}]`)) // no Link header: one page
		case r.URL.Path == "/repos/o/r/contents/.github/workflows":
			_, _ = w.Write([]byte(`[{"name":"ci.yml"}]`))
		case r.URL.Path == "/repos/o/empty/commits":
			http.Error(w, `{"message":"Git Repository is empty."}`, http.StatusConflict)
		case r.URL.Path == "/repos/o/empty/contents/.github/workflows":
			http.NotFound(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c, err := New(Config{AppID: "42", PrivateKey: pemKey, APIBase: srv.URL, WebBase: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	tok, err := c.InstallationToken(ctx, 7)
	if err != nil || tok != "inst-token" {
		t.Fatalf("token = %q, %v", tok, err)
	}
	if _, err := c.InstallationToken(ctx, 7); err != nil || tokens != 1 {
		t.Fatalf("token should be cached (minted %d times, err %v)", tokens, err)
	}
	if n, err := c.Commits(ctx, tok, "o/r", time.Now().AddDate(0, 0, -30)); err != nil || n != 137 {
		t.Fatalf("commits = %d, %v", n, err)
	}
	if n, err := c.Commits(ctx, tok, "o/empty", time.Time{}); err != nil || n != 0 {
		t.Fatalf("empty repo commits = %d, %v", n, err)
	}
	if last, err := c.LastCommit(ctx, tok, "o/r"); err != nil || last.Year() != 2026 {
		t.Fatalf("last commit = %v, %v", last, err)
	}
	if n, known, err := c.Contributors(ctx, tok, "o/r"); err != nil || !known || n != 2 {
		t.Fatalf("contributors = %d, %v, %v", n, known, err)
	}
	if ok, err := c.HasWorkflows(ctx, tok, "o/r"); err != nil || !ok {
		t.Fatalf("workflows = %v, %v", ok, err)
	}
	if ok, err := c.HasWorkflows(ctx, tok, "o/empty"); err != nil || ok {
		t.Fatalf("no workflows = %v, %v", ok, err)
	}
	if _, err := c.RepoByID(ctx, "", 1); !IsNotFound(err) {
		t.Fatalf("err = %v, want not found", err)
	}
}
