package metaads_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/productexit/productexit/server/internal/metaads"
	"github.com/productexit/productexit/server/internal/metaads/metaadstest"
)

const (
	token  = "EAAtok-secret-system-user-token"
	secret = "app-secret-value"
)

func client(f *metaadstest.Fake, th *metaads.Throttle) *metaads.Client {
	return metaads.New(metaads.Config{Base: f.URL(), AccountID: "act_" + f.Account, Token: token, AppSecret: secret, Throttle: th})
}

func TestParseSpendCents(t *testing.T) {
	for in, want := range map[string]int64{
		"12.34": 1234, "0.5": 50, "100": 10000, "1234.567": 123456, "0.009": 0, "0": 0, "": 0,
		"0.01": 1, "199.999999": 19999, " 7.10 ": 710, "000.30": 30, "123456789012345": 12345678901234500,
	} {
		got, err := metaads.ParseSpendCents(in)
		if err != nil || got != want {
			t.Errorf("ParseSpendCents(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, bad := range []string{"-1.00", "1e3", "1,234.00", "$5", "1.", ".5", "NaN", "12.34.5", "1234567890123456"} {
		if _, err := metaads.ParseSpendCents(bad); err == nil {
			t.Errorf("ParseSpendCents(%q) accepted", bad)
		}
	}
}

func TestThrottleClassification(t *testing.T) {
	ctx := context.Background()
	for _, code := range []int{4, 17, 32, 613, 80004, 80000, 80014} {
		f := metaadstest.New(t, "111", token, secret)
		th := &metaads.Throttle{}
		c := client(f, th)
		f.Fail("account", code, 1)
		_, err := c.GetAccount(ctx)
		wait, ok := metaads.IsThrottle(err)
		if !ok || wait <= 0 {
			t.Fatalf("code %d: err = %v, want a throttle", code, err)
		}
		// Later calls wait out the limit without reaching Meta.
		if _, err := c.GetAccount(ctx); err == nil {
			t.Fatalf("code %d: called again inside the throttle window", code)
		} else if _, ok := metaads.IsThrottle(err); !ok {
			t.Fatalf("code %d: second call err = %v", code, err)
		}
	}
	for _, code := range []int{100, 190, 2, 1} {
		f := metaadstest.New(t, "111", token, secret)
		f.Fail("account", code, 1)
		_, err := client(f, &metaads.Throttle{}).GetAccount(ctx)
		if _, ok := metaads.IsThrottle(err); ok || err == nil {
			t.Fatalf("code %d: err = %v, want a plain error", code, err)
		}
		if code == 190 && !metaads.IsAuth(err) {
			t.Fatalf("190 is not an auth error: %v", err)
		}
	}
}

func TestUsageHeaderThrottles(t *testing.T) {
	ctx := context.Background()
	f := metaadstest.New(t, "111", token, secret)
	f.Usage = `{"999":[{"type":"ads_management","call_count":40,"total_cputime":10,"total_time":12,"estimated_time_to_regain_access":7}]}`
	th := &metaads.Throttle{}
	c := client(f, th)
	if _, err := c.GetAccount(ctx); err != nil {
		t.Fatal(err) // this call succeeded
	}
	if until := time.Until(th.Until()); until < 6*time.Minute || until > 8*time.Minute {
		t.Fatalf("throttled for %v, want about 7 minutes", until)
	}
	if _, err := c.GetAccount(ctx); err == nil {
		t.Fatal("a call went out while throttled")
	}

	// Near a limit without a regain time: back off anyway.
	f2 := metaadstest.New(t, "111", token, secret)
	f2.Usage = `{"999":[{"type":"ads_management","call_count":97,"total_cputime":10,"total_time":12,"estimated_time_to_regain_access":0}]}`
	th2 := &metaads.Throttle{}
	if _, err := client(f2, th2).GetAccount(ctx); err != nil {
		t.Fatal(err)
	}
	if th2.Until().IsZero() {
		t.Fatal("97% usage did not back off")
	}
	// Low usage doesn't.
	f3 := metaadstest.New(t, "111", token, secret)
	f3.Usage = `{"999":[{"type":"ads_management","call_count":20,"total_cputime":10,"total_time":12,"estimated_time_to_regain_access":0}]}`
	th3 := &metaads.Throttle{}
	if _, err := client(f3, th3).GetAccount(ctx); err != nil || !th3.Until().IsZero() {
		t.Fatalf("low usage throttled: %v %v", err, th3.Until())
	}
}

func TestEveryCallIsSignedAndTheTokenStaysOutOfURLsAndErrors(t *testing.T) {
	ctx := context.Background()
	f := metaadstest.New(t, "111", token, secret)
	c := client(f, &metaads.Throttle{})
	id, err := c.CreateCampaign(ctx, metaads.CampaignSpec{Name: "PE-boost-x"})
	if err != nil {
		t.Fatal(err)
	}
	if found, err := c.FindByName(ctx, metaads.Campaigns, "PE-boost-x"); err != nil || found != id {
		t.Fatalf("find = %q, %v", found, err)
	}
	if found, err := c.FindByName(ctx, metaads.Campaigns, "PE-boost-y"); err != nil || found != "" {
		t.Fatalf("find missing = %q, %v", found, err)
	}
	obj := f.Get(id)
	if obj.Status != "PAUSED" || obj.Params["objective"] != "OUTCOME_TRAFFIC" || obj.Params["special_ad_categories"] != "[]" {
		t.Fatalf("campaign = %+v", obj)
	}
	if _, err := c.UploadImage(ctx, []byte("png bytes")); err != nil {
		t.Fatal(err)
	}
	if err := c.SetStatus(ctx, id, metaads.StatusActive); err != nil {
		t.Fatal(err)
	}
	if len(f.Problems) > 0 {
		t.Fatalf("problems: %v", f.Problems)
	}

	// A transport error quotes the URL (with the proof); an API error quotes Meta.
	dead := metaads.New(metaads.Config{Base: "http://127.0.0.1:1", AccountID: "111", Token: token, AppSecret: secret})
	_, err = dead.GetAccount(ctx)
	if err == nil || strings.Contains(err.Error(), token) || strings.Contains(err.Error(), secret) {
		t.Fatalf("transport err = %v", err)
	}
	echo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"error":{"message":"bad token ` + token + ` and ` + secret + `","code":100}}`))
	}))
	t.Cleanup(echo.Close)
	_, err = metaads.New(metaads.Config{Base: echo.URL, AccountID: "1", Token: token, AppSecret: secret}).GetAccount(ctx)
	if err == nil || strings.Contains(err.Error(), token) || strings.Contains(err.Error(), secret) || !strings.Contains(err.Error(), "[redacted]") {
		t.Fatalf("api err = %v", err)
	}
}

func TestReadInsightsAccountAndReview(t *testing.T) {
	ctx := context.Background()
	f := metaadstest.New(t, "111", token, secret)
	c := client(f, &metaads.Throttle{})
	f.SetDaily("c1", []metaadstest.Insight{
		{Day: "2026-12-02", Impressions: "2000", Reach: "1500", Clicks: "30", AllClicks: "95", Spend: "20.1"},
		{Day: "2026-12-01", Impressions: "1000", Reach: "900", Clicks: "12", Spend: "9.999"},
	}, metaadstest.Insight{Impressions: "3000", Reach: "2100", Clicks: "42", Spend: "30.10"})
	days, err := c.Insights(ctx, "c1", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 2 || days[0].Day != "2026-12-01" || days[0].SpendCents != 999 || days[1].SpendCents != 2010 || days[1].Reach != 1500 ||
		days[1].Clicks != 30 { // link clicks, not every click

		t.Fatalf("days = %+v", days)
	}
	life, err := c.Lifetime(ctx, "c1")
	if err != nil || life.Reach != 2100 || life.SpendCents != 3010 {
		t.Fatalf("lifetime = %+v, %v", life, err)
	}
	f.SetDaily("c2", []metaadstest.Insight{{Day: "2026-12-01", Spend: "-1"}}, metaadstest.Insight{})
	if _, err := c.Insights(ctx, "c2", time.Now(), time.Now()); err == nil {
		t.Fatal("negative spend accepted")
	}

	acct, err := c.GetAccount(ctx)
	if err != nil || !acct.Active() || acct.Currency != "USD" || acct.AmountSpentCents != 12345 || acct.SpendCapCents == nil || *acct.SpendCapCents != 1_000_000 {
		t.Fatalf("account = %+v, %v", acct, err)
	}
	f.AccountJSON = map[string]any{"account_status": 2, "amount_spent": "0", "spend_cap": "0", "currency": "eur"}
	acct, err = c.GetAccount(ctx)
	if err != nil || acct.Active() || acct.StatusText() != "disabled" || acct.SpendCapCents != nil || acct.Currency != "EUR" {
		t.Fatalf("account = %+v, %v", acct, err)
	}

	ad, err := c.CreateAd(ctx, metaads.AdSpec{Name: "PE-boost-x ad", AdSetID: "s", CreativeID: "cr"})
	if err != nil {
		t.Fatal(err)
	}
	f.SetEffective(ad, "DISAPPROVED")
	f.Feedback[ad] = map[string]any{"global": map[string]string{"Unacceptable business practices": "Ads can't promote..."}}
	st, err := c.Ad(ctx, ad)
	if err != nil || st.EffectiveStatus != "DISAPPROVED" || st.ConfiguredStatus != "PAUSED" ||
		st.Feedback != "Unacceptable business practices: Ads can't promote..." {
		t.Fatalf("ad = %+v, %v", st, err)
	}
	// Placement-specific feedback is one level deeper; both are read.
	f.Feedback[ad] = map[string]any{
		"global":             map[string]string{"Personal attributes": "Don't assert personal attributes."},
		"placement_specific": map[string]any{"instagram": map[string]string{"Text overlay": "Too much text."}},
	}
	st, err = c.Ad(ctx, ad)
	if err != nil || st.Feedback != "Personal attributes: Don't assert personal attributes.\ninstagram, Text overlay: Too much text." {
		t.Fatalf("placement feedback = %q, %v", st.Feedback, err)
	}
	if _, err := c.Ad(ctx, "missing"); err == nil {
		t.Fatal("missing ad read")
	}

	f.Interests["Entrepreneurship"] = []map[string]string{{"id": "6003371567474", "name": "Entrepreneurship"}}
	list, err := c.SearchInterests(ctx, "Entrepreneurship")
	if err != nil || len(list) != 1 || list[0].ID != "6003371567474" {
		t.Fatalf("interests = %+v, %v", list, err)
	}
}

func TestFindByNamePagesAndFilters(t *testing.T) {
	ctx := context.Background()
	f := metaadstest.New(t, "111", token, secret)
	c := client(f, &metaads.Throttle{})
	// The creatives edge has no filter: the 130th creative is found by reading every page.
	var last string
	for i := range 130 {
		id, err := c.CreateCreative(ctx, metaads.CreativeSpec{Name: fmt.Sprintf("PE-boost creative %03d", i), PageID: "p"})
		if err != nil {
			t.Fatal(err)
		}
		last = id
	}
	if got, err := c.FindByName(ctx, metaads.Creatives, "PE-boost creative 129"); err != nil || got != last {
		t.Fatalf("creative = %q, %v; want %q", got, err, last)
	}
	if got, err := c.FindByName(ctx, metaads.Creatives, "PE-boost creative 999"); err != nil || got != "" {
		t.Fatalf("missing creative = %q, %v", got, err)
	}
	for _, edge := range []metaads.Edge{metaads.Campaigns, metaads.AdSets, metaads.Ads} {
		if _, err := c.FindByName(ctx, edge, "x"); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.Problems) > 0 {
		t.Fatalf("problems: %v", f.Problems)
	}
}

func TestAdSetAndCreativeSpecs(t *testing.T) {
	ctx := context.Background()
	f := metaadstest.New(t, "111", token, secret)
	c := client(f, &metaads.Throttle{})
	id, err := c.CreateAdSet(ctx, metaads.AdSetSpec{Name: "s", CampaignID: "c", LifetimeBudgetCents: 100,
		Start: time.Now(), End: time.Now().Add(time.Hour), Targeting: metaads.Targeting{Countries: []string{"US"}, AgeMin: 25}})
	if err != nil {
		t.Fatal(err)
	}
	var targeting struct {
		Automation map[string]int `json:"targeting_automation"`
	}
	if err := json.Unmarshal([]byte(f.Get(id).Params["targeting"]), &targeting); err != nil ||
		targeting.Automation == nil || targeting.Automation["advantage_audience"] != 0 {
		t.Fatalf("targeting = %s (%v)", f.Get(id).Params["targeting"], err)
	}
	id, err = c.CreateCreative(ctx, metaads.CreativeSpec{Name: "cr", PageID: "p", SquareHash: "sq", VerticalHash: "vt"})
	if err != nil {
		t.Fatal(err)
	}
	var feed struct {
		Rules []struct {
			Spec  map[string][]string   `json:"customization_spec"`
			Label struct{ Name string } `json:"image_label"`
		} `json:"asset_customization_rules"`
	}
	if err := json.Unmarshal([]byte(f.Get(id).Params["asset_feed_spec"]), &feed); err != nil || len(feed.Rules) != 2 {
		t.Fatalf("feed = %s (%v)", f.Get(id).Params["asset_feed_spec"], err)
	}
	vertical := feed.Rules[0]
	// Every platform in the vertical rule names its positions, and only full-screen ones.
	for _, p := range vertical.Spec["publisher_platforms"] {
		if len(vertical.Spec[p+"_positions"]) == 0 {
			t.Errorf("platform %s has no positions in the vertical rule", p)
		}
	}
	if vertical.Label.Name != "pe_vertical" || strings.Join(vertical.Spec["publisher_platforms"], ",") != "facebook,instagram" ||
		strings.Join(vertical.Spec["facebook_positions"], ",") != "story,facebook_reels" ||
		strings.Join(vertical.Spec["instagram_positions"], ",") != "story,reels" || feed.Rules[1].Label.Name != "pe_square" {
		t.Fatalf("rules = %+v", feed.Rules)
	}
}

func TestAdsManagerURL(t *testing.T) {
	got := metaads.AdsManagerURL("act_123", "campaigns", "456")
	if got != "https://adsmanager.facebook.com/adsmanager/manage/campaigns?act=123&selected_campaign_ids=456" {
		t.Fatal(got)
	}
	if metaads.AdsManagerURL("1", "nope", "2") != "" || metaads.AdsManagerURL("1", "ads", "") != "" {
		t.Fatal("bad level or id gave a link")
	}
}
