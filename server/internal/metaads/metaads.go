// Package metaads is a small client for the Meta Marketing API (Graph API),
// used to run paid listing boosts from Product Exit's own ad account (epic 32
// phase C). It only ever acts on that one ad account and Page.
//
// Every call carries appsecret_proof and sends the system user token in the
// Authorization header, never the URL. Errors carry Meta's message with the
// token, secret and proof redacted. Rate limiting (error codes 4, 17, 32, 613,
// 80000-80014, and the x-business-use-case-usage / x-ad-account-usage headers)
// comes back as a *ThrottleError: callers leave the work for a later tick and
// never count it as a failure.
package metaads

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/productexit/productexit/server/internal/facebookpage"
)

// GraphVersion is the Graph API version, shared with the Page client so the
// two never drift apart.
const GraphVersion = facebookpage.GraphVersion

// DefaultBase is Meta's Graph API host.
const DefaultBase = facebookpage.DefaultBase

// ErrNotFound means the object doesn't exist (or no longer does).
var ErrNotFound = errors.New("meta object not found")

// ThrottleError means Meta is rate limiting us. Wait RetryAfter before calling again.
type ThrottleError struct {
	RetryAfter time.Duration
	Code       int
	Message    string
}

func (e *ThrottleError) Error() string {
	return fmt.Sprintf("meta rate limit (code %d), retry after %s: %s", e.Code, e.RetryAfter, e.Message)
}

// IsThrottle reports whether err is a rate limit, and how long to wait.
func IsThrottle(err error) (time.Duration, bool) {
	var te *ThrottleError
	if errors.As(err, &te) {
		return te.RetryAfter, true
	}
	return 0, false
}

// APIError is any other Graph API error. Message is Meta's, redacted.
type APIError struct {
	Status    int
	Code      int
	Subcode   int
	Message   string
	Transient bool
}

func (e *APIError) Error() string {
	return fmt.Sprintf("meta status %d (code %d/%d): %s", e.Status, e.Code, e.Subcode, e.Message)
}

// IsAuth reports whether err means the token is invalid or lacks permission
// (code 190, or 10/200-299 permission errors).
func IsAuth(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && (ae.Code == 190 || ae.Code == 10 || (ae.Code >= 200 && ae.Code < 300))
}

// throttleCodes are Meta's rate-limit error codes: app (4), user (17), page
// (32), API-specific (613) and the business use case limits (80000-80014,
// 80004 for ads management).
func throttleCode(code int) bool {
	return code == 4 || code == 17 || code == 32 || code == 613 || (code >= 80000 && code <= 80014)
}

// Throttle remembers, across clients, until when Meta asked us to wait. One
// is shared by every client the service builds.
type Throttle struct {
	mu    sync.Mutex
	until time.Time
	Now   func() time.Time
}

func (t *Throttle) now() time.Time {
	if t.Now != nil {
		return t.Now()
	}
	return time.Now()
}

// Until is the time before which no call is made.
func (t *Throttle) Until() time.Time {
	if t == nil {
		return time.Time{}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.until
}

func (t *Throttle) wait() time.Duration {
	if t == nil {
		return 0
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.until.Sub(t.now())
}

func (t *Throttle) hold(d time.Duration) {
	if t == nil || d <= 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if u := t.now().Add(d); u.After(t.until) {
		t.until = u
	}
}

// defaultThrottleWait is used when Meta doesn't say how long to wait.
const defaultThrottleWait = 5 * time.Minute

// Config builds a Client. AccountID may be given with or without "act_".
type Config struct {
	Base      string
	AccountID string
	Token     string
	AppSecret string
	Throttle  *Throttle
	HTTP      *http.Client
}

// Client talks to the Marketing API as Product Exit's system user. Safe for
// concurrent use.
type Client struct {
	base      string
	account   string // digits only
	token     string
	appSecret string
	proof     string
	throttle  *Throttle
	http      *http.Client
}

// New builds a Client. An empty base is Meta's API.
func New(cfg Config) *Client {
	base := strings.TrimRight(strings.TrimSpace(cfg.Base), "/")
	if base == "" {
		base = DefaultBase
	}
	hc := cfg.HTTP
	if hc == nil {
		hc = &http.Client{
			Timeout:       60 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	token, secret := strings.TrimSpace(cfg.Token), strings.TrimSpace(cfg.AppSecret)
	return &Client{base: base, account: AccountDigits(cfg.AccountID), token: token, appSecret: secret,
		proof: facebookpage.AppSecretProof(token, secret), throttle: cfg.Throttle, http: hc}
}

// AccountDigits strips "act_" and spaces from an ad account id.
func AccountDigits(id string) string {
	return strings.TrimPrefix(strings.TrimSpace(id), "act_")
}

func (c *Client) act() string { return "/act_" + url.PathEscape(c.account) }

func (c *Client) clean(s string) string {
	return facebookpage.Redact(s, c.token, c.appSecret, c.proof)
}

func (c *Client) redact(err error) error { return errors.New(c.clean(err.Error())) }

// do calls the Graph API. GET sends params in the query; POST as a form.
func (c *Client) do(ctx context.Context, method, path string, params url.Values, dst any) error {
	if w := c.throttle.wait(); w > 0 {
		return &ThrottleError{RetryAfter: w, Message: "waiting out an earlier rate limit"}
	}
	if params == nil {
		params = url.Values{}
	}
	params.Set("appsecret_proof", c.proof)
	endpoint := c.base + "/" + GraphVersion + path
	var body io.Reader
	if method == http.MethodGet {
		endpoint += "?" + params.Encode()
	} else {
		body = strings.NewReader(params.Encode())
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
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return c.redact(err)
	}
	usageWait := usageThrottle(resp.Header)
	c.throttle.hold(usageWait)
	if resp.StatusCode/100 != 2 {
		var e struct {
			Error struct {
				Message     string `json:"message"`
				Code        int    `json:"code"`
				Subcode     int    `json:"error_subcode"`
				IsTransient bool   `json:"is_transient"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &e)
		msg := c.clean(e.Error.Message)
		if throttleCode(e.Error.Code) || resp.StatusCode == http.StatusTooManyRequests {
			wait := max(usageWait, defaultThrottleWait)
			c.throttle.hold(wait)
			return &ThrottleError{RetryAfter: wait, Code: e.Error.Code, Message: msg}
		}
		ae := &APIError{Status: resp.StatusCode, Code: e.Error.Code, Subcode: e.Error.Subcode, Message: msg, Transient: e.Error.IsTransient}
		if resp.StatusCode == http.StatusNotFound || (ae.Code == 100 && ae.Subcode == 33) {
			return fmt.Errorf("%w: %w", ErrNotFound, ae)
		}
		return ae
	}
	if dst == nil {
		return nil
	}
	if err := json.NewDecoder(bytes.NewReader(raw)).Decode(dst); err != nil {
		return fmt.Errorf("meta: unreadable response: %w", err)
	}
	return nil
}

// usageThrottle reads the usage headers. Meta sends them on every response;
// when a limit is (nearly) reached it says how long until access returns.
// Above 95% of any limit we stop early rather than wait for the error.
func usageThrottle(h http.Header) time.Duration {
	var wait time.Duration
	near := func(pcts ...float64) bool {
		for _, p := range pcts {
			if p >= 95 {
				return true
			}
		}
		return false
	}
	if raw := h.Get("X-Business-Use-Case-Usage"); raw != "" {
		var usage map[string][]struct {
			CallCount    float64 `json:"call_count"`
			TotalCPUTime float64 `json:"total_cputime"`
			TotalTime    float64 `json:"total_time"`
			Regain       float64 `json:"estimated_time_to_regain_access"` // minutes
		}
		if json.Unmarshal([]byte(raw), &usage) == nil {
			for _, list := range usage {
				for _, u := range list {
					d := time.Duration(u.Regain * float64(time.Minute))
					if d <= 0 && near(u.CallCount, u.TotalCPUTime, u.TotalTime) {
						d = defaultThrottleWait
					}
					wait = max(wait, d)
				}
			}
		}
	}
	if raw := h.Get("X-Ad-Account-Usage"); raw != "" {
		var u struct {
			Util  float64 `json:"acc_id_util_pct"`
			Reset float64 `json:"reset_time_duration"` // seconds
		}
		if json.Unmarshal([]byte(raw), &u) == nil && near(u.Util) {
			wait = max(wait, max(time.Duration(u.Reset*float64(time.Second)), time.Minute))
		}
	}
	return wait
}

func jsonParam(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // only our own plain values are encoded
	}
	return string(b)
}

type idResponse struct {
	ID string `json:"id"`
}

func (c *Client) create(ctx context.Context, edge string, params url.Values) (string, error) {
	var out idResponse
	if err := c.do(ctx, http.MethodPost, c.act()+"/"+edge, params, &out); err != nil {
		return "", err
	}
	if out.ID == "" {
		return "", errors.New("meta returned no id for the new " + edge)
	}
	return out.ID, nil
}

// --- Images ---

// UploadImage uploads a PNG to the ad account's image library and returns its
// hash. The hash depends only on the bytes, so uploading twice is harmless.
func (c *Client) UploadImage(ctx context.Context, png []byte) (string, error) {
	var out struct {
		Images map[string]struct {
			Hash string `json:"hash"`
		} `json:"images"`
	}
	params := url.Values{"bytes": {base64.StdEncoding.EncodeToString(png)}}
	if err := c.do(ctx, http.MethodPost, c.act()+"/adimages", params, &out); err != nil {
		return "", err
	}
	for _, img := range out.Images {
		if img.Hash != "" {
			return img.Hash, nil
		}
	}
	return "", errors.New("meta returned no image hash")
}

// --- Lookup by name (idempotent retries) ---

// Edge is a kind of ad object under the account.
type Edge string

// The edges FindByName searches.
const (
	Campaigns Edge = "campaigns"
	AdSets    Edge = "adsets"
	Creatives Edge = "adcreatives"
	Ads       Edge = "ads"
)

// nameFilterField is the filtering field for an object's name on each edge.
// The ad creatives edge has no filtering, so it is searched page by page.
var nameFilterField = map[Edge]string{Campaigns: "campaign.name", AdSets: "adset.name", Ads: "ad.name"}

// findMaxPages bounds a name search (100 objects a page).
const findMaxPages = 50

// FindByName returns the id of the object with exactly this name in the ad
// account, or "" when there is none. A retry after a lost response finds the
// object the first attempt made instead of making a second. The name is
// compared here as well, and every page is read, so a filter Meta ignores (or
// an edge without one) costs pages, never a duplicate.
func (c *Client) FindByName(ctx context.Context, edge Edge, name string) (string, error) {
	params := url.Values{"fields": {"id,name"}, "limit": {"100"}}
	if field := nameFilterField[edge]; field != "" {
		params.Set("filtering", jsonParam([]map[string]any{{"field": field, "operator": "EQUAL", "value": name}}))
	}
	// Archived and deleted objects are excluded by default; paused ones are not.
	for page := 0; page < findMaxPages; page++ {
		var out struct {
			Data []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"data"`
			Paging struct {
				Cursors struct {
					After string `json:"after"`
				} `json:"cursors"`
				Next string `json:"next"`
			} `json:"paging"`
		}
		if err := c.do(ctx, http.MethodGet, c.act()+"/"+string(edge), params, &out); err != nil {
			return "", err
		}
		for _, o := range out.Data {
			if o.Name == name && o.ID != "" {
				return o.ID, nil
			}
		}
		if out.Paging.Next == "" || out.Paging.Cursors.After == "" {
			return "", nil
		}
		params.Set("after", out.Paging.Cursors.After)
	}
	return "", fmt.Errorf("meta: more than %d pages of %s to search", findMaxPages, edge)
}

// --- Create ---

// CampaignSpec is a traffic campaign. It is always created paused.
type CampaignSpec struct {
	Name string
	// SpecialAdCategory is "" for none, or e.g. FINANCIAL_PRODUCTS_SERVICES.
	SpecialAdCategory string
	// Countries is special_ad_category_country, sent only with a category.
	Countries []string
}

// CreateCampaign creates a paused OUTCOME_TRAFFIC campaign.
func (c *Client) CreateCampaign(ctx context.Context, s CampaignSpec) (string, error) {
	cats := []string{}
	if s.SpecialAdCategory != "" {
		cats = append(cats, s.SpecialAdCategory)
	}
	params := url.Values{
		"name":                  {s.Name},
		"objective":             {"OUTCOME_TRAFFIC"},
		"status":                {"PAUSED"},
		"special_ad_categories": {jsonParam(cats)},
		"buying_type":           {"AUCTION"},
		// Budgets live on the ad set (lifetime budget), not the campaign.
		"is_adset_budget_sharing_enabled": {"false"},
	}
	if s.SpecialAdCategory != "" && len(s.Countries) > 0 {
		params.Set("special_ad_category_country", jsonParam(s.Countries))
	}
	return c.create(ctx, "campaigns", params)
}

// Interest is a detailed-targeting interest.
type Interest struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Targeting is who the ad set reaches.
type Targeting struct {
	Countries []string
	AgeMin    int // 0 leaves Meta's default
	Interests []Interest
}

func (t Targeting) param() string {
	spec := map[string]any{"geo_locations": map[string]any{"countries": t.Countries}}
	if t.AgeMin > 0 {
		spec["age_min"] = t.AgeMin
	}
	if len(t.Interests) > 0 {
		spec["flexible_spec"] = []map[string]any{{"interests": t.Interests}}
	}
	// Advantage+ audience off: the countries (sanctions screened), age and
	// interests are hard limits, not suggestions Meta may widen.
	spec["targeting_automation"] = map[string]any{"advantage_audience": 0}
	// Placements are automatic: no publisher_platforms means all of them.
	return jsonParam(spec)
}

// AdSetSpec is a link-click ad set with a lifetime budget.
type AdSetSpec struct {
	Name       string
	CampaignID string
	// LifetimeBudgetCents is in the ad account's currency's minor unit.
	LifetimeBudgetCents int64
	Start, End          time.Time
	Targeting           Targeting
}

// CreateAdSet creates a paused ad set that Meta itself stops at End or when
// the lifetime budget is spent.
func (c *Client) CreateAdSet(ctx context.Context, s AdSetSpec) (string, error) {
	params := url.Values{
		"name":              {s.Name},
		"campaign_id":       {s.CampaignID},
		"lifetime_budget":   {strconv.FormatInt(s.LifetimeBudgetCents, 10)},
		"start_time":        {s.Start.UTC().Format(time.RFC3339)},
		"end_time":          {s.End.UTC().Format(time.RFC3339)},
		"optimization_goal": {"LINK_CLICKS"},
		"billing_event":     {"IMPRESSIONS"},
		"bid_strategy":      {"LOWEST_COST_WITHOUT_CAP"},
		"destination_type":  {"WEBSITE"},
		"targeting":         {s.Targeting.param()},
		"status":            {"PAUSED"},
	}
	return c.create(ctx, "adsets", params)
}

// CreativeSpec is a link ad with one image for feeds and one for stories.
type CreativeSpec struct {
	Name           string
	PageID         string
	InstagramActor string // optional
	LinkURL        string
	Headline       string
	PrimaryText    string
	Description    string
	SquareHash     string // feeds
	VerticalHash   string // stories and reels
}

// CreateCreative creates the ad creative, using placement asset
// customisation: the vertical image in Facebook and Instagram stories and
// reels, the square one everywhere else. The call to action is Learn More.
func (c *Client) CreateCreative(ctx context.Context, s CreativeSpec) (string, error) {
	story := map[string]any{"page_id": s.PageID}
	if s.InstagramActor != "" {
		story["instagram_user_id"] = s.InstagramActor
	}
	text := func(v string) []map[string]string {
		if v == "" {
			return []map[string]string{}
		}
		return []map[string]string{{"text": v}}
	}
	feed := map[string]any{
		"images": []map[string]any{
			{"hash": s.SquareHash, "adlabels": []map[string]string{{"name": "pe_square"}}},
			{"hash": s.VerticalHash, "adlabels": []map[string]string{{"name": "pe_vertical"}}},
		},
		"bodies":               text(s.PrimaryText),
		"titles":               text(s.Headline),
		"descriptions":         text(s.Description),
		"link_urls":            []map[string]string{{"website_url": s.LinkURL}},
		"call_to_action_types": []string{"LEARN_MORE"},
		"ad_formats":           []string{"SINGLE_IMAGE"},
		"optimization_type":    "PLACEMENT",
		"asset_customization_rules": []map[string]any{
			{
				// Full-screen vertical placements only: Facebook and Instagram
				// stories and reels. Audience Network and Messenger are left to
				// the square rule (they have no 9:16 story slot of their own).
				"customization_spec": map[string]any{
					"publisher_platforms": []string{"facebook", "instagram"},
					"facebook_positions":  []string{"story", "facebook_reels"},
					"instagram_positions": []string{"story", "reels"},
				},
				"image_label": map[string]string{"name": "pe_vertical"},
				"priority":    1,
			},
			{
				// Everything else (feeds, right column, search…) gets the square image.
				"customization_spec": map[string]any{},
				"image_label":        map[string]string{"name": "pe_square"},
				"priority":           2,
			},
		},
	}
	params := url.Values{
		"name":              {s.Name},
		"object_story_spec": {jsonParam(story)},
		"asset_feed_spec":   {jsonParam(feed)},
	}
	return c.create(ctx, "adcreatives", params)
}

// AdSpec is one ad in an ad set.
type AdSpec struct {
	Name       string
	AdSetID    string
	CreativeID string
}

// CreateAd creates a paused ad.
func (c *Client) CreateAd(ctx context.Context, s AdSpec) (string, error) {
	params := url.Values{
		"name":     {s.Name},
		"adset_id": {s.AdSetID},
		"creative": {jsonParam(map[string]string{"creative_id": s.CreativeID})},
		"status":   {"PAUSED"},
	}
	return c.create(ctx, "ads", params)
}

// --- Update ---

// Configured statuses SetStatus accepts.
const (
	StatusActive = "ACTIVE"
	StatusPaused = "PAUSED"
)

func (c *Client) update(ctx context.Context, id string, params url.Values) error {
	var out struct {
		Success bool `json:"success"`
	}
	if err := c.do(ctx, http.MethodPost, "/"+url.PathEscape(id), params, &out); err != nil {
		return err
	}
	if !out.Success {
		return errors.New("meta did not confirm the update")
	}
	return nil
}

// SetStatus sets an object's configured status (ACTIVE or PAUSED).
func (c *Client) SetStatus(ctx context.Context, id, status string) error {
	if status != StatusActive && status != StatusPaused {
		return fmt.Errorf("meta: unsupported status %q", status)
	}
	return c.update(ctx, id, url.Values{"status": {status}})
}

// SetEndTime moves an ad set's end.
func (c *Client) SetEndTime(ctx context.Context, adSetID string, end time.Time) error {
	return c.update(ctx, adSetID, url.Values{"end_time": {end.UTC().Format(time.RFC3339)}})
}

// --- Read ---

// InsightDay is one day of delivery. Spend is in cents of the account currency.
type InsightDay struct {
	Day         string // YYYY-MM-DD, the ad account's time zone
	Impressions int64
	Reach       int64
	// Clicks are link clicks (inline_link_clicks): clicks that go to the
	// listing, not likes, expands or profile taps.
	Clicks     int64
	SpendCents int64
}

type insightRow struct {
	DateStart   string `json:"date_start"`
	Impressions string `json:"impressions"`
	Reach       string `json:"reach"`
	LinkClicks  string `json:"inline_link_clicks"`
	Spend       string `json:"spend"`
}

// insightFields are the figures read from insights.
const insightFields = "impressions,reach,inline_link_clicks,spend"

func (r insightRow) parse() (InsightDay, error) {
	d := InsightDay{Day: r.DateStart}
	var err error
	num := func(s string) int64 {
		if err != nil || s == "" {
			return 0
		}
		var n int64
		n, err = strconv.ParseInt(s, 10, 64)
		if err == nil && n < 0 {
			err = errors.New("negative count")
		}
		return n
	}
	d.Impressions, d.Reach, d.Clicks = num(r.Impressions), num(r.Reach), num(r.LinkClicks)
	if err != nil {
		return d, fmt.Errorf("meta insights for %s: %w", r.DateStart, err)
	}
	if d.SpendCents, err = ParseSpendCents(r.Spend); err != nil {
		return d, fmt.Errorf("meta insights for %s: %w", r.DateStart, err)
	}
	if _, perr := time.Parse("2006-01-02", d.Day); perr != nil {
		return d, fmt.Errorf("meta insights: bad date %q", d.Day)
	}
	return d, nil
}

// Insights returns daily delivery of an object (campaign, ad set or ad)
// between since and until, inclusive, oldest first. Days with no delivery
// are absent.
func (c *Client) Insights(ctx context.Context, objectID string, since, until time.Time) ([]InsightDay, error) {
	params := url.Values{
		"fields":         {insightFields},
		"time_increment": {"1"},
		"time_range":     {jsonParam(map[string]string{"since": since.Format("2006-01-02"), "until": until.Format("2006-01-02")})},
		"limit":          {"100"},
	}
	out := []InsightDay{}
	path := "/" + url.PathEscape(objectID) + "/insights"
	for page := 0; page < 10; page++ {
		var resp struct {
			Data   []insightRow `json:"data"`
			Paging struct {
				Cursors struct {
					After string `json:"after"`
				} `json:"cursors"`
				Next string `json:"next"`
			} `json:"paging"`
		}
		if err := c.do(ctx, http.MethodGet, path, params, &resp); err != nil {
			return nil, err
		}
		for _, r := range resp.Data {
			d, err := r.parse()
			if err != nil {
				return nil, err
			}
			out = append(out, d)
		}
		if resp.Paging.Next == "" || resp.Paging.Cursors.After == "" {
			break
		}
		params.Set("after", resp.Paging.Cursors.After)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Day < out[j].Day })
	return out, nil
}

// Lifetime returns an object's whole-life totals: reach doesn't add up across
// days, so the reach promise is measured against this figure.
func (c *Client) Lifetime(ctx context.Context, objectID string) (InsightDay, error) {
	params := url.Values{"fields": {insightFields}, "date_preset": {"maximum"}}
	var resp struct {
		Data []insightRow `json:"data"`
	}
	if err := c.do(ctx, http.MethodGet, "/"+url.PathEscape(objectID)+"/insights", params, &resp); err != nil {
		return InsightDay{}, err
	}
	if len(resp.Data) == 0 {
		return InsightDay{}, nil
	}
	r := resp.Data[0]
	if r.DateStart == "" {
		r.DateStart = "1970-01-01"
	}
	return r.parse()
}

// AdStatus is an ad's delivery and review state.
type AdStatus struct {
	EffectiveStatus  string // ACTIVE, PAUSED, PENDING_REVIEW, DISAPPROVED, CAMPAIGN_PAUSED, ADSET_PAUSED, IN_PROCESS, WITH_ISSUES…
	ConfiguredStatus string
	// Feedback is Meta's review feedback, flattened to "policy: text" lines.
	Feedback string
}

// Ad reads an ad's effective status and review feedback.
func (c *Client) Ad(ctx context.Context, adID string) (AdStatus, error) {
	var out struct {
		EffectiveStatus  string `json:"effective_status"`
		ConfiguredStatus string `json:"configured_status"`
		// {"global": {policy: text}, "placement_specific": {placement: {policy: text}}}
		Feedback map[string]json.RawMessage `json:"ad_review_feedback"`
	}
	params := url.Values{"fields": {"effective_status,configured_status,ad_review_feedback"}}
	if err := c.do(ctx, http.MethodGet, "/"+url.PathEscape(adID), params, &out); err != nil {
		return AdStatus{}, err
	}
	lines := reviewFeedbackLines(out.Feedback)
	sort.Strings(lines)
	fb := c.clean(strings.Join(lines, "\n"))
	if r := []rune(fb); len(r) > 1000 {
		fb = string(r[:1000])
	}
	return AdStatus{EffectiveStatus: out.EffectiveStatus, ConfiguredStatus: out.ConfiguredStatus, Feedback: fb}, nil
}

// reviewFeedbackLines flattens ad_review_feedback to "policy: text" lines
// (global) and "placement, policy: text" lines (placement_specific, one level
// deeper). A group in a shape we don't know is kept as a line, not dropped.
func reviewFeedbackLines(fb map[string]json.RawMessage) []string {
	var lines []string
	for group, raw := range fb {
		var flat map[string]string
		if json.Unmarshal(raw, &flat) == nil {
			for policy, text := range flat {
				lines = append(lines, policy+": "+text)
			}
			continue
		}
		var nested map[string]map[string]string
		if json.Unmarshal(raw, &nested) == nil {
			for placement, policies := range nested {
				for policy, text := range policies {
					lines = append(lines, placement+", "+policy+": "+text)
				}
			}
			continue
		}
		lines = append(lines, group+": "+string(raw))
	}
	return lines
}

// SearchInterests looks up detailed-targeting interests by name.
func (c *Client) SearchInterests(ctx context.Context, q string) ([]Interest, error) {
	params := url.Values{"type": {"adinterest"}, "q": {q}, "limit": {"10"}}
	var out struct {
		Data []struct {
			ID   json.RawMessage `json:"id"`
			Name string          `json:"name"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodGet, "/search", params, &out); err != nil {
		return nil, err
	}
	list := []Interest{}
	for _, d := range out.Data {
		id := strings.Trim(string(d.ID), `"`)
		if id != "" && d.Name != "" {
			list = append(list, Interest{ID: id, Name: d.Name})
		}
	}
	return list, nil
}

// Account is the ad account's state: status, currency and spending limit.
type Account struct {
	Status           int
	Currency         string
	AmountSpentCents int64
	// SpendCapCents is nil when no account spending limit is set.
	SpendCapCents *int64
}

// StatusText names an account_status code.
func (a Account) StatusText() string {
	switch a.Status {
	case 1:
		return "active"
	case 2:
		return "disabled"
	case 3:
		return "unsettled"
	case 7:
		return "pending risk review"
	case 8:
		return "pending settlement"
	case 9:
		return "in grace period"
	case 100:
		return "pending closure"
	case 101:
		return "closed"
	}
	return "status " + strconv.Itoa(a.Status)
}

// Active reports whether the account can run ads.
func (a Account) Active() bool { return a.Status == 1 }

// GetAccount reads the ad account's status, amount spent, spending limit and
// currency. amount_spent and spend_cap are strings in the currency's minor
// unit ("0" spend_cap means no limit).
func (c *Client) GetAccount(ctx context.Context) (Account, error) {
	var out struct {
		AccountStatus int    `json:"account_status"`
		AmountSpent   string `json:"amount_spent"`
		SpendCap      string `json:"spend_cap"`
		Currency      string `json:"currency"`
	}
	params := url.Values{"fields": {"account_status,amount_spent,spend_cap,currency"}}
	if err := c.do(ctx, http.MethodGet, c.act(), params, &out); err != nil {
		return Account{}, err
	}
	a := Account{Status: out.AccountStatus, Currency: strings.ToUpper(out.Currency)}
	if out.AmountSpent != "" {
		n, err := strconv.ParseInt(out.AmountSpent, 10, 64)
		if err != nil {
			return a, errors.New("meta: unreadable amount_spent")
		}
		a.AmountSpentCents = n
	}
	if out.SpendCap != "" && out.SpendCap != "0" {
		n, err := strconv.ParseInt(out.SpendCap, 10, 64)
		if err != nil {
			return a, errors.New("meta: unreadable spend_cap")
		}
		a.SpendCapCents = &n
	}
	return a, nil
}

// --- Money ---

var decimalRE = regexp.MustCompile(`^[0-9]{1,15}(\.[0-9]{1,12})?$`)

// ParseSpendCents turns Meta's spend ("12.34", "0.5", "100") into integer
// cents without floats. Fractions of a cent are dropped (rounded down): spend
// lowers the seller's reach and early-end refunds, so the seller gets the
// benefit, as with every other boost amount. "1234.567" is 123456. Anything
// that isn't a plain non-negative decimal is refused.
func ParseSpendCents(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	if !decimalRE.MatchString(s) {
		return 0, fmt.Errorf("meta: unreadable amount %q", s)
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return 0, fmt.Errorf("meta: unreadable amount %q", s)
	}
	r.Mul(r, big.NewRat(100, 1))
	cents := new(big.Int).Quo(r.Num(), r.Denom()) // truncates; r >= 0, so this rounds down
	if !cents.IsInt64() {
		return 0, fmt.Errorf("meta: amount %q out of range", s)
	}
	return cents.Int64(), nil
}

// AdsManagerURL links to an object in Ads Manager: level is campaigns, adsets or ads.
func AdsManagerURL(accountID, level, id string) string {
	key := map[string]string{"campaigns": "selected_campaign_ids", "adsets": "selected_adset_ids", "ads": "selected_ad_ids"}[level]
	if key == "" || id == "" {
		return ""
	}
	return "https://adsmanager.facebook.com/adsmanager/manage/" + level + "?act=" + url.QueryEscape(AccountDigits(accountID)) +
		"&" + key + "=" + url.QueryEscape(id)
}
