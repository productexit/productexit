package stripeconnect

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/productexit/productexit/server/internal/revenue"
)

// A seller links Stripe with a restricted API key they create themselves,
// because Stripe refuses scope=read_only to Connect platforms. The key is used
// exactly like an OAuth access token: as the bearer of the list calls.

// restrictedLivePrefix starts every live key with limited permissions.
const restrictedLivePrefix = "rk_live_"

// ErrTestKey means a test-mode key: test data must never verify a listing.
var ErrTestKey = errors.New("stripe test-mode key")

// ErrFullAccessKey means a secret key that can write to the account. It is
// refused before it is sent anywhere, so we never hold one.
var ErrFullAccessKey = errors.New("stripe full-access key")

// MissingPermissionError is a restricted key without a read we need. Permission
// is the name Stripe's dashboard shows.
type MissingPermissionError struct{ Permission string }

func (e *MissingPermissionError) Error() string {
	return "stripe key has no read access to " + e.Permission
}

// keyReads are the lists Fetch pages through, with the permission each needs.
var keyReads = []struct{ path, permission string }{
	{"/subscriptions", "Subscriptions"},
	{"/invoices", "Invoices"},
	{"/charges", "Charges and Refunds"},
	{"/refunds", "Charges and Refunds"},
}

// IsAPIKey reports whether a stored credential is a restricted key the seller
// pasted, not an OAuth access token. Only the seller can revoke a key.
func IsAPIKey(token string) bool { return strings.HasPrefix(token, restrictedLivePrefix) }

// ValidateKey checks that key is a live restricted key that can read everything
// an import reads, and returns a reference for the account behind it.
func (c *Client) ValidateKey(ctx context.Context, key string) (string, error) {
	switch {
	case IsAPIKey(key):
	case strings.HasPrefix(key, "rk_test_"), strings.HasPrefix(key, "sk_test_"):
		return "", ErrTestKey
	case strings.HasPrefix(key, "sk_live_"):
		return "", ErrFullAccessKey
	default:
		return "", revenue.ErrInvalidKey
	}
	base := trim(c.cfg().APIBase, defaultAPIBase)
	for _, r := range keyReads {
		err := c.do(ctx, http.MethodGet, base+r.path+"?limit=1", key, nil, nil)
		var apiErr *APIError
		switch {
		case errors.As(err, &apiErr) && apiErr.Status == http.StatusForbidden:
			return "", &MissingPermissionError{Permission: r.permission}
		case errors.Is(err, ErrRevoked):
			return "", fmt.Errorf("%w: %w", revenue.ErrInvalidKey, err)
		case err != nil:
			return "", err
		}
	}
	return c.keyAccount(ctx, base, key)
}

// keyAccount returns the account id behind a key, so one account backs one
// product. A restricted key usually may not read its own account, but Stripe's
// refusal names it. That wording isn't documented, so without an id the
// reference is a fingerprint of the key, as for Paddle.
func (c *Client) keyAccount(ctx context.Context, base, key string) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	err := c.do(ctx, http.MethodGet, base+"/account", key, nil, &out)
	var apiErr *APIError
	switch {
	case err == nil && accountID.MatchString(out.ID):
		return out.ID, nil
	case errors.As(err, &apiErr) && apiErr.Status == http.StatusForbidden && apiErr.Account != "":
		return apiErr.Account, nil
	case err != nil && apiErr == nil:
		return "", err // no answer: the seller can retry, and a fingerprint would be weaker
	case apiErr != nil && (apiErr.Status == http.StatusTooManyRequests || apiErr.Status >= 500):
		return "", err
	}
	sum := sha256.Sum256([]byte(key))
	return "key_" + hex.EncodeToString(sum[:8]), nil
}

var accountID = regexp.MustCompile(`\bacct_[A-Za-z0-9]+\b`)
