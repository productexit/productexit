// Package apnstest is a fake APNs for tests: an HTTP/2 TLS server that checks
// each request's provider token against the public key, records what was sent
// and can answer a token with a refusal (410, BadDeviceToken).
package apnstest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/productexit/productexit/server/internal/apns"
)

// Request is one notification the fake received.
type Request struct {
	Environment string // apns.Sandbox or apns.Production: which host it reached
	Token       string // device token
	ProtoMajor  int
	Header      http.Header
	JWT         string
	Claims      map[string]any
	Payload     map[string]any
}

// Title is aps.alert.title.
func (r Request) Title() string {
	aps, _ := r.Payload["aps"].(map[string]any)
	alert, _ := aps["alert"].(map[string]any)
	s, _ := alert["title"].(string)
	return s
}

// Badge is aps.badge (-1 when missing).
func (r Request) Badge() int {
	aps, _ := r.Payload["aps"].(map[string]any)
	if b, ok := aps["badge"].(float64); ok {
		return int(b)
	}
	return -1
}

type answer struct {
	status int
	reason string
	times  int // 0: every request from now on
}

// Server is the fake.
type Server struct {
	*httptest.Server
	KeyID, TeamID string
	Key           *ecdsa.PrivateKey

	mu       sync.Mutex
	hits     int
	requests []Request
	answers  map[string]answer
}

// New starts a fake with a fresh P-256 key. It closes with the test.
func New(t testing.TB) *Server {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	f := &Server{KeyID: "KEY1234567", TeamID: "TEAM123456", Key: key, answers: map[string]answer{}}
	f.Server = httptest.NewUnstartedServer(http.HandlerFunc(f.handle))
	f.EnableHTTP2 = true
	f.StartTLS()
	t.Cleanup(f.Close)
	return f
}

// PEM is the key as App Store Connect's .p8 file.
func (f *Server) PEM(t testing.TB) string {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(f.Key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}

// Options points both APNs hosts at the fake.
func (f *Server) Options() apns.Options {
	return apns.Options{HTTPClient: f.Client(), SandboxBase: f.URL + "/sandbox", ProductionBase: f.URL + "/production"}
}

// Answer makes the fake refuse token with status and reason from now on.
func (f *Server) Answer(token string, status int, reason string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers[token] = answer{status: status, reason: reason}
}

// AnswerTimes makes the fake refuse the next n requests to token, then accept.
func (f *Server) AnswerTimes(token string, status int, reason string, n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers[token] = answer{status: status, reason: reason, times: n}
}

// Hits counts every request that reached the fake, refused provider tokens included.
func (f *Server) Hits() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.hits
}

// Requests returns what was received, oldest first.
func (f *Server) Requests() []Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Request(nil), f.requests...)
}

// To returns the requests sent to one device token.
func (f *Server) To(token string) []Request {
	var out []Request
	for _, r := range f.Requests() {
		if r.Token == token {
			out = append(out, r)
		}
	}
	return out
}

func (f *Server) handle(w http.ResponseWriter, r *http.Request) {
	env, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	token, ok := strings.CutPrefix(rest, "3/device/")
	if r.Method != http.MethodPost || !ok || (env != apns.Sandbox && env != apns.Production) {
		http.NotFound(w, r)
		return
	}
	f.mu.Lock()
	f.hits++
	f.mu.Unlock()
	jwt, _ := strings.CutPrefix(r.Header.Get("authorization"), "bearer ")
	claims, valid := f.verify(jwt)
	if !valid {
		reply(w, http.StatusForbidden, "InvalidProviderToken")
		return
	}
	var payload map[string]any
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		reply(w, http.StatusBadRequest, "PayloadEmpty")
		return
	}
	f.mu.Lock()
	f.requests = append(f.requests, Request{Environment: env, Token: token, ProtoMajor: r.ProtoMajor,
		Header: r.Header.Clone(), JWT: jwt, Claims: claims, Payload: payload})
	a, refused := f.answers[token]
	if refused && a.times > 0 {
		if a.times--; a.times == 0 {
			delete(f.answers, token)
		} else {
			f.answers[token] = a
		}
	}
	f.mu.Unlock()
	if refused {
		reply(w, a.status, a.reason)
		return
	}
	w.Header().Set("apns-id", "00000000-0000-0000-0000-000000000000")
	w.WriteHeader(http.StatusOK)
}

// verify checks an ES256 provider token against the fake's public key.
func (f *Server) verify(jwt string) (map[string]any, bool) {
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 {
		return nil, false
	}
	enc := base64.RawURLEncoding
	var header map[string]string
	if b, err := enc.DecodeString(parts[0]); err != nil || json.Unmarshal(b, &header) != nil {
		return nil, false
	}
	if header["alg"] != "ES256" || header["kid"] != f.KeyID {
		return nil, false
	}
	var claims map[string]any
	if b, err := enc.DecodeString(parts[1]); err != nil || json.Unmarshal(b, &claims) != nil {
		return nil, false
	}
	if claims["iss"] != f.TeamID {
		return nil, false
	}
	sig, err := enc.DecodeString(parts[2])
	if err != nil || len(sig) != 64 {
		return nil, false
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	r, s := new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])
	return claims, ecdsa.Verify(&f.Key.PublicKey, sum[:], r, s)
}

func reply(w http.ResponseWriter, status int, reason string) {
	w.Header().Set("content-type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"reason": reason})
}
