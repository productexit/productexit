package storage

import (
	"bytes"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSigningKeyVector(t *testing.T) {
	// AWS documentation example for the signing key.
	got := hex.EncodeToString(deriveSigningKey("wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY", "20120215", "us-east-1", "iam"))
	const want = "f4780e2d9f65fa895f9c67b32ce1baf0b0d8a43505a000a1a9e090d414db404d"
	if got != want {
		t.Fatalf("signing key %s", got)
	}
}

func TestS3RoundTrip(t *testing.T) {
	objects := map[string][]byte{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" || r.Header.Get("x-amz-date") == "" {
			t.Errorf("request is not signed")
		}
		switch r.Method {
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			objects[r.URL.Path] = body
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			body, ok := objects[r.URL.Path]
			if !ok {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write(body)
		case http.MethodDelete:
			delete(objects, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	c, err := newS3(mapSettings{
		KeyEndpoint: srv.URL, KeyRegion: "us-east-1", KeyBucket: "room",
		KeyAccessKey: "AKIA", KeySecretKey: "secret", KeyPathStyle: "true",
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	body := []byte("cohort,month\n")
	if err := c.Put(ctx, "prod/file", body, "text/csv"); err != nil {
		t.Fatal(err)
	}
	got, err := c.Get(ctx, "prod/file")
	if err != nil || !bytes.Equal(got, body) {
		t.Fatalf("Get() = %q %v", got, err)
	}
	if err := c.Delete(ctx, "prod/file"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Get(ctx, "prod/file"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted object: %v", err)
	}
}

type mapSettings map[string]string

func (m mapSettings) Get(key string) string { return m[key] }
