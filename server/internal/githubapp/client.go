// Package githubapp is a small client for the GitHub App Product Exit uses to
// read repository statistics and to check repository transfers. It asks only
// for metadata, contents (to see whether workflow files exist) and
// administration (to read collaborator permissions). Source code is never
// read or stored.
package githubapp

import (
	"context"
	"crypto/hmac"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	// DefaultAPIBase is GitHub's REST API.
	DefaultAPIBase = "https://api.github.com"
	// DefaultWebBase is where OAuth and the app installation page live.
	DefaultWebBase = "https://github.com"
)

// Config holds the app's credentials.
type Config struct {
	AppID        string
	PrivateKey   string // PEM; "\n" escapes and base64-wrapped PEM are accepted
	ClientID     string
	ClientSecret string
	APIBase      string
	WebBase      string
}

// Client talks to GitHub. Safe for concurrent use.
type Client struct {
	cfg  Config
	key  *rsa.PrivateKey
	http *http.Client
	now  func() time.Time

	mu     sync.Mutex
	tokens map[int64]cachedToken
}

type cachedToken struct {
	value   string
	expires time.Time
}

// APIError is a non-2xx answer from GitHub.
type APIError struct {
	Status int
	Body   string
}

func (e *APIError) Error() string { return fmt.Sprintf("github: status %d", e.Status) }

// IsNotFound reports whether err is a 404 (GitHub also uses it for "no access").
func IsNotFound(err error) bool {
	var a *APIError
	return errors.As(err, &a) && (a.Status == http.StatusNotFound || a.Status == http.StatusForbidden)
}

// IsGone reports whether err is a plain 404. Use it before forgetting
// something: IsNotFound also accepts a 403, which GitHub answers for a
// suspended installation or a rate limit.
func IsGone(err error) bool {
	var a *APIError
	return errors.As(err, &a) && a.Status == http.StatusNotFound
}

// New creates a Client. It fails when the private key can't be parsed.
func New(cfg Config) (*Client, error) {
	if cfg.APIBase == "" {
		cfg.APIBase = DefaultAPIBase
	}
	if cfg.WebBase == "" {
		cfg.WebBase = DefaultWebBase
	}
	cfg.APIBase, cfg.WebBase = strings.TrimRight(cfg.APIBase, "/"), strings.TrimRight(cfg.WebBase, "/")
	key, err := parseKey(cfg.PrivateKey)
	if err != nil {
		return nil, err
	}
	return &Client{cfg: cfg, key: key, http: &http.Client{Timeout: 20 * time.Second}, now: time.Now, tokens: map[int64]cachedToken{}}, nil
}

// WebBase returns the site that hosts OAuth and the install page.
func (c *Client) WebBase() string { return c.cfg.WebBase }

// OAuthConfigured reports whether a client id and secret are set.
func (c *Client) OAuthConfigured() bool { return c.cfg.ClientID != "" && c.cfg.ClientSecret != "" }

func parseKey(raw string) (*rsa.PrivateKey, error) {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, `\n`, "\n"))
	if raw == "" {
		return nil, errors.New("github: private key is empty")
	}
	if !strings.Contains(raw, "-----BEGIN") {
		dec, err := base64.StdEncoding.DecodeString(raw)
		if err != nil {
			return nil, errors.New("github: private key is not PEM")
		}
		raw = string(dec)
	}
	block, _ := pem.Decode([]byte(raw))
	if block == nil {
		return nil, errors.New("github: private key is not PEM")
	}
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return k, nil
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, errors.New("github: unreadable private key")
	}
	rk, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("github: private key is not RSA")
	}
	return rk, nil
}

func (c *Client) appJWT() (string, error) {
	now := c.now()
	return jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.RegisteredClaims{
		Issuer:    c.cfg.AppID,
		IssuedAt:  jwt.NewNumericDate(now.Add(-time.Minute)),
		ExpiresAt: jwt.NewNumericDate(now.Add(8 * time.Minute)),
	}).SignedString(c.key)
}

func (c *Client) do(ctx context.Context, method, url, token string, body io.Reader, out any) (http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "productexit")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		b := string(raw)
		if len(b) > 200 {
			b = b[:200]
		}
		return resp.Header, &APIError{Status: resp.StatusCode, Body: b}
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.Header, err
		}
	}
	return resp.Header, nil
}

func (c *Client) appGet(ctx context.Context, path string, out any) error {
	tok, err := c.appJWT()
	if err != nil {
		return err
	}
	_, err = c.do(ctx, http.MethodGet, c.cfg.APIBase+path, tok, nil, out)
	return err
}

// InstallationToken returns a short-lived token for one installation.
func (c *Client) InstallationToken(ctx context.Context, installationID int64) (string, error) {
	c.mu.Lock()
	t, ok := c.tokens[installationID]
	c.mu.Unlock()
	if ok && c.now().Add(2*time.Minute).Before(t.expires) {
		return t.value, nil
	}
	jwtTok, err := c.appJWT()
	if err != nil {
		return "", err
	}
	var out struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	_, err = c.do(ctx, http.MethodPost, fmt.Sprintf("%s/app/installations/%d/access_tokens", c.cfg.APIBase, installationID), jwtTok, nil, &out)
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	c.tokens[installationID] = cachedToken{out.Token, out.ExpiresAt}
	c.mu.Unlock()
	return out.Token, nil
}

// Installation is a GitHub App installation.
type Installation struct {
	ID           int64  `json:"id"`
	AccountLogin string `json:"-"`
	AccountType  string `json:"-"`
}

// GetInstallation reads an installation as the app.
func (c *Client) GetInstallation(ctx context.Context, id int64) (Installation, error) {
	var out struct {
		ID      int64 `json:"id"`
		Account struct {
			Login string `json:"login"`
			Type  string `json:"type"`
		} `json:"account"`
	}
	if err := c.appGet(ctx, fmt.Sprintf("/app/installations/%d", id), &out); err != nil {
		return Installation{}, err
	}
	return Installation{ID: out.ID, AccountLogin: out.Account.Login, AccountType: out.Account.Type}, nil
}

// DeleteInstallation uninstalls the app from an account.
func (c *Client) DeleteInstallation(ctx context.Context, id int64) error {
	tok, err := c.appJWT()
	if err != nil {
		return err
	}
	_, err = c.do(ctx, http.MethodDelete, fmt.Sprintf("%s/app/installations/%d", c.cfg.APIBase, id), tok, nil, nil)
	return err
}

// ExchangeCode trades an OAuth code for a user token. The token is for
// immediate use and must not be stored.
func (c *Client) ExchangeCode(ctx context.Context, code string) (string, error) {
	form := url.Values{"client_id": {c.cfg.ClientID}, "client_secret": {c.cfg.ClientSecret}, "code": {code}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.WebBase+"/login/oauth/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "productexit")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	var out struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK || out.AccessToken == "" {
		return "", &APIError{Status: http.StatusBadRequest, Body: out.Error}
	}
	return out.AccessToken, nil
}

// AuthorizeURL is where a user proves their GitHub account.
func (c *Client) AuthorizeURL(state, redirectURI string) string {
	q := url.Values{"client_id": {c.cfg.ClientID}, "state": {state}, "redirect_uri": {redirectURI}}
	return c.cfg.WebBase + "/login/oauth/authorize?" + q.Encode()
}

// User is a GitHub account.
type User struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
}

// CurrentUser reads the account behind a user token.
func (c *Client) CurrentUser(ctx context.Context, userToken string) (User, error) {
	var u User
	_, err := c.do(ctx, http.MethodGet, c.cfg.APIBase+"/user", userToken, nil, &u)
	return u, err
}

// UserInstallationIDs lists the installations a user token can see.
func (c *Client) UserInstallationIDs(ctx context.Context, userToken string) ([]int64, error) {
	var out struct {
		Installations []struct {
			ID int64 `json:"id"`
		} `json:"installations"`
	}
	if _, err := c.do(ctx, http.MethodGet, c.cfg.APIBase+"/user/installations?per_page=100", userToken, nil, &out); err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(out.Installations))
	for _, i := range out.Installations {
		ids = append(ids, i.ID)
	}
	return ids, nil
}

// Repo is the part of a repository Product Exit reads.
type Repo struct {
	ID        int64     `json:"id"`
	FullName  string    `json:"full_name"`
	Private   bool      `json:"private"`
	CreatedAt time.Time `json:"created_at"`
	// OpenIssues includes open pull requests, as GitHub counts them.
	OpenIssues int `json:"open_issues_count"`
	Owner      struct {
		Login string `json:"login"`
		Type  string `json:"type"`
	} `json:"owner"`
}

// InstallationRepos lists the repositories an installation can see.
func (c *Client) InstallationRepos(ctx context.Context, token string) ([]Repo, error) {
	var all []Repo
	for page := 1; page <= 10; page++ {
		var out struct {
			Repositories []Repo `json:"repositories"`
		}
		if _, err := c.do(ctx, http.MethodGet, fmt.Sprintf("%s/installation/repositories?per_page=100&page=%d", c.cfg.APIBase, page), token, nil, &out); err != nil {
			return nil, err
		}
		all = append(all, out.Repositories...)
		if len(out.Repositories) < 100 {
			break
		}
	}
	return all, nil
}

// RepoByID reads a repository by its numeric id, which survives renames and
// transfers. token may be empty for public repositories.
func (c *Client) RepoByID(ctx context.Context, token string, id int64) (Repo, error) {
	var r Repo
	_, err := c.do(ctx, http.MethodGet, fmt.Sprintf("%s/repositories/%d", c.cfg.APIBase, id), token, nil, &r)
	return r, err
}

// Languages returns bytes of code per language.
func (c *Client) Languages(ctx context.Context, token, fullName string) (map[string]int64, error) {
	out := map[string]int64{}
	_, err := c.do(ctx, http.MethodGet, fmt.Sprintf("%s/repos/%s/languages", c.cfg.APIBase, fullName), token, nil, &out)
	return out, err
}

var lastPage = regexp.MustCompile(`[?&]page=(\d+)[^>]*>;\s*rel="last"`)

// countList counts a list endpoint by asking for one item per page and
// reading the last page number from the Link header.
func (c *Client) countList(ctx context.Context, token, path string) (int, []byte, error) {
	var raw json.RawMessage
	hdr, err := c.do(ctx, http.MethodGet, c.cfg.APIBase+path, token, nil, &raw)
	if err != nil {
		return 0, nil, err
	}
	if m := lastPage.FindStringSubmatch(hdr.Get("Link")); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n, raw, nil
	}
	var items []json.RawMessage
	_ = json.Unmarshal(raw, &items)
	return len(items), raw, nil
}

// Commits counts commits since a time on the default branch. An empty
// repository (409) has none.
func (c *Client) Commits(ctx context.Context, token, fullName string, since time.Time) (int, error) {
	q := "?per_page=1"
	if !since.IsZero() {
		q += "&since=" + url.QueryEscape(since.UTC().Format(time.RFC3339))
	}
	n, _, err := c.countList(ctx, token, "/repos/"+fullName+"/commits"+q)
	var a *APIError
	if errors.As(err, &a) && a.Status == http.StatusConflict {
		return 0, nil
	}
	return n, err
}

// LastCommit returns the date of the newest commit, or the zero time.
func (c *Client) LastCommit(ctx context.Context, token, fullName string) (time.Time, error) {
	var out []struct {
		Commit struct {
			Committer struct {
				Date time.Time `json:"date"`
			} `json:"committer"`
		} `json:"commit"`
	}
	_, err := c.do(ctx, http.MethodGet, c.cfg.APIBase+"/repos/"+fullName+"/commits?per_page=1", token, nil, &out)
	var a *APIError
	if errors.As(err, &a) && a.Status == http.StatusConflict {
		return time.Time{}, nil
	}
	if err != nil || len(out) == 0 {
		return time.Time{}, err
	}
	return out[0].Commit.Committer.Date, nil
}

// Contributors counts contributors, including anonymous ones. known is false
// for a repository whose history is too large for GitHub to list them.
func (c *Client) Contributors(ctx context.Context, token, fullName string) (n int, known bool, err error) {
	n, _, err = c.countList(ctx, token, "/repos/"+fullName+"/contributors?per_page=1&anon=1")
	var a *APIError
	if errors.As(err, &a) {
		switch {
		case a.Status == http.StatusNoContent:
			return 0, true, nil
		case a.Status == http.StatusForbidden && strings.Contains(a.Body, "too large to list contributors"):
			return 0, false, nil
		}
	}
	return n, err == nil, err
}

// HasWorkflows reports whether the repository has GitHub Actions workflow
// files. Only the directory listing is read.
func (c *Client) HasWorkflows(ctx context.Context, token, fullName string) (bool, error) {
	var out []struct {
		Name string `json:"name"`
	}
	_, err := c.do(ctx, http.MethodGet, c.cfg.APIBase+"/repos/"+fullName+"/contents/.github/workflows", token, nil, &out)
	var a *APIError
	if errors.As(err, &a) && a.Status == http.StatusNotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, f := range out {
		if strings.HasSuffix(f.Name, ".yml") || strings.HasSuffix(f.Name, ".yaml") {
			return true, nil
		}
	}
	return false, nil
}

// CollaboratorPermission returns a user's permission on a repository
// ("admin", "write", "read", "none"), or "" when it can't be read.
func (c *Client) CollaboratorPermission(ctx context.Context, token, fullName, login string) (string, error) {
	var out struct {
		Permission string `json:"permission"`
	}
	_, err := c.do(ctx, http.MethodGet, fmt.Sprintf("%s/repos/%s/collaborators/%s/permission", c.cfg.APIBase, fullName, url.PathEscape(login)), token, nil, &out)
	if IsNotFound(err) {
		return "", nil
	}
	return out.Permission, err
}

// ValidSignature checks an X-Hub-Signature-256 header.
func ValidSignature(secret, header string, body []byte) bool {
	const prefix = "sha256="
	if secret == "" || !strings.HasPrefix(header, prefix) {
		return false
	}
	got, err := hex.DecodeString(strings.TrimPrefix(header, prefix))
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hmac.Equal(got, mac.Sum(nil))
}

// WebhookEvent is the part of an installation webhook Product Exit uses.
type WebhookEvent struct {
	Action       string `json:"action"`
	Installation struct {
		ID int64 `json:"id"`
	} `json:"installation"`
	RepositoriesRemoved []struct {
		ID int64 `json:"id"`
	} `json:"repositories_removed"`
}

// ParseWebhook reads an installation or installation_repositories payload.
func ParseWebhook(body []byte) (WebhookEvent, error) {
	var ev WebhookEvent
	return ev, json.Unmarshal(body, &ev)
}
