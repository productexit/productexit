// Package turnstile checks Cloudflare Turnstile tokens with the siteverify API.
// The site key is public. The secret never leaves this process.
package turnstile

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/productexit/productexit/server/internal/apierr"
)

const (
	// SiteKeySetting and SecretKeySetting are integrations.Defs keys.
	// A stored value overrides the environment variable of the same name.
	SiteKeySetting   = "TURNSTILE_SITE_KEY"
	SecretKeySetting = "TURNSTILE_SECRET_KEY"

	// Actions must match the widget's action on the matching form.
	ActionSignup          = "signup"
	ActionLogin           = "login"
	ActionValuation       = "valuation"
	ActionValuationReport = "valuation_report"
	ActionNewsletter      = "newsletter"
	ActionWaitlist        = "waitlist"

	defaultSiteverifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"
	maxTokenLen          = 2048
	maxResponseBytes     = 64 << 10
)

// Settings is the integrations store (or a test double). Get returns "" when unset.
type Settings interface {
	Get(key string) string
}

// Options configure a Client. Leave SiteverifyURL empty to call Cloudflare.
type Options struct {
	Production bool
	// SiteverifyURL overrides the Cloudflare endpoint. Tests point it at a stand-in.
	SiteverifyURL string
	HTTP          *http.Client
}

// Client verifies tokens. Safe for concurrent use.
type Client struct {
	settings      Settings
	production    bool
	http          *http.Client
	siteverifyURL string
}

// New builds a client. settings may be nil, which reads as no keys configured.
func New(settings Settings, opts Options) *Client {
	httpClient := opts.HTTP
	if httpClient == nil {
		httpClient = &http.Client{
			Timeout: 10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	endpoint := strings.TrimSpace(opts.SiteverifyURL)
	if endpoint == "" {
		endpoint = defaultSiteverifyURL
	}
	return &Client{
		settings:      settings,
		production:    opts.Production,
		http:          httpClient,
		siteverifyURL: endpoint,
	}
}

// SiteKey is the public widget key, or "" when bot checks are off.
func (c *Client) SiteKey() string {
	if c == nil || c.settings == nil {
		return ""
	}
	return strings.TrimSpace(c.settings.Get(SiteKeySetting))
}

func (c *Client) secret() string {
	if c == nil || c.settings == nil {
		return ""
	}
	return strings.TrimSpace(c.settings.Get(SecretKeySetting))
}

// Verify checks token for action. An empty secret skips the check outside
// production and fails closed (503) in production. A configured secret rejects
// a missing or invalid token. The secret is never included in the error.
func (c *Client) Verify(ctx context.Context, token, remoteIP, action string) error {
	if c == nil || c.secret() == "" {
		if c != nil && c.production {
			return apierr.Unavailable("Bot protection is not configured.")
		}
		return nil
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return apierr.New(http.StatusBadRequest, "TURNSTILE_REQUIRED", "Complete the bot check and try again.")
	}
	if len(token) > maxTokenLen {
		return apierr.New(http.StatusBadRequest, "TURNSTILE_FAILED", "The bot check failed. Try again.")
	}

	payload, err := json.Marshal(siteverifyRequest{ //nolint:gosec // Turnstile API requires the secret in the body
		Secret:   c.secret(),
		Response: token,
		RemoteIP: strings.TrimSpace(remoteIP),
	})
	if err != nil {
		return apierr.New(http.StatusBadGateway, "BAD_GATEWAY", "The bot check could not be completed. Try again shortly.")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.siteverifyURL, bytes.NewReader(payload))
	if err != nil {
		return apierr.New(http.StatusBadGateway, "BAD_GATEWAY", "The bot check could not be completed. Try again shortly.")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	res, err := c.http.Do(req)
	if err != nil {
		return apierr.New(http.StatusBadGateway, "BAD_GATEWAY", "The bot check could not be completed. Try again shortly.")
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes))
	if err != nil || res.StatusCode != http.StatusOK {
		return apierr.New(http.StatusBadGateway, "BAD_GATEWAY", "The bot check could not be completed. Try again shortly.")
	}
	var out siteverifyResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return apierr.New(http.StatusBadGateway, "BAD_GATEWAY", "The bot check could not be completed. Try again shortly.")
	}
	if !out.Success {
		logRefused(ctx, action, out.ErrorCodes)
		return siteverifyFailed(out.ErrorCodes)
	}
	if action != "" && out.Action != action {
		logRefused(ctx, action, []string{"action-mismatch"})
		return apierr.New(http.StatusBadRequest, "TURNSTILE_FAILED", "The bot check failed. Try again.")
	}
	return nil
}

// logRefused records why a token was refused: the visitor only sees a generic
// message. Never add the token, the secret or the visitor's address.
func logRefused(ctx context.Context, action string, codes []string) {
	slog.WarnContext(ctx, "turnstile token refused", "action", action, "codes", codes)
}

// siteverifyFailed maps Cloudflare error codes. A bad secret or an outage is a
// gateway error so it is not shown as the visitor's mistake.
func siteverifyFailed(codes []string) error {
	for _, code := range codes {
		switch code {
		case "missing-input-secret", "invalid-input-secret", "internal-error":
			return apierr.New(http.StatusBadGateway, "BAD_GATEWAY", "The bot check could not be completed. Try again shortly.")
		}
	}
	return apierr.New(http.StatusBadRequest, "TURNSTILE_FAILED", "The bot check failed. Try again.")
}

type siteverifyRequest struct {
	Secret   string `json:"secret"`
	Response string `json:"response"`
	RemoteIP string `json:"remoteip,omitempty"`
}

type siteverifyResponse struct {
	Success    bool     `json:"success"`
	ErrorCodes []string `json:"error-codes"`
	Action     string   `json:"action"`
}
