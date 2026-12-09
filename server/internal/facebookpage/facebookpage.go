// Package facebookpage posts to, and deletes from, Product Exit's own Facebook
// Page through the Graph API with a long-lived Page access token. It never
// reads or writes anyone else's page.
package facebookpage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// GraphVersion is the Graph API version every call uses. Bump it deliberately:
// Meta retires versions about two years after release.
const GraphVersion = "v24.0"

// DefaultBase is Meta's Graph API host.
const DefaultBase = "https://graph.facebook.com"

// ErrGone means the object no longer exists, so a delete has nothing to do.
var ErrGone = errors.New("facebook object no longer exists")

// Client talks to the Graph API as one Page. Safe for concurrent use.
type Client struct {
	base      string
	pageID    string
	token     string
	appSecret string
	http      *http.Client
}

// New builds a Client. An empty base is Meta's API. appSecret is optional;
// when set, every call carries appsecret_proof.
func New(base, pageID, token, appSecret string) *Client {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		base = DefaultBase
	}
	return &Client{base: base, pageID: strings.TrimSpace(pageID), token: strings.TrimSpace(token),
		appSecret: strings.TrimSpace(appSecret), http: &http.Client{
			Timeout:       30 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}}
}

// Post is a published Page post.
type Post struct {
	// ID is the feed post id (<page id>_<post id>), which Delete takes.
	ID  string
	URL string
}

// PostPhoto publishes a photo post: Meta fetches imageURL, and caption is the
// post text.
func (c *Client) PostPhoto(ctx context.Context, imageURL, caption string) (Post, error) {
	form := url.Values{"url": {imageURL}, "caption": {caption}, "published": {"true"}}
	var out struct {
		ID     string `json:"id"`
		PostID string `json:"post_id"`
	}
	if err := c.do(ctx, http.MethodPost, "/"+url.PathEscape(c.pageID)+"/photos", form, &out); err != nil {
		return Post{}, err
	}
	id := out.PostID
	if id == "" {
		id = out.ID
	}
	if id == "" {
		return Post{}, errors.New("facebook returned no post id")
	}
	return Post{ID: id, URL: "https://www.facebook.com/" + url.PathEscape(id)}, nil
}

// Delete removes a post. ErrGone when it was already deleted.
func (c *Client) Delete(ctx context.Context, id string) error {
	var out struct {
		Success bool `json:"success"`
	}
	if err := c.do(ctx, http.MethodDelete, "/"+url.PathEscape(id), url.Values{}, &out); err != nil {
		return err
	}
	if !out.Success {
		return errors.New("facebook did not confirm the deletion")
	}
	return nil
}

// apiError is a Graph API error. Its message is Meta's, never the request.
type apiError struct {
	Status  int
	Code    int
	Subcode int
	Message string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("facebook status %d (code %d/%d): %s", e.Status, e.Code, e.Subcode, e.Message)
}

func (c *Client) do(ctx context.Context, method, path string, form url.Values, dst any) error {
	if c.appSecret != "" {
		mac := hmac.New(sha256.New, []byte(c.appSecret))
		mac.Write([]byte(c.token))
		form.Set("appsecret_proof", hex.EncodeToString(mac.Sum(nil)))
	}
	endpoint := c.base + "/" + GraphVersion + path
	var body io.Reader
	if method == http.MethodDelete {
		endpoint += "?" + form.Encode()
	} else {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return c.redact(err)
	}
	// The token goes in a header, never the URL, so it can't reach a log line.
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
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
			Error struct {
				Message string `json:"message"`
				Code    int    `json:"code"`
				Subcode int    `json:"error_subcode"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &e)
		ae := &apiError{Status: resp.StatusCode, Code: e.Error.Code, Subcode: e.Error.Subcode, Message: c.clean(e.Error.Message)}
		// Code 100 subcode 33: the object doesn't exist (or was deleted).
		if resp.StatusCode == http.StatusNotFound || (ae.Code == 100 && ae.Subcode == 33) {
			return fmt.Errorf("%w: %w", ErrGone, ae)
		}
		return ae
	}
	if dst == nil {
		return nil
	}
	return json.NewDecoder(bytes.NewReader(raw)).Decode(dst)
}

// clean keeps the token and secret out of a message and bounds its length.
func (c *Client) clean(s string) string {
	for _, secret := range []string{c.token, c.appSecret} {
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
