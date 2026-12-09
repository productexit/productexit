// Package xposts posts to, and deletes from, Product Exit's own X account
// through the X API v2, signed with OAuth 1.0a user context (the account's
// access token and secret). It never acts for anyone else.
package xposts

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // OAuth 1.0a mandates HMAC-SHA1.
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// DefaultBase is X's API host, for both posts and media upload.
const DefaultBase = "https://api.x.com"

// ErrGone means the post no longer exists, so a delete has nothing to do.
var ErrGone = errors.New("x post no longer exists")

// Credentials are the app's consumer key and secret plus the account's access
// token and secret.
type Credentials struct {
	APIKey, APISecret, AccessToken, AccessSecret string
}

func (c Credentials) secrets() []string {
	return []string{c.APIKey, c.APISecret, c.AccessToken, c.AccessSecret}
}

// Client talks to the X API as one account. Safe for concurrent use.
type Client struct {
	base  string
	creds Credentials
	http  *http.Client
	now   func() time.Time
	nonce func() string
}

// New builds a Client. An empty base is X's API.
func New(base string, creds Credentials) *Client {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		base = DefaultBase
	}
	return &Client{base: base, creds: creds, now: time.Now, nonce: randomNonce, http: &http.Client{
		Timeout:       60 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func randomNonce() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Post is a published post.
type Post struct {
	ID  string
	URL string
}

// UploadImage uploads a PNG and returns its media id.
func (c *Client) UploadImage(ctx context.Context, png []byte) (string, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("media_category", "tweet_image")
	_ = mw.WriteField("media_type", "image/png")
	part, err := mw.CreateFormFile("media", "listing.png")
	if err != nil {
		return "", err
	}
	if _, err := part.Write(png); err != nil {
		return "", err
	}
	if err := mw.Close(); err != nil {
		return "", err
	}
	var out struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
		MediaIDString string `json:"media_id_string"`
	}
	// Multipart fields are not part of an OAuth 1.0a signature.
	if err := c.do(ctx, http.MethodPost, "/2/media/upload", &buf, mw.FormDataContentType(), &out); err != nil {
		return "", err
	}
	id := out.Data.ID
	if id == "" {
		id = out.MediaIDString
	}
	if id == "" {
		return "", errors.New("x returned no media id")
	}
	return id, nil
}

// CreatePost publishes text, with the uploaded media attached.
func (c *Client) CreatePost(ctx context.Context, text string, mediaIDs []string) (Post, error) {
	body := map[string]any{"text": text}
	if len(mediaIDs) > 0 {
		body["media"] = map[string]any{"media_ids": mediaIDs}
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return Post{}, err
	}
	var out struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodPost, "/2/tweets", bytes.NewReader(raw), "application/json", &out); err != nil {
		return Post{}, err
	}
	if out.Data.ID == "" {
		return Post{}, errors.New("x returned no post id")
	}
	return Post{ID: out.Data.ID, URL: "https://x.com/i/web/status/" + url.PathEscape(out.Data.ID)}, nil
}

// Delete removes a post. ErrGone when it was already deleted.
func (c *Client) Delete(ctx context.Context, id string) error {
	var out struct {
		Data struct {
			Deleted bool `json:"deleted"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodDelete, "/2/tweets/"+url.PathEscape(id), nil, "", &out); err != nil {
		return err
	}
	if !out.Data.Deleted {
		return errors.New("x did not confirm the deletion")
	}
	return nil
}

// apiError is an X API error. Its detail is X's, never the request.
type apiError struct {
	Status int
	Detail string
}

func (e *apiError) Error() string { return fmt.Sprintf("x status %d: %s", e.Status, e.Detail) }

// StatusOf returns the HTTP status of an X API error answer, or 0 when err is
// not one (a transport error, a timeout, an unreadable answer).
func StatusOf(err error) int {
	var ae *apiError
	if errors.As(err, &ae) {
		return ae.Status
	}
	return 0
}

func (c *Client) do(ctx context.Context, method, path string, body io.Reader, contentType string, dst any) error {
	endpoint := c.base + path
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return c.redact(err)
	}
	req.Header.Set("Authorization", c.authorization(method, endpoint, nil))
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return c.redact(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return c.redact(err)
	}
	if resp.StatusCode/100 != 2 {
		var e struct {
			Title  string `json:"title"`
			Detail string `json:"detail"`
			Errors []struct {
				Message string `json:"message"`
			} `json:"errors"`
		}
		_ = json.Unmarshal(raw, &e)
		detail := e.Detail
		if detail == "" && len(e.Errors) > 0 {
			detail = e.Errors[0].Message
		}
		if detail == "" {
			detail = e.Title
		}
		ae := &apiError{Status: resp.StatusCode, Detail: c.clean(detail)}
		if resp.StatusCode == http.StatusNotFound && method == http.MethodDelete {
			return fmt.Errorf("%w: %w", ErrGone, ae)
		}
		return ae
	}
	if dst == nil {
		return nil
	}
	return json.NewDecoder(bytes.NewReader(raw)).Decode(dst)
}

// authorization is the OAuth 1.0a header for a request with extra signed
// parameters (query or form-urlencoded body; none for JSON or multipart).
func (c *Client) authorization(method, endpoint string, params url.Values) string {
	oauth := map[string]string{
		"oauth_consumer_key":     c.creds.APIKey,
		"oauth_nonce":            c.nonce(),
		"oauth_signature_method": "HMAC-SHA1",
		"oauth_timestamp":        strconv.FormatInt(c.now().Unix(), 10),
		"oauth_token":            c.creds.AccessToken,
		"oauth_version":          "1.0",
	}
	oauth["oauth_signature"] = signature(method, endpoint, params, oauth, c.creds.APISecret, c.creds.AccessSecret)
	keys := make([]string, 0, len(oauth))
	for k := range oauth {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = percentEncode(k) + `="` + percentEncode(oauth[k]) + `"`
	}
	return "OAuth " + strings.Join(parts, ", ")
}

// signature is the RFC 5849 HMAC-SHA1 signature of a request. endpoint may
// carry a query string, whose parameters are signed too.
func signature(method, endpoint string, params url.Values, oauth map[string]string, consumerSecret, tokenSecret string) string {
	all := url.Values{}
	u, err := url.Parse(endpoint)
	if err == nil {
		for k, vs := range u.Query() {
			all[k] = append(all[k], vs...)
		}
		u.RawQuery, u.Fragment = "", ""
		u.Scheme = strings.ToLower(u.Scheme)
		u.Host = strings.ToLower(u.Host)
		endpoint = u.String()
	}
	for k, vs := range params {
		all[k] = append(all[k], vs...)
	}
	for k, v := range oauth {
		if k != "oauth_signature" {
			all.Set(k, v)
		}
	}
	type pair struct{ k, v string }
	pairs := make([]pair, 0, len(all))
	for k, vs := range all {
		for _, v := range vs {
			pairs = append(pairs, pair{percentEncode(k), percentEncode(v)})
		}
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].k != pairs[j].k {
			return pairs[i].k < pairs[j].k
		}
		return pairs[i].v < pairs[j].v
	})
	enc := make([]string, len(pairs))
	for i, p := range pairs {
		enc[i] = p.k + "=" + p.v
	}
	base := strings.ToUpper(method) + "&" + percentEncode(endpoint) + "&" + percentEncode(strings.Join(enc, "&"))
	mac := hmac.New(sha1.New, []byte(percentEncode(consumerSecret)+"&"+percentEncode(tokenSecret)))
	mac.Write([]byte(base))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// percentEncode is RFC 3986 encoding: everything but A-Z a-z 0-9 - . _ ~.
func percentEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ('A' <= ch && ch <= 'Z') || ('a' <= ch && ch <= 'z') || ('0' <= ch && ch <= '9') ||
			ch == '-' || ch == '.' || ch == '_' || ch == '~' {
			b.WriteByte(ch)
			continue
		}
		fmt.Fprintf(&b, "%%%02X", ch)
	}
	return b.String()
}

// clean keeps every credential out of a message and bounds its length.
func (c *Client) clean(s string) string {
	for _, secret := range c.creds.secrets() {
		if secret != "" {
			s = strings.ReplaceAll(s, secret, "[redacted]")
		}
	}
	if r := []rune(s); len(r) > 300 {
		s = string(r[:300])
	}
	return s
}

func (c *Client) redact(err error) error { return errors.New(c.clean(err.Error())) }
