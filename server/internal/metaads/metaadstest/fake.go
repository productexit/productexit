// Package metaadstest is a fake Graph API for the Marketing API calls metaads
// makes. Tests use it to count creates, inject failures and lost responses,
// and drive review status and insights.
package metaadstest

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/productexit/productexit/server/internal/facebookpage"
)

// Object is one ad object the fake holds.
type Object struct {
	ID     string
	Edge   string // campaigns, adsets, adcreatives, ads
	Name   string
	Status string // configured status
	Params map[string]string
}

// Insight is a row the fake returns (strings, as Meta sends them). Clicks is
// inline_link_clicks; AllClicks, Meta's "clicks" (every click on the ad), is
// sent too so a client reading the wrong field is caught.
type Insight struct {
	Day, Impressions, Reach, Clicks, AllClicks, Spend string
}

type failure struct {
	code, status, times int
	lose                bool // perform the call, then answer 500 (a lost response)
}

// Fake is the server. Configure it before or between calls; it is safe for
// concurrent use.
type Fake struct {
	Server    *httptest.Server
	Token     string
	AppSecret string
	Account   string // digits

	mu       sync.Mutex
	nextID   int
	objects  map[string]*Object
	creates  map[string]int
	updates  []string // "<id> <param>=<value>"
	failures map[string]*failure
	// Effective is the effective_status reported for an ad id (default: its configured status).
	Effective map[string]string
	// Feedback is ad_review_feedback for an ad id: "global" maps a policy to
	// text; "placement_specific" maps a placement to policies.
	Feedback map[string]map[string]any
	// Daily and LifetimeRow are insights per object id.
	Daily       map[string][]Insight
	LifetimeRow map[string]Insight
	// Interests answers /search?type=adinterest by query.
	Interests map[string][]map[string]string
	// AccountJSON is GET /act_<id>'s body.
	AccountJSON map[string]any
	// Before, when set, runs before each call is handled, with the op name
	// (see Fail): a test changes the world mid-launch with it. It runs with
	// the fake's lock held, so it must not call the fake.
	Before func(op string)
	// Usage, when set, is sent as x-business-use-case-usage.
	Usage    string
	Problems []string
	Searches int
	Uploads  int
}

// New starts a fake for one account, token and app secret.
func New(t testing.TB, account, token, appSecret string) *Fake {
	f := &Fake{Token: token, AppSecret: appSecret, Account: account, objects: map[string]*Object{}, creates: map[string]int{},
		failures: map[string]*failure{}, Effective: map[string]string{}, Feedback: map[string]map[string]any{},
		Daily: map[string][]Insight{}, LifetimeRow: map[string]Insight{}, Interests: map[string][]map[string]string{},
		AccountJSON: map[string]any{"account_status": 1, "amount_spent": "12345", "spend_cap": "1000000", "currency": "USD"},
		nextID:      1000}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Server.Close)
	return f
}

// URL is the base URL to give the client.
func (f *Fake) URL() string { return f.Server.URL }

// Fail makes the next `times` calls of op fail with a Graph error code
// (17 for a rate limit, 100 for a plain error). ops: create:<edge>, upload,
// update, find:<edge>, insights, ad, search, account.
func (f *Fake) Fail(op string, code, times int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failures[op] = &failure{code: code, status: 400, times: times}
}

// Lose makes the next call of op succeed on the server but answer 500, as if
// the response were lost on the way back.
func (f *Fake) Lose(op string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failures[op] = &failure{lose: true, status: 500, times: 1}
}

// Creates counts successful creates on an edge.
func (f *Fake) Creates(edge string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.creates[edge]
}

// Get returns a copy of an object, or nil.
func (f *Fake) Get(id string) *Object {
	f.mu.Lock()
	defer f.mu.Unlock()
	if o, ok := f.objects[id]; ok {
		c := *o
		return &c
	}
	return nil
}

// ByEdge lists the objects on an edge.
func (f *Fake) ByEdge(edge string) []Object {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Object
	for _, o := range f.objects {
		if o.Edge == edge {
			out = append(out, *o)
		}
	}
	return out
}

// Updates lists the update calls made, as "<id> <param>=<value>".
func (f *Fake) Updates() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.updates...)
}

// SetEffective sets the effective status an ad reports.
func (f *Fake) SetEffective(adID, status string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Effective[adID] = status
}

// SetDaily sets an object's daily insights.
func (f *Fake) SetDaily(id string, rows []Insight, lifetime Insight) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Daily[id], f.LifetimeRow[id] = rows, lifetime
}

func (f *Fake) problem(format string, args ...any) {
	f.Problems = append(f.Problems, fmt.Sprintf(format, args...))
}

func writeErr(w http.ResponseWriter, status, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": msg, "code": code, "type": "OAuthException"}})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (f *Fake) serve(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<20)
	_ = r.ParseForm()
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+f.Token {
		f.problem("%s %s: bad Authorization header", r.Method, r.URL.Path)
		writeErr(w, 401, 190, "Invalid OAuth access token.")
		return
	}
	if strings.Contains(r.URL.RawQuery, f.Token) {
		f.problem("%s %s: token in the URL", r.Method, r.URL.Path)
	}
	if want := facebookpage.AppSecretProof(f.Token, f.AppSecret); r.Form.Get("appsecret_proof") != want {
		f.problem("%s %s: missing or wrong appsecret_proof", r.Method, r.URL.Path)
		writeErr(w, 400, 100, "appsecret_proof required")
		return
	}
	if f.Usage != "" {
		w.Header().Set("X-Business-Use-Case-Usage", f.Usage)
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 2 || !strings.HasPrefix(parts[0], "v") {
		writeErr(w, 404, 803, "unknown path")
		return
	}
	parts = parts[1:]
	act := "act_" + f.Account
	op, handle := f.route(r, parts, act)
	if handle == nil {
		writeErr(w, 404, 803, "unknown path "+r.URL.Path)
		return
	}
	if f.Before != nil {
		f.Before(op)
	}
	if fl := f.failures[op]; fl != nil && fl.times > 0 {
		fl.times--
		if fl.lose {
			handle(httptest.NewRecorder())
			writeErr(w, 500, 1, "connection reset")
			return
		}
		writeErr(w, fl.status, fl.code, "injected failure")
		return
	}
	handle(w)
}

func (f *Fake) route(r *http.Request, parts []string, act string) (string, func(http.ResponseWriter)) {
	get := r.Method == http.MethodGet
	switch {
	case len(parts) == 1 && parts[0] == act && get:
		return "account", func(w http.ResponseWriter) { writeJSON(w, f.AccountJSON) }
	case len(parts) == 1 && parts[0] == "search" && get:
		return "search", func(w http.ResponseWriter) {
			f.Searches++
			list := f.Interests[r.Form.Get("q")]
			if list == nil {
				list = []map[string]string{}
			}
			writeJSON(w, map[string]any{"data": list})
		}
	case len(parts) == 2 && parts[0] == act && parts[1] == "adimages" && !get:
		return "upload", func(w http.ResponseWriter) {
			raw, err := base64.StdEncoding.DecodeString(r.Form.Get("bytes"))
			if err != nil || len(raw) == 0 {
				writeErr(w, 400, 100, "bad bytes")
				return
			}
			f.Uploads++
			sum := sha256.Sum256(raw)
			writeJSON(w, map[string]any{"images": map[string]any{"bytes": map[string]string{"hash": hex.EncodeToString(sum[:16])}}})
		}
	case len(parts) == 2 && parts[0] == act && get:
		edge := parts[1]
		return "find:" + edge, func(w http.ResponseWriter) {
			var filter []struct {
				Field, Operator string
				Value           string
			}
			_ = json.Unmarshal([]byte(r.Form.Get("filtering")), &filter)
			field := map[string]string{"campaigns": "campaign.name", "adsets": "adset.name", "ads": "ad.name"}[edge]
			all := []*Object{}
			for _, o := range f.objects {
				if o.Edge != edge {
					continue
				}
				match := true
				for _, fl := range filter {
					switch {
					case field == "":
						// Like Meta: the ad creatives edge ignores filtering.
					case fl.Field != field:
						f.problem("find %s: filter on %q, want %q", edge, fl.Field, field)
					case fl.Operator == "EQUAL" && o.Name != fl.Value:
						match = false
					}
				}
				if match {
					all = append(all, o)
				}
			}
			sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
			limit, _ := strconv.Atoi(r.Form.Get("limit"))
			if limit <= 0 || limit > 100 {
				limit = 25
			}
			start, _ := strconv.Atoi(r.Form.Get("after"))
			start = min(max(start, 0), len(all))
			end := min(start+limit, len(all))
			data := []map[string]string{}
			for _, o := range all[start:end] {
				data = append(data, map[string]string{"id": o.ID, "name": o.Name})
			}
			out := map[string]any{"data": data}
			if end < len(all) {
				out["paging"] = map[string]any{"cursors": map[string]string{"after": strconv.Itoa(end)}, "next": "more"}
			}
			writeJSON(w, out)
		}
	case len(parts) == 2 && parts[0] == act && !get:
		edge := parts[1]
		return "create:" + edge, func(w http.ResponseWriter) {
			if r.Form.Get("name") == "" {
				writeErr(w, 400, 100, "name required")
				return
			}
			f.nextID++
			id := fmt.Sprintf("%d%d", 23800000000+len(edge), f.nextID)
			params := map[string]string{}
			for k := range r.Form {
				if k != "appsecret_proof" {
					params[k] = r.Form.Get(k)
				}
			}
			f.objects[id] = &Object{ID: id, Edge: edge, Name: r.Form.Get("name"), Status: r.Form.Get("status"), Params: params}
			f.creates[edge]++
			writeJSON(w, map[string]string{"id": id})
		}
	case len(parts) == 2 && parts[1] == "insights" && get:
		id := parts[0]
		return "insights", func(w http.ResponseWriter) {
			row := func(i Insight) map[string]string {
				return map[string]string{"date_start": i.Day, "date_stop": i.Day, "impressions": i.Impressions,
					"reach": i.Reach, "inline_link_clicks": i.Clicks, "clicks": i.AllClicks, "spend": i.Spend}
			}
			data := []map[string]string{}
			if r.Form.Get("date_preset") == "maximum" {
				if l, ok := f.LifetimeRow[id]; ok {
					data = append(data, row(l))
				}
			} else {
				if r.Form.Get("time_increment") != "1" {
					f.problem("insights without time_increment=1")
				}
				for _, i := range f.Daily[id] {
					data = append(data, row(i))
				}
			}
			writeJSON(w, map[string]any{"data": data})
		}
	case len(parts) == 1 && get:
		id := parts[0]
		return "ad", func(w http.ResponseWriter) {
			o := f.objects[id]
			if o == nil {
				writeErr(w, 400, 100, "Unsupported get request. Object does not exist")
				return
			}
			eff := f.Effective[id]
			if eff == "" {
				eff = o.Status
			}
			out := map[string]any{"id": id, "effective_status": eff, "configured_status": o.Status}
			if fb := f.Feedback[id]; fb != nil {
				out["ad_review_feedback"] = fb
			}
			writeJSON(w, out)
		}
	case len(parts) == 1 && !get:
		id := parts[0]
		return "update", func(w http.ResponseWriter) {
			o := f.objects[id]
			if o == nil {
				writeErr(w, 400, 100, "Object does not exist")
				return
			}
			for _, k := range []string{"status", "end_time"} {
				if v := r.Form.Get(k); v != "" {
					f.updates = append(f.updates, id+" "+k+"="+v)
					if k == "status" {
						o.Status = v
					}
					o.Params[k] = v
				}
			}
			writeJSON(w, map[string]bool{"success": true})
		}
	}
	return "", nil
}
