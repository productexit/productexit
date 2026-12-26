// Package stripeconnect links a seller's own Stripe account read-only (a
// restricted API key, or Stripe Connect OAuth with scope read_only) and maps
// its records into revenue.Snapshot.
// It never writes to the seller's account.
package stripeconnect

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	defaultAPIBase     = "https://api.stripe.com/v1"
	defaultConnectBase = "https://connect.stripe.com"
	// apiVersion pins the response shapes the mapping below relies on.
	apiVersion = "2024-06-20"
	maxPages   = 400
)

// Config is what Client needs; values are read live so portal edits apply.
type Config struct {
	ClientID    string // STRIPE_CONNECT_CLIENT_ID
	SecretKey   string // the platform's STRIPE_SECRET_KEY
	APIBase     string // empty = https://api.stripe.com/v1
	ConnectBase string // empty = https://connect.stripe.com
	RedirectURI string // optional; must match the dashboard if sent
}

// Client talks to Stripe. Safe for concurrent use.
type Client struct {
	cfg  func() Config
	http *http.Client
}

// New builds a Client; cfg is called per request.
func New(cfg func() Config) *Client {
	return &Client{cfg: cfg, http: &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// ErrNotConfigured means the platform has no Connect client id or secret key.
var ErrNotConfigured = errors.New("stripe connect is not configured")

// ErrRevoked means the seller revoked access: the token no longer works.
var ErrRevoked = errors.New("stripe access was revoked")

// APIError is a non-2xx answer from Stripe.
type APIError struct {
	Status int
	Code   string
	// Account is the acct_ id named in the message, if any. Never part of Error().
	Account string
}

func (e *APIError) Error() string { return fmt.Sprintf("stripe status %d %s", e.Status, e.Code) }

// Configured reports whether sellers can connect an account.
func (c *Client) Configured() bool {
	_, err := c.configured()
	return err == nil
}

func (c *Client) configured() (Config, error) {
	cfg := c.cfg()
	if cfg.ClientID == "" || cfg.SecretKey == "" {
		return cfg, ErrNotConfigured
	}
	return cfg, nil
}

func trim(s, def string) string {
	s = strings.TrimRight(strings.TrimSpace(s), "/")
	if s == "" {
		return def
	}
	return s
}

// AuthorizeURL is where the seller approves read-only access.
func (c *Client) AuthorizeURL(state string) (string, error) {
	cfg, err := c.configured()
	if err != nil {
		return "", err
	}
	q := url.Values{
		"response_type": {"code"},
		"client_id":     {cfg.ClientID},
		"scope":         {"read_only"},
		"state":         {state},
	}
	if cfg.RedirectURI != "" {
		q.Set("redirect_uri", cfg.RedirectURI)
	}
	return trim(cfg.ConnectBase, defaultConnectBase) + "/oauth/authorize?" + q.Encode(), nil
}

// Token is the result of the code exchange.
type Token struct {
	AccessToken  string
	StripeUserID string
	Livemode     bool
}

// Exchange trades an authorization code for the seller's access token.
func (c *Client) Exchange(ctx context.Context, code string) (Token, error) {
	cfg, err := c.configured()
	if err != nil {
		return Token{}, err
	}
	var out struct {
		AccessToken  string `json:"access_token"`
		StripeUserID string `json:"stripe_user_id"`
		Livemode     bool   `json:"livemode"`
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}}
	if err := c.do(ctx, http.MethodPost, trim(cfg.ConnectBase, defaultConnectBase)+"/oauth/token", cfg.SecretKey, form, &out); err != nil {
		return Token{}, err
	}
	if out.AccessToken == "" || out.StripeUserID == "" {
		return Token{}, errors.New("stripe returned no access token")
	}
	return Token{AccessToken: out.AccessToken, StripeUserID: out.StripeUserID, Livemode: out.Livemode}, nil
}

// Deauthorize revokes the platform's access to the seller's account.
func (c *Client) Deauthorize(ctx context.Context, stripeUserID string) error {
	cfg, err := c.configured()
	if err != nil {
		return err
	}
	form := url.Values{"client_id": {cfg.ClientID}, "stripe_user_id": {stripeUserID}}
	err = c.do(ctx, http.MethodPost, trim(cfg.ConnectBase, defaultConnectBase)+"/oauth/deauthorize", cfg.SecretKey, form, nil)
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.Code == "invalid_client" {
		return nil // already revoked on Stripe's side
	}
	return err
}

func (c *Client) do(ctx context.Context, method, rawURL, bearer string, form url.Values, dst any) error {
	var body io.Reader
	if method == http.MethodPost {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+bearer)
	req.Header.Set("Stripe-Version", apiVersion)
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode/100 != 2 {
		code := errorCode(raw)
		if resp.StatusCode == http.StatusUnauthorized || code == "account_invalid" {
			return fmt.Errorf("%w: %w", ErrRevoked, &APIError{Status: resp.StatusCode, Code: code})
		}
		return &APIError{Status: resp.StatusCode, Code: code, Account: accountID.FindString(string(raw))}
	}
	if dst == nil {
		return nil
	}
	return json.Unmarshal(raw, dst)
}

// list pages through a list endpoint, calling each with every raw object.
func (c *Client) list(ctx context.Context, token, path string, q url.Values, each func(json.RawMessage) error) error {
	cfg := c.cfg()
	base := trim(cfg.APIBase, defaultAPIBase)
	q = cloneValues(q)
	q.Set("limit", "100")
	for page := 0; page < maxPages; page++ {
		var out struct {
			Data    []json.RawMessage `json:"data"`
			HasMore bool              `json:"has_more"`
		}
		if err := c.do(ctx, http.MethodGet, base+path+"?"+q.Encode(), token, nil, &out); err != nil {
			// The seller took a permission away: the link can't work until they reconnect.
			var apiErr *APIError
			if errors.As(err, &apiErr) && apiErr.Status == http.StatusForbidden {
				return fmt.Errorf("%w: %w", ErrRevoked, err)
			}
			return err
		}
		var lastID string
		for _, raw := range out.Data {
			if err := each(raw); err != nil {
				return err
			}
			var id struct {
				ID string `json:"id"`
			}
			_ = json.Unmarshal(raw, &id)
			lastID = id.ID
		}
		if !out.HasMore || lastID == "" {
			return nil
		}
		q.Set("starting_after", lastID)
	}
	return fmt.Errorf("stripe %s: too many pages", path)
}

func cloneValues(v url.Values) url.Values {
	out := url.Values{}
	for k, vs := range v {
		out[k] = append([]string(nil), vs...)
	}
	return out
}

func unix(t time.Time) string { return strconv.FormatInt(t.Unix(), 10) }

// errorCode reads Stripe's error code from either shape: the API's
// {"error": {"code": ...}} or OAuth's {"error": "invalid_grant"}.
func errorCode(raw []byte) string {
	var top struct {
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal(raw, &top) != nil || len(top.Error) == 0 {
		return ""
	}
	var plain string
	if json.Unmarshal(top.Error, &plain) == nil {
		return plain
	}
	var nested struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(top.Error, &nested)
	return nested.Code
}
