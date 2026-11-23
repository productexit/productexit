// Package stripeidentity calls the Stripe Identity API. The user uploads their
// ID and selfie on Stripe's hosted page, so this package never handles
// document images or ID numbers.
package stripeidentity

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const defaultBaseURL = "https://api.stripe.com/v1"

// Session statuses Stripe reports.
const (
	StatusRequiresInput = "requires_input"
	StatusProcessing    = "processing"
	StatusVerified      = "verified"
	StatusCanceled      = "canceled"
)

// Client is a Stripe API client limited to Identity. Auth is a bearer secret key.
type Client struct {
	secretKey string
	base      string
	http      *http.Client
}

// APIError is a non-2xx response from Stripe.
type APIError struct {
	Status int
	Body   string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("stripe status %d", e.Status)
}

// New builds a client. baseURL empty uses the production API (test mode is
// chosen by the key, not the URL).
func New(secretKey, baseURL string) *Client {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = defaultBaseURL
	}
	return &Client{
		secretKey: secretKey,
		base:      base,
		http: &http.Client{
			Timeout: 20 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// Session is the part of a VerificationSession we use. URL is single-use and
// short-lived: hand it to the user, never store or log it.
type Session struct {
	ID        string
	Status    string
	URL       string
	LastError string // Stripe's last_error.code, or empty
}

type sessionResponse struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	URL       string `json:"url"`
	LastError *struct {
		Code string `json:"code"`
	} `json:"last_error"`
}

func (r sessionResponse) session() Session {
	s := Session{ID: r.ID, Status: r.Status, URL: r.URL}
	if r.LastError != nil {
		s.LastError = r.LastError.Code
	}
	return s
}

// CreateSession starts a document check with a matching selfie. userID goes
// in client_reference_id and metadata so the session can be traced back; no
// other personal data is sent. idempotencyKey makes a retried request return
// the same session instead of creating a second one.
func (c *Client) CreateSession(ctx context.Context, userID, returnURL, idempotencyKey string) (Session, error) {
	form := url.Values{}
	form.Set("type", "document")
	form.Set("client_reference_id", userID)
	form.Set("metadata[user_id]", userID)
	form.Set("options[document][require_matching_selfie]", "true")
	if returnURL != "" {
		form.Set("return_url", returnURL)
	}
	var out sessionResponse
	if err := c.do(ctx, http.MethodPost, "/identity/verification_sessions", form, idempotencyKey, &out); err != nil {
		return Session{}, err
	}
	if out.ID == "" || out.URL == "" {
		return Session{}, fmt.Errorf("stripe verification session response is missing an id or url")
	}
	return out.session(), nil
}

// GetSession retrieves a session. A requires_input session comes back with a
// fresh URL the user can resume with.
func (c *Client) GetSession(ctx context.Context, id string) (Session, error) {
	var out sessionResponse
	if err := c.do(ctx, http.MethodGet, "/identity/verification_sessions/"+url.PathEscape(id), nil, "", &out); err != nil {
		return Session{}, err
	}
	if out.ID == "" {
		return Session{}, fmt.Errorf("stripe verification session response has no id")
	}
	return out.session(), nil
}

func (c *Client) do(ctx context.Context, method, path string, form url.Values, idempotencyKey string, out any) error {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.secretKey)
	req.Header.Set("Accept", "application/json")
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("stripe: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("stripe: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &APIError{Status: resp.StatusCode, Body: string(raw)}
	}
	if out != nil && len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("stripe: %w", err)
		}
	}
	return nil
}
