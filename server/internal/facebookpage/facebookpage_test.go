package facebookpage

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPostPhotoAndDelete(t *testing.T) {
	const token = "EAAG-page-token-value"
	var form map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			http.Error(w, `{"error":{"message":"bad token","code":190}}`, http.StatusUnauthorized)
			return
		}
		if strings.Contains(r.URL.RawQuery, token) {
			t.Errorf("token in the URL: %s", r.URL)
		}
		form = map[string]string{}
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Errorf("multipart: %v", err)
			}
			for k := range r.MultipartForm.Value {
				form[k] = r.MultipartForm.Value[k][0]
			}
			if fh := r.MultipartForm.File["source"]; len(fh) == 1 {
				f, _ := fh[0].Open()
				b, _ := io.ReadAll(f)
				form["source"] = string(b)
			}
		} else {
			_ = r.ParseForm()
			for k := range r.Form {
				form[k] = r.Form.Get(k)
			}
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/"+GraphVersion+"/12345/photos":
			_, _ = w.Write([]byte(`{"id":"999","post_id":"12345_678"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/"+GraphVersion+"/12345_678":
			_, _ = w.Write([]byte(`{"success":true}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/"+GraphVersion+"/12345_gone":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"Unsupported delete request. Object with ID '12345_gone' does not exist","code":100,"error_subcode":33}}`))
		default:
			http.Error(w, "unexpected "+r.Method+" "+r.URL.Path, http.StatusTeapot)
		}
	}))
	defer srv.Close()

	c := New(srv.URL, "12345", token, "app-secret")
	post, err := c.PostPhoto(context.Background(), []byte("\x89PNG-bytes"), "Hello")
	if err != nil {
		t.Fatal(err)
	}
	if post.ID != "12345_678" || post.URL != "https://www.facebook.com/12345_678" {
		t.Fatalf("post = %+v", post)
	}
	mac := hmac.New(sha256.New, []byte("app-secret"))
	mac.Write([]byte(token))
	if form["source"] != "\x89PNG-bytes" || form["url"] != "" || form["caption"] != "Hello" ||
		form["appsecret_proof"] != hex.EncodeToString(mac.Sum(nil)) {
		t.Fatalf("form = %v", form)
	}
	if err := c.Delete(context.Background(), "12345_678"); err != nil {
		t.Fatal(err)
	}
	if err := c.Delete(context.Background(), "12345_gone"); !errors.Is(err, ErrGone) {
		t.Fatalf("gone: %v", err)
	}
}

func TestErrorsNeverHoldTheToken(t *testing.T) {
	const token = "EAAG-secret-token"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"Invalid token EAAG-secret-token","code":190}}`))
	}))
	defer srv.Close()
	_, err := New(srv.URL, "1", token, "").PostPhoto(context.Background(), []byte("png"), "c")
	if err == nil || strings.Contains(err.Error(), token) || errors.Is(err, ErrGone) || StatusOf(err) != http.StatusBadRequest {
		t.Fatalf("err = %v (status %d)", err, StatusOf(err))
	}
	_, err = New("http://127.0.0.1:1", "1", token, "").PostPhoto(context.Background(), []byte("png"), "c")
	if err == nil || strings.Contains(err.Error(), token) || StatusOf(err) != 0 {
		t.Fatalf("network err = %v", err)
	}
}
