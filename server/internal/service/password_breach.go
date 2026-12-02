package service

import (
	"context"
	"crypto/sha1" //nolint:gosec // HIBP's range API is defined over SHA-1; this is not used for security.
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/repos"
)

const (
	hibpDefaultBase = "https://api.pwnedpasswords.com"
	hibpTimeout     = 3 * time.Second
	hibpMaxBody     = 2 << 20
)

// errPasswordBreached is returned when a new password appears in a known breach.
var errPasswordBreached = apierr.New(http.StatusBadRequest, "PASSWORD_BREACHED",
	"This password has appeared in a known data breach. Choose a different one.")

// BreachChecker asks Have I Been Pwned whether a password is known to be
// breached. It uses k-anonymity: only the first five characters of the
// password's SHA-1 are sent, never the password or the full hash.
type BreachChecker struct {
	baseURL string
	client  *http.Client
}

// NewBreachChecker returns a checker for the public HIBP service.
func NewBreachChecker() *BreachChecker { return NewBreachCheckerAt(hibpDefaultBase) }

// NewBreachCheckerAt points the checker at another base URL (tests).
func NewBreachCheckerAt(base string) *BreachChecker {
	return &BreachChecker{baseURL: strings.TrimRight(base, "/"), client: &http.Client{Timeout: hibpTimeout}}
}

// Pwned reports whether the password is in a known breach.
func (b *BreachChecker) Pwned(ctx context.Context, password string) (bool, error) {
	sum := sha1.Sum([]byte(password)) //nolint:gosec
	full := strings.ToUpper(hex.EncodeToString(sum[:]))
	prefix, suffix := full[:5], full[5:]

	ctx, cancel := context.WithTimeout(ctx, hibpTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.baseURL+"/range/"+url.PathEscape(prefix), nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Add-Padding", "true")
	req.Header.Set("User-Agent", "productexit-password-check")
	resp, err := b.client.Do(req)
	if err != nil {
		// The error text carries the URL (prefix only), never the password.
		return false, errors.New("password breach lookup failed")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return false, errors.New("password breach lookup returned status " + resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, hibpMaxBody))
	if err != nil {
		return false, errors.New("password breach lookup failed reading response")
	}
	for _, line := range strings.Split(string(body), "\n") {
		hash, count, _ := strings.Cut(strings.TrimSpace(line), ":")
		if !strings.EqualFold(hash, suffix) {
			continue
		}
		// Padding rows have a count of 0 and are not real matches.
		return strings.TrimSpace(count) != "0", nil
	}
	return false, nil
}

// WithBreachChecker turns on the breached-password check for new passwords.
// Without it (tests, seeds) nothing is checked.
func (s *AuthService) WithBreachChecker(c *BreachChecker) *AuthService {
	s.breach = c
	return s
}

// checkPasswordBreach refuses a password found in a known breach. It fails
// open: a lookup error or timeout is logged and the password is accepted.
// The `password_breach_check` platform setting (default true) turns it off.
func (s *AuthService) checkPasswordBreach(ctx context.Context, password string) error {
	if s.breach == nil {
		return nil
	}
	enabled := true
	if err := repos.GetSetting(ctx, s.pool, "password_breach_check", &enabled); err != nil && !errors.Is(err, repos.ErrNotFound) {
		enabled = true
	}
	if !enabled {
		return nil
	}
	pwned, err := s.breach.Pwned(ctx, password)
	if err != nil {
		slog.WarnContext(ctx, "password breach check skipped", "error", err.Error())
		return nil
	}
	if pwned {
		return errPasswordBreached
	}
	return nil
}
