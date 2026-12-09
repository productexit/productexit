package xposts

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// The worked example from X's "Creating a signature" documentation.
func TestSignatureKnownVector(t *testing.T) {
	oauth := map[string]string{
		"oauth_consumer_key":     "xvz1evFS4wEEPTGEFPHBog",
		"oauth_nonce":            "kYjzVBB8Y0ZFabxSWbWovY3uYSQ2pTgmZeNu2VS4cg",
		"oauth_signature_method": "HMAC-SHA1",
		"oauth_timestamp":        "1318622958",
		"oauth_token":            "370773112-GmHxMAgYyLbNEtIKZeRNFsMKPR9EyMZeS9weJAEb",
		"oauth_version":          "1.0",
	}
	body := url.Values{"status": {"Hello Ladies + Gentlemen, a signed OAuth request!"}}
	got := signature("post", "https://api.twitter.com/1.1/statuses/update.json?include_entities=true", body, oauth,
		"kAcSOqF21Fu85e7zjz7ZN2U4ZRhfV3WpwPAoE3Z7kBw", "LswwdoUaIvS8ltyTt5jkRh4J50vUPVVHtR2YPi5kE")
	if got != "hCtSmYh+iHYCEqBWrE7C7hYmtUk=" {
		t.Fatalf("signature = %s", got)
	}
}

func TestPercentEncode(t *testing.T) {
	for in, want := range map[string]string{
		"Ladies + Gentlemen": "Ladies%20%2B%20Gentlemen",
		"An encoded string!": "An%20encoded%20string%21",
		"Dogs, Cats & Mice":  "Dogs%2C%20Cats%20%26%20Mice",
		"☃":                  "%E2%98%83",
		"a-b.c_d~e":          "a-b.c_d~e",
	} {
		if got := percentEncode(in); got != want {
			t.Errorf("percentEncode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestUploadPostAndDelete(t *testing.T) {
	creds := Credentials{APIKey: "ck", APISecret: "cs-secret", AccessToken: "at-token", AccessSecret: "as-secret"}
	var tweet map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "OAuth ") || !strings.Contains(auth, `oauth_consumer_key="ck"`) ||
			!strings.Contains(auth, `oauth_token="at-token"`) || !strings.Contains(auth, "oauth_signature=") {
			http.Error(w, `{"title":"Unauthorized"}`, http.StatusUnauthorized)
			return
		}
		if strings.Contains(auth, "cs-secret") || strings.Contains(auth, "as-secret") {
			t.Error("a secret was sent")
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/2/media/upload":
			if err := r.ParseMultipartForm(1 << 20); err != nil || r.FormValue("media_category") != "tweet_image" {
				http.Error(w, "bad upload", http.StatusBadRequest)
				return
			}
			f, _, err := r.FormFile("media")
			if err != nil {
				http.Error(w, "no media", http.StatusBadRequest)
				return
			}
			b, _ := io.ReadAll(f)
			if string(b) != "png-bytes" {
				http.Error(w, "wrong media", http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"data":{"id":"777","media_key":"3_777"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/2/tweets":
			_ = json.NewDecoder(r.Body).Decode(&tweet)
			_, _ = w.Write([]byte(`{"data":{"id":"1001","text":"x"}}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/2/tweets/1001":
			_, _ = w.Write([]byte(`{"data":{"deleted":true}}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/2/tweets/404":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"title":"Not Found Error","detail":"Could not find tweet"}`))
		default:
			http.Error(w, "unexpected", http.StatusTeapot)
		}
	}))
	defer srv.Close()

	c := New(srv.URL, creds)
	c.now = func() time.Time { return time.Unix(1700000000, 0) }
	media, err := c.UploadImage(context.Background(), []byte("png-bytes"))
	if err != nil || media != "777" {
		t.Fatalf("upload = %q, %v", media, err)
	}
	post, err := c.CreatePost(context.Background(), "Hello", []string{media})
	if err != nil || post.ID != "1001" || post.URL != "https://x.com/i/web/status/1001" {
		t.Fatalf("post = %+v, %v", post, err)
	}
	if tweet["text"] != "Hello" || tweet["media"].(map[string]any)["media_ids"].([]any)[0] != "777" {
		t.Fatalf("tweet body = %v", tweet)
	}
	if err := c.Delete(context.Background(), "1001"); err != nil {
		t.Fatal(err)
	}
	if err := c.Delete(context.Background(), "404"); !errors.Is(err, ErrGone) {
		t.Fatalf("gone: %v", err)
	}
}

func TestErrorsNeverHoldCredentials(t *testing.T) {
	creds := Credentials{APIKey: "ck-key", APISecret: "cs-secret", AccessToken: "at-token", AccessSecret: "as-secret"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"detail":"token at-token and key ck-key are not allowed"}`))
	}))
	defer srv.Close()
	_, err := New(srv.URL, creds).CreatePost(context.Background(), "x", nil)
	if err == nil || strings.Contains(err.Error(), "at-token") || strings.Contains(err.Error(), "ck-key") || StatusOf(err) != http.StatusForbidden {
		t.Fatalf("err = %v (status %d)", err, StatusOf(err))
	}
	if _, err := New("http://127.0.0.1:1", creds).CreatePost(context.Background(), "x", nil); err == nil || StatusOf(err) != 0 {
		t.Fatalf("network err = %v", err)
	}
}
