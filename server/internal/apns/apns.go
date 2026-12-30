// Package apns sends alert notifications to Apple devices through the APNs
// HTTP/2 API with token (JWT, ES256) authentication. Only the standard library
// is used: net/http negotiates HTTP/2 over TLS, and crypto/ecdsa signs.
package apns

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Device environments: a token from a development build only works on the
// sandbox host, one from TestFlight or the App Store only on production.
const (
	Sandbox    = "sandbox"
	Production = "production"
)

// Apple's hosts.
const (
	SandboxBase    = "https://api.sandbox.push.apple.com"
	ProductionBase = "https://api.push.apple.com"
)

// DefaultTopic is the marketplace app's bundle id, DefaultAdminTopic the admin app's.
const (
	DefaultTopic      = "com.productexit.app"
	DefaultAdminTopic = "com.productexit.admin"
)

// tokenLifetime is how long one provider token is reused. Apple refuses a
// token older than an hour and one refreshed more than every 20 minutes.
const tokenLifetime = 50 * time.Minute

// minResign is the least time between two provider tokens, so credentials
// APNs refuses aren't re-signed for every send.
const minResign = 20 * time.Minute

// expiry is how long APNs keeps trying a phone that is offline.
const expiry = time.Hour

// ErrGone means the device token no longer works (410, or 400 BadDeviceToken):
// stop sending to it.
var ErrGone = errors.New("apns: device token is no longer valid")

// Error is a refusal from APNs. It never holds the device token.
type Error struct {
	Status int
	Reason string
}

func (e *Error) Error() string { return fmt.Sprintf("apns: status %d %s", e.Status, e.Reason) }

// Is makes a refused provider token match ErrCredentials.
func (e *Error) Is(target error) bool {
	return target == ErrCredentials && e.Status == http.StatusForbidden &&
		(e.Reason == "ExpiredProviderToken" || e.Reason == "InvalidProviderToken")
}

// ErrCredentials means APNs refused the provider token (wrong key, key id or
// team), or that the client is waiting before signing another one. Nothing
// else can be sent with these credentials for now.
var ErrCredentials = errors.New("apns: provider credentials refused")

// Retryable reports whether a failed send may work if tried again soon: APNs
// was busy (429, 500, 503) or the request timed out.
func Retryable(err error) bool {
	var ae *Error
	if errors.As(err, &ae) {
		return ae.Status == http.StatusTooManyRequests || ae.Status == http.StatusInternalServerError ||
			ae.Status == http.StatusServiceUnavailable
	}
	var ne net.Error
	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout())
}

// Config is the provider key and the app it sends for.
type Config struct {
	KeyID  string
	TeamID string
	Topic  string // the bundle id; DefaultTopic when empty
	Key    *ecdsa.PrivateKey
}

// Options are for tests: point both hosts at a fake server and fix the clock.
type Options struct {
	HTTPClient     *http.Client
	SandboxBase    string
	ProductionBase string
	Now            func() time.Time
}

// Device is where a notification goes.
type Device struct {
	Token       string
	Environment string // Sandbox or Production
	Topic       string // the app's bundle id; the client's topic when empty
}

// Payload is an alert: a title only (no body), the badge, and the app's data.
type Payload struct {
	Title string
	Badge int
	Link  string // the notification's path in the app
	ID    string // the notification's id
}

// Client sends notifications. Safe for concurrent use.
type Client struct {
	cfg  Config
	http *http.Client
	base map[string]string
	now  func() time.Time

	mu       sync.Mutex
	token    string
	issuedAt time.Time
}

// New creates a client.
func New(cfg Config, opt Options) *Client {
	if cfg.Topic == "" {
		cfg.Topic = DefaultTopic
	}
	hc := opt.HTTPClient
	if hc == nil {
		hc = &http.Client{
			Timeout:   15 * time.Second,
			Transport: &http.Transport{ForceAttemptHTTP2: true, MaxIdleConns: 4, IdleConnTimeout: 5 * time.Minute},
		}
	}
	sandbox, production := opt.SandboxBase, opt.ProductionBase
	if sandbox == "" {
		sandbox = SandboxBase
	}
	if production == "" {
		production = ProductionBase
	}
	now := opt.Now
	if now == nil {
		now = time.Now
	}
	return &Client{cfg: cfg, http: hc, now: now,
		base: map[string]string{Sandbox: strings.TrimRight(sandbox, "/"), Production: strings.TrimRight(production, "/")}}
}

// ParseKey reads the .p8 key from App Store Connect: PEM (line breaks may be
// written as \n) or base64 of the file.
func ParseKey(raw string) (*ecdsa.PrivateKey, error) {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, `\n`, "\n"))
	if raw == "" {
		return nil, errors.New("apns: private key is empty")
	}
	if !strings.Contains(raw, "-----BEGIN") {
		dec, err := base64.StdEncoding.DecodeString(raw)
		if err != nil {
			return nil, errors.New("apns: private key is not PEM")
		}
		raw = string(dec)
	}
	block, _ := pem.Decode([]byte(raw))
	if block == nil {
		return nil, errors.New("apns: private key is not PEM")
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		if ek, err2 := x509.ParseECPrivateKey(block.Bytes); err2 == nil {
			k = ek
		} else {
			return nil, errors.New("apns: unreadable private key")
		}
	}
	ek, ok := k.(*ecdsa.PrivateKey)
	if !ok || ek.Curve != elliptic.P256() {
		return nil, errors.New("apns: private key is not a P-256 key")
	}
	return ek, nil
}

type aps struct {
	Alert struct {
		Title string `json:"title"`
	} `json:"alert"`
	Badge int    `json:"badge"`
	Sound string `json:"sound"`
}

type body struct {
	APS  aps    `json:"aps"`
	Link string `json:"link,omitempty"`
	ID   string `json:"id,omitempty"`
}

// Send delivers one alert. It returns ErrGone when the token no longer works.
func (c *Client) Send(ctx context.Context, d Device, p Payload) error {
	base, ok := c.base[d.Environment]
	if !ok {
		return fmt.Errorf("apns: unknown environment %q", d.Environment)
	}
	var b body
	b.APS.Alert.Title = p.Title
	b.APS.Badge = p.Badge
	b.APS.Sound = "default"
	b.Link, b.ID = p.Link, p.ID
	payload, err := json.Marshal(b)
	if err != nil {
		return err
	}
	jwt, err := c.providerToken()
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/3/device/"+d.Token, bytes.NewReader(payload))
	if err != nil {
		return errors.New("apns: invalid device token")
	}
	req.Header.Set("authorization", "bearer "+jwt)
	topic := d.Topic
	if topic == "" {
		topic = c.cfg.Topic
	}
	req.Header.Set("apns-topic", topic)
	req.Header.Set("apns-push-type", "alert")
	req.Header.Set("apns-priority", "10")
	req.Header.Set("apns-expiration", strconv.FormatInt(c.now().Add(expiry).Unix(), 10))
	if p.ID != "" {
		// A retry after a timeout may deliver twice; the phone shows one.
		req.Header.Set("apns-collapse-id", p.ID)
	}
	req.Header.Set("content-type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		// The URL holds the device token: report the failure without it.
		var ue *url.Error
		if errors.As(err, &ue) {
			return fmt.Errorf("apns: request failed: %w", ue.Err)
		}
		return fmt.Errorf("apns: request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		return nil
	}
	var answer struct {
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 4<<10)).Decode(&answer)
	switch {
	case resp.StatusCode == http.StatusGone,
		resp.StatusCode == http.StatusBadRequest && answer.Reason == "BadDeviceToken":
		return ErrGone
	}
	e := &Error{Status: resp.StatusCode, Reason: answer.Reason}
	if errors.Is(e, ErrCredentials) {
		c.mu.Lock()
		c.token = ""
		c.mu.Unlock()
	}
	return e
}

// Ready reports whether the client can sign a provider token now: it returns
// ErrCredentials while it waits after APNs refused the credentials.
func (c *Client) Ready() error {
	_, err := c.providerToken()
	return err
}

// providerToken returns the signed JWT, reusing it for tokenLifetime.
func (c *Client) providerToken() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	if c.token != "" && now.Sub(c.issuedAt) < tokenLifetime {
		return c.token, nil
	}
	if !c.issuedAt.IsZero() && now.Sub(c.issuedAt) < minResign {
		return "", fmt.Errorf("%w: waiting before signing a new provider token", ErrCredentials)
	}
	if c.cfg.Key == nil {
		return "", errors.New("apns: no private key")
	}
	enc := base64.RawURLEncoding
	header, _ := json.Marshal(map[string]string{"alg": "ES256", "kid": c.cfg.KeyID})
	claims, _ := json.Marshal(map[string]any{"iss": c.cfg.TeamID, "iat": now.Unix()})
	signing := enc.EncodeToString(header) + "." + enc.EncodeToString(claims)
	sum := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, c.cfg.Key, sum[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	c.token, c.issuedAt = signing+"."+enc.EncodeToString(sig), now
	return c.token, nil
}
