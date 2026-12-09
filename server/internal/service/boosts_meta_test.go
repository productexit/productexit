package service

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/metaads"
	"github.com/productexit/productexit/server/internal/metaads/metaadstest"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// metaHarness is the boost harness with the Marketing API pointed at a fake
// Graph server, and the targeting, interest cache and spend guard settings
// set for the test and restored afterwards.
type metaHarness struct {
	*boostHarness
	fake *metaadstest.Fake
}

func newMetaHarness(t *testing.T) *metaHarness {
	t.Helper()
	h := newBoostHarness(t)
	f := metaadstest.New(t, "1234", metaTestSettings["META_SYSTEM_USER_TOKEN"], metaTestSettings["META_APP_SECRET"])
	h.boosts.WithMeta(metaTestSettings).WithMetaBase(f.URL())
	f.Interests["Entrepreneurship"] = []map[string]string{{"id": "6003371567474", "name": "Entrepreneurship"}}
	f.Interests["Small business"] = []map[string]string{{"id": "6003402305839", "name": "Small business owners"}}
	setSetting(t, h.pool, "boost_targeting", `{"countries": ["US", "IR", "GB", "CU", "us"], "ageMin": 25,
		"byCategory": {"default": {"interests": ["Entrepreneurship", "Small business", "Nothing like this"]}}}`)
	setSetting(t, h.pool, "boost_interest_ids", `{}`)
	setSetting(t, h.pool, "boost_special_ad_category", `null`)
	setSetting(t, h.pool, "boost_max_open_budget_cents", `9000000000`)
	setSetting(t, h.pool, "sanctioned_residence_countries", `["CU", "IR", "KP", "SY"]`)
	return &metaHarness{boostHarness: h, fake: f}
}

// approvedBoost pays for a boost on a new public listing and has both sides approve it.
func (h *metaHarness) approvedBoost(name string) (productID, listingID, boostID uuid.UUID) {
	h.t.Helper()
	productID, listingID = h.publicListing(name)
	h.pay(productID)
	b := h.current(productID)
	if _, err := h.boosts.Approve(h.ctx, h.seller, productID, h.cvProduct(productID)); err != nil {
		h.t.Fatal(err)
	}
	if err := h.boosts.StaffApprove(h.ctx, h.admin, b.ID, h.cv(b.ID)); err != nil {
		h.t.Fatal(err)
	}
	if r := h.row(b.ID); r.Status != models.BoostApproved {
		h.t.Fatalf("status = %s", r.Status)
	}
	return productID, listingID, b.ID
}

// launch runs the launcher for one boost now, as if its backoff had passed.
func (h *metaHarness) launch(id uuid.UUID) error {
	exec(h.t, h.pool, `UPDATE boost_campaigns SET meta_next_at = NULL WHERE id = $1`, id)
	return h.boosts.launchTick(h.ctx, &id)
}

func (h *metaHarness) sync(id uuid.UUID) error { return h.boosts.syncTick(h.ctx, &id) }

func (h *metaHarness) launched(name string) (productID, listingID uuid.UUID, b repos.BoostRow) {
	h.t.Helper()
	productID, listingID, id := h.approvedBoost(name)
	if err := h.launch(id); err != nil {
		h.t.Fatal(err)
	}
	b = h.row(id)
	if b.Status != models.BoostScheduled {
		h.t.Fatalf("after launch: %s (%s)", b.Status, b.MetaError)
	}
	return productID, listingID, b
}

func (h *metaHarness) creates() [4]int {
	return [4]int{h.fake.Creates("campaigns"), h.fake.Creates("adsets"), h.fake.Creates("adcreatives"), h.fake.Creates("ads")}
}

func TestBoostLaunchThroughTheMarketingAPI(t *testing.T) {
	h := newMetaHarness(t)
	_, _, b := h.launched("Metalaunch")
	f := h.fake
	if got := h.creates(); got != [4]int{1, 1, 1, 1} {
		t.Fatalf("creates = %v", got)
	}
	if len(f.Problems) > 0 {
		t.Fatalf("problems: %v", f.Problems)
	}
	if b.Fulfilment != models.BoostMetaAPI || b.StartsAt != nil || b.EndsAt != nil || extString(b, extDesired) != "active" ||
		extString(b, extApplied) != "active" || b.MetaAttempts != 0 || b.MetaError != "" {
		t.Fatalf("row = %+v", b)
	}
	name := boostMetaName(b.ID)
	campaign := f.Get(extString(b, extCampaign))
	if campaign == nil || campaign.Name != name || campaign.Params["objective"] != "OUTCOME_TRAFFIC" ||
		campaign.Params["special_ad_categories"] != "[]" || campaign.Status != "ACTIVE" {
		t.Fatalf("campaign = %+v", campaign)
	}
	adSet := f.Get(extString(b, extAdSet))
	if adSet == nil || adSet.Params["lifetime_budget"] != "20000" || adSet.Params["optimization_goal"] != "LINK_CLICKS" ||
		adSet.Params["billing_event"] != "IMPRESSIONS" || adSet.Status != "ACTIVE" || adSet.Params["campaign_id"] != campaign.ID {
		t.Fatalf("ad set = %+v", adSet)
	}
	var targeting struct {
		Geo struct {
			Countries []string `json:"countries"`
		} `json:"geo_locations"`
		AgeMin   int `json:"age_min"`
		Flexible []struct {
			Interests []metaads.Interest `json:"interests"`
		} `json:"flexible_spec"`
	}
	if err := json.Unmarshal([]byte(adSet.Params["targeting"]), &targeting); err != nil {
		t.Fatal(err)
	}
	// Sanctioned countries are left out at launch (rule 5), duplicates too.
	if strings.Join(targeting.Geo.Countries, ",") != "US,GB" || targeting.AgeMin != 25 || len(targeting.Flexible) != 1 ||
		len(targeting.Flexible[0].Interests) != 2 || targeting.Flexible[0].Interests[0].ID != "6003371567474" {
		t.Fatalf("targeting = %s", adSet.Params["targeting"])
	}
	creative := f.Get(extString(b, extCreative))
	if creative == nil || !strings.Contains(creative.Params["asset_feed_spec"], "LEARN_MORE") ||
		!strings.Contains(creative.Params["asset_feed_spec"], "src=boost") ||
		!strings.Contains(creative.Params["asset_feed_spec"], "utm_campaign=boost-"+b.ID.String()[:8]) ||
		!strings.Contains(creative.Params["object_story_spec"], `"page_id":"5550001"`) {
		t.Fatalf("creative = %+v", creative)
	}
	// Nothing about the seller goes to Meta: no email anywhere in what we sent.
	for _, o := range append(append(f.ByEdge("adcreatives"), f.ByEdge("campaigns")...), f.ByEdge("adsets")...) {
		for k, v := range o.Params {
			if strings.Contains(v, "@") {
				t.Fatalf("%s %s carries an email: %s", o.Edge, k, v)
			}
		}
	}
	ad := f.Get(extString(b, extAd))
	if ad == nil || ad.Status != "ACTIVE" || !strings.Contains(ad.Params["creative"], creative.ID) || f.Uploads != 2 {
		t.Fatalf("ad = %+v, uploads %d", ad, f.Uploads)
	}
	// The interests were resolved once and cached.
	var cache map[string]models.BoostInterestID
	if err := repos.GetSetting(h.ctx, h.pool, "boost_interest_ids", &cache); err != nil {
		t.Fatal(err)
	}
	if cache["Entrepreneurship"].ID != "6003371567474" || cache["Nothing like this"].ID != "" || f.Searches != 3 {
		t.Fatalf("cache = %+v, searches %d", cache, f.Searches)
	}
	if !h.audited(b.ID, "boost.scheduled", nil) {
		t.Fatal("launch not audited")
	}
	// A second launch has nothing to do; Mark launched and Enter stats are refused.
	if err := h.launch(b.ID); err != nil || h.creates() != [4]int{1, 1, 1, 1} {
		t.Fatalf("relaunch: %v %v", err, h.creates())
	}
	if err := h.boosts.EnterStats(h.ctx, h.admin, b.ID, []BoostDayInput{{Day: time.Now().Format("2006-01-02")}}, nil); err == nil {
		t.Fatal("stats entered by hand on an API boost")
	}

	// A second boost reuses the cached interests.
	_, _, b2 := h.launched("Metalaunch two")
	if f.Searches != 3 || extString(b2, extCampaign) == extString(b, extCampaign) {
		t.Fatalf("searches = %d", f.Searches)
	}
}

// A crash or a lost response after any step resumes without duplicates: ids
// already saved are reused, and an object whose creation response was lost is
// found by name.
func TestBoostLaunchResumesWithoutDuplicates(t *testing.T) {
	h := newMetaHarness(t)
	_, _, id := h.approvedBoost("Metaresume")
	f := h.fake
	steps := []struct{ op, edge string }{
		{"create:campaigns", "campaigns"}, {"create:adsets", "adsets"}, {"create:adcreatives", "adcreatives"}, {"create:ads", "ads"},
	}
	for i, step := range steps {
		f.Lose(step.op)
		if err := h.launch(id); err == nil {
			t.Fatalf("step %s: no error after a lost response", step.op)
		}
		r := h.row(id)
		if r.Status != models.BoostApproved || r.MetaAttempts != i+1 || r.MetaError == "" || r.MetaNextAt == nil {
			t.Fatalf("after losing %s: %+v", step.op, r)
		}
		if f.Creates(step.edge) != 1 {
			t.Fatalf("%s created %d times", step.edge, f.Creates(step.edge))
		}
	}
	// Separately, the activation fails once: the objects stay as they are.
	exec(t, h.pool, `UPDATE boost_campaigns SET meta_attempts = 0 WHERE id = $1`, id)
	f.Fail("update", 2, 1)
	if err := h.launch(id); err == nil {
		t.Fatal("no error when activation failed")
	}
	if err := h.launch(id); err != nil {
		t.Fatal(err)
	}
	r := h.row(id)
	if r.Status != models.BoostScheduled || r.MetaAttempts != 0 || r.MetaError != "" || r.MetaLeaseUntil != nil {
		t.Fatalf("launched = %+v", r)
	}
	if got := h.creates(); got != [4]int{1, 1, 1, 1} {
		t.Fatalf("creates = %v", got)
	}
	if len(f.ByEdge("ads")) != 1 || len(f.Problems) > 0 {
		t.Fatalf("ads %d, problems %v", len(f.ByEdge("ads")), f.Problems)
	}
}

func TestBoostLaunchGivesUpThenStaffRetry(t *testing.T) {
	h := newMetaHarness(t)
	_, _, id := h.approvedBoost("Metagiveup")
	before := metricValue(t, "productexit_boost_launch_gave_up_total")
	h.fake.Fail("create:campaigns", 100, boostMetaMaxAttempts)
	for i := 0; i < boostMetaMaxAttempts; i++ {
		if err := h.launch(id); err == nil {
			t.Fatalf("attempt %d succeeded", i+1)
		}
	}
	r := h.row(id)
	if r.MetaGaveUpAt == nil || r.MetaAttempts != boostMetaMaxAttempts || h.openTasks(id, models.TaskBoostLaunchFailed) != 1 ||
		metricValue(t, "productexit_boost_launch_gave_up_total") != before+1 || !h.audited(id, "boost.launch_failed", nil) {
		t.Fatalf("gave up = %+v", r)
	}
	// It is not retried by itself.
	if err := h.launch(id); err != nil || h.fake.Creates("campaigns") != 0 {
		t.Fatalf("retried after giving up: %v", err)
	}
	if v, err := h.boosts.AdminDetail(h.ctx, h.admin, id); err != nil || v.Meta == nil || !v.Meta.CanRetry || v.Meta.GaveUpAt == nil {
		t.Fatalf("admin view = %+v, %v", v.Meta, err)
	}
	if err := h.boosts.RetryMeta(h.ctx, h.admin, id); err != nil {
		t.Fatal(err)
	}
	if !h.audited(id, "boost.launch_retried", &h.admin) || h.openTasks(id, models.TaskBoostLaunchFailed) != 0 {
		t.Fatal("retry not audited or task left open")
	}
	if err := h.launch(id); err != nil || h.row(id).Status != models.BoostScheduled {
		t.Fatalf("launch after retry: %v %s", err, h.row(id).Status)
	}
}

func TestBoostLaunchThrottledIsNotAFailure(t *testing.T) {
	h := newMetaHarness(t)
	_, _, id := h.approvedBoost("Metathrottle")
	h.fake.Fail("create:campaigns", 17, 1)
	if err := h.launch(id); err != nil {
		t.Fatalf("a rate limit was an error: %v", err)
	}
	r := h.row(id)
	if r.MetaAttempts != 0 || r.MetaNextAt == nil || time.Until(*r.MetaNextAt) < time.Minute || !strings.Contains(r.MetaError, "Rate limited") {
		t.Fatalf("throttled = %+v", r)
	}
	// Every call waits out the limit, then it goes through.
	if err := h.launch(id); err != nil || h.row(id).Status != models.BoostApproved {
		t.Fatalf("called Meta while throttled: %v", err)
	}
	h.boosts.throttle = &metaads.Throttle{}
	if err := h.launch(id); err != nil || h.row(id).Status != models.BoostScheduled {
		t.Fatalf("after the limit: %v %s", err, h.row(id).Status)
	}
}

func TestBoostLaunchRefusesAnotherCurrency(t *testing.T) {
	h := newMetaHarness(t)
	_, _, id := h.approvedBoost("Metacurrency")
	h.fake.AccountJSON["currency"] = "EUR"
	if err := h.launch(id); err == nil || !strings.Contains(err.Error(), "EUR") {
		t.Fatalf("err = %v", err)
	}
	if r := h.row(id); r.Status != models.BoostApproved || r.MetaAttempts != 1 || !strings.Contains(r.MetaError, "EUR") {
		t.Fatalf("row = %+v", r)
	}
	if h.creates() != [4]int{} {
		t.Fatalf("objects created: %v", h.creates())
	}
	// The account read is cached five minutes; a disabled account is refused too.
	h.boosts.accountCache = &metaAccountCache{}
	h.fake.AccountJSON = map[string]any{"account_status": 2, "amount_spent": "0", "spend_cap": "0", "currency": "USD"}
	if err := h.launch(id); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("err = %v", err)
	}
}

func TestBoostSpendGuardHoldsTheLaunch(t *testing.T) {
	h := newMetaHarness(t)
	_, _, id := h.approvedBoost("Metaguard")
	open, err := repos.OpenBoostMediaCents(h.ctx, h.pool, "USD", id)
	if err != nil {
		t.Fatal(err)
	}
	before := metricValue(t, "productexit_boost_spend_guard_holds_total")
	setSetting(t, h.pool, "boost_max_open_budget_cents", jsonInt(open+20_000-1))
	if err := h.launch(id); err != nil {
		t.Fatal(err)
	}
	r := h.row(id)
	if r.Status != models.BoostApproved || r.MetaAttempts != 0 || !strings.Contains(r.MetaError, "spend guard") ||
		h.creates() != [4]int{} || metricValue(t, "productexit_boost_spend_guard_holds_total") != before+1 {
		t.Fatalf("held = %+v, creates %v", r, h.creates())
	}
	setSetting(t, h.pool, "boost_max_open_budget_cents", jsonInt(open+20_000))
	if err := h.launch(id); err != nil || h.row(id).Status != models.BoostScheduled {
		t.Fatalf("at the limit: %v %s", err, h.row(id).Status)
	}
}

func jsonInt(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestBoostSpecialAdCategoryDropsDetailedTargeting(t *testing.T) {
	h := newMetaHarness(t)
	setSetting(t, h.pool, "boost_special_ad_category", `"FINANCIAL_PRODUCTS_SERVICES"`)
	_, _, b := h.launched("Metaspecial")
	campaign, adSet := h.fake.Get(extString(b, extCampaign)), h.fake.Get(extString(b, extAdSet))
	if campaign.Params["special_ad_categories"] != `["FINANCIAL_PRODUCTS_SERVICES"]` ||
		campaign.Params["special_ad_category_country"] != `["US","GB"]` {
		t.Fatalf("campaign = %+v", campaign.Params)
	}
	if strings.Contains(adSet.Params["targeting"], "age_min") || strings.Contains(adSet.Params["targeting"], "interests") {
		t.Fatalf("targeting = %s", adSet.Params["targeting"])
	}
}

func TestBoostSyncerFollowsMeta(t *testing.T) {
	h := newMetaHarness(t)
	productID, listingID, b := h.launched("Metasync")
	f := h.fake
	ad, campaign, adSet := extString(b, extAd), extString(b, extCampaign), extString(b, extAdSet)

	// In review: nothing moves.
	f.SetEffective(ad, "PENDING_REVIEW")
	if err := h.sync(b.ID); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.Status != models.BoostScheduled || r.LastSyncedAt == nil || extString(r, extEffective) != "PENDING_REVIEW" {
		t.Fatalf("in review = %+v", r)
	}

	// First delivery a day after the launch (Meta's review took a day):
	// running, with the full duration from now, and the ad set's end moved to match.
	exec(t, h.pool, `UPDATE boost_campaigns SET external = jsonb_set(external, '{meta_end_time}', to_jsonb($2::text)) WHERE id = $1`,
		b.ID, time.Now().Add(6*24*time.Hour).UTC().Format(time.RFC3339))
	f.SetEffective(ad, "ACTIVE")
	today := time.Now().UTC().Format("2006-01-02")
	f.SetDaily(campaign, []metaadstest.Insight{{Day: today, Impressions: "1200", Reach: "900", Clicks: "31", Spend: "12.345"}},
		metaadstest.Insight{Impressions: "1200", Reach: "900", Clicks: "31", Spend: "12.345"})
	if err := h.sync(b.ID); err != nil {
		t.Fatal(err)
	}
	r := h.row(b.ID)
	if r.Status != models.BoostRunning || r.StartsAt == nil || r.EndsAt == nil || r.EndsAt.Sub(*r.StartsAt) != 7*24*time.Hour ||
		time.Since(*r.StartsAt) > time.Minute || h.outbox("boost_live", b.ID) != 1 {
		t.Fatalf("running = %+v", r)
	}
	if r.Impressions != 1200 || r.Reach != 900 || r.Clicks != 31 || r.SpendCents != 1234 {
		t.Fatalf("totals = %d %d %d %d", r.Impressions, r.Reach, r.Clicks, r.SpendCents)
	}
	days, err := repos.BoostDays(h.ctx, h.pool, b.ID)
	if err != nil || len(days) != 1 || days[0].Source != models.BoostMetaAPI || days[0].SpendCents != 1234 {
		t.Fatalf("days = %+v, %v", days, err)
	}
	if !hasUpdate(f.Updates(), adSet+" end_time="+r.EndsAt.UTC().Format(time.RFC3339)) {
		t.Fatalf("ad set end not moved: %v", f.Updates())
	}

	// Under offer: the launcher's reconcile pauses the campaign within a minute,
	// and no Ads Manager task is opened.
	offers, deals := NewOfferService(h.pool), NewDealService(h.pool)
	exec(t, h.pool, `UPDATE listings SET use_loi = true WHERE id = $1`, listingID)
	ref, err := offers.MakeOffer(h.ctx, h.buyer, listingID, MakeOfferInput{AmountCents: 4_000_000})
	if err != nil {
		t.Fatal(err)
	}
	dealID, err := offers.Accept(h.ctx, h.seller, ref.ID, AcceptOfferInput{Signing: esigned("Seller")})
	if err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.Status != models.BoostPaused || extString(r, extDesired) != "paused" || h.openTasks(b.ID, models.TaskBoostPause) != 0 {
		t.Fatalf("paused = %+v", r)
	}
	if err := h.boosts.launchTick(h.ctx, &b.ID); err != nil {
		t.Fatal(err)
	}
	if f.Get(campaign).Status != "PAUSED" || extString(h.row(b.ID), extApplied) != "paused" {
		t.Fatalf("campaign = %s", f.Get(campaign).Status)
	}
	exec(t, h.pool, `UPDATE boost_campaigns SET paused_at = paused_at - interval '1 day' WHERE id = $1`, b.ID)
	if _, err := deals.WalkAway(h.ctx, h.buyer, dealID, "Changed my mind."); err != nil {
		t.Fatal(err)
	}
	if err := h.boosts.launchTick(h.ctx, &b.ID); err != nil {
		t.Fatal(err)
	}
	r = h.row(b.ID)
	if r.Status != models.BoostRunning || f.Get(campaign).Status != "ACTIVE" || h.openTasks(b.ID, models.TaskBoostResume) != 0 ||
		!hasUpdate(f.Updates(), adSet+" end_time="+r.EndsAt.UTC().Format(time.RFC3339)) {
		t.Fatalf("resumed = %+v, campaign %s, updates %v", r, f.Get(campaign).Status, f.Updates())
	}

	// Admin pause, resume and force sync are audited and drive the wanted status.
	if err := h.boosts.Pause(h.ctx, h.admin, b.ID, models.BoostPauseStaff, "Checking the ad."); err != nil {
		t.Fatal(err)
	}
	if err := h.boosts.ForceSync(h.ctx, h.admin, b.ID); err != nil {
		t.Fatal(err)
	}
	if f.Get(campaign).Status != "PAUSED" || !h.audited(b.ID, "boost.force_sync", &h.admin) || !h.audited(b.ID, "boost.paused", &h.admin) ||
		h.openTasks(b.ID, models.TaskBoostPause) != 0 {
		t.Fatalf("admin pause: campaign %s", f.Get(campaign).Status)
	}
	if err := h.boosts.Resume(h.ctx, h.admin, b.ID); err != nil {
		t.Fatal(err)
	}
	if err := h.boosts.launchTick(h.ctx, &b.ID); err != nil || f.Get(campaign).Status != "ACTIVE" {
		t.Fatalf("admin resume: %v %s", err, f.Get(campaign).Status)
	}
	if v, err := h.boosts.AdminDetail(h.ctx, h.support, b.ID); err != nil || v.Meta == nil || v.Meta.CampaignID != campaign ||
		!strings.Contains(v.Meta.CampaignURL, "selected_campaign_ids="+campaign) || v.Meta.DesiredStatus != "active" ||
		v.Meta.AppliedStatus != "active" || !v.Meta.CanForceSync || v.CanAct {
		t.Fatalf("admin view = %+v, %v", v.Meta, err)
	}

	// Overspend above 2%: counted once.
	before := metricValue(t, "productexit_boost_overspend_total")
	f.SetDaily(campaign, []metaadstest.Insight{{Day: today, Impressions: "9000", Reach: "5000", Clicks: "80", Spend: "204.01"}},
		metaadstest.Insight{Impressions: "9000", Reach: "5000", Clicks: "80", Spend: "204.01"})
	for range 2 {
		if err := h.sync(b.ID); err != nil {
			t.Fatal(err)
		}
	}
	if metricValue(t, "productexit_boost_overspend_total") != before+1 || extString(h.row(b.ID), extOverspend) == "" {
		t.Fatalf("overspend counted %v times", metricValue(t, "productexit_boost_overspend_total")-before)
	}
	_ = productID
}

func hasUpdate(updates []string, want string) bool {
	for _, u := range updates {
		if u == want {
			return true
		}
	}
	return false
}

// After its end the boost completes, keeps syncing three days for late
// figures, then freezes; only then do the results and the reach refund go out.
func TestBoostSyncerCompletesFreezesAndRefunds(t *testing.T) {
	h := newMetaHarness(t)
	_, _, b := h.launched("Metaend")
	f := h.fake
	ad, campaign := extString(b, extAd), extString(b, extCampaign)
	f.SetEffective(ad, "ACTIVE")
	if err := h.sync(b.ID); err != nil {
		t.Fatal(err)
	}
	// The end passes.
	exec(t, h.pool, `UPDATE boost_campaigns SET starts_at = now() - interval '8 days', ends_at = now() - interval '1 hour' WHERE id = $1`, b.ID)
	day := time.Now().UTC().AddDate(0, 0, -2).Format("2006-01-02")
	f.SetDaily(campaign, []metaadstest.Insight{{Day: day, Impressions: "5000", Reach: "3000", Clicks: "40", Spend: "150.00"}},
		metaadstest.Insight{Impressions: "5000", Reach: "3000", Clicks: "40", Spend: "150.00"})
	if err := h.sync(b.ID); err != nil {
		t.Fatal(err)
	}
	r := h.row(b.ID)
	if r.Status != models.BoostCompleted || r.EndReason != boostCauseCompleted || r.ResultsDueAt == nil ||
		r.ResultsDueAt.Sub(*r.EndedAt) != boostMetaFinalSync || r.StatsFrozenAt != nil || extString(r, extDesired) != "stopped" {
		t.Fatalf("completed = %+v", r)
	}
	if h.openTasks(b.ID, models.TaskBoostStop) != 0 {
		t.Fatal("a stop task was opened for an API boost")
	}
	// The reconcile pauses the finished campaign.
	if err := h.boosts.launchTick(h.ctx, &b.ID); err != nil || f.Get(campaign).Status != "PAUSED" {
		t.Fatalf("stop: %v %s", err, f.Get(campaign).Status)
	}
	// Late figures arrive; the results are due but wait for the freeze.
	f.SetDaily(campaign, []metaadstest.Insight{{Day: day, Impressions: "6000", Reach: "4000", Clicks: "50", Spend: "180.50"}},
		metaadstest.Insight{Impressions: "6000", Reach: "4000", Clicks: "50", Spend: "180.50"})
	exec(t, h.pool, `UPDATE boost_campaigns SET results_due_at = now() - interval '1 minute' WHERE id = $1`, b.ID)
	if err := h.sync(b.ID); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.Reach != 4000 || r.SpendCents != 18050 || r.StatsFrozenAt != nil {
		t.Fatalf("late sync = %+v", r)
	}
	_, _, due, err := repos.DueBoostIDs(h.ctx, h.pool, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if containsID(due, b.ID) {
		t.Fatal("results due before the totals froze")
	}
	// Three days after the end: the last sync freezes the totals.
	exec(t, h.pool, `UPDATE boost_campaigns SET ended_at = now() - interval '73 hours' WHERE id = $1`, b.ID)
	if err := h.sync(b.ID); err != nil {
		t.Fatal(err)
	}
	if r := h.row(b.ID); r.StatsFrozenAt == nil {
		t.Fatal("not frozen")
	}
	if ids, err := repos.ClaimBoostsForSync(h.ctx, h.pool, &b.ID, false, time.Minute, 1); err != nil || len(ids) != 0 {
		t.Fatalf("a frozen boost is still synced: %v %v", ids, err)
	}
	if _, _, due, err = repos.DueBoostIDs(h.ctx, h.pool, 1000); err != nil || !containsID(due, b.ID) {
		t.Fatalf("results not due after the freeze: %v", err)
	}
	if err := h.boosts.sendResults(h.ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	// Reach 4,000 of 8,000 promised: half the 200.00 media budget back.
	r = h.row(b.ID)
	if r.ResultsSentAt == nil || r.RefundCents != 10_000 || r.RefundReason != boostCauseCompleted || h.outbox("boost_ended", b.ID) != 1 ||
		h.openTasks(b.ID, models.TaskBoostRefund) != 1 {
		t.Fatalf("results = %+v", r)
	}
}

func containsID(ids []uuid.UUID, id uuid.UUID) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

func TestBoostMetaRejectionAndOneRetry(t *testing.T) {
	h := newMetaHarness(t)
	_, _, b := h.launched("Metareject")
	f := h.fake
	ad, campaign := extString(b, extAd), extString(b, extCampaign)
	f.SetEffective(ad, "DISAPPROVED")
	f.Feedback[ad] = map[string]any{"global": map[string]string{"Financial claims": "Ads can't make income claims."}}
	if err := h.sync(b.ID); err != nil {
		t.Fatal(err)
	}
	r := h.row(b.ID)
	if r.Status != models.BoostRejected || r.EndReason != boostCauseRejected || r.RefundCents != r.PriceCents || r.RefundFlaggedAt == nil ||
		!strings.Contains(r.ReviewNote, "income claims") || h.openTasks(b.ID, models.TaskBoostMetaRejected) != 1 ||
		h.openTasks(b.ID, models.TaskBoostRefund) != 1 || h.outbox("boost_not_started", b.ID) != 1 {
		t.Fatalf("rejected = %+v", r)
	}
	if err := h.boosts.launchTick(h.ctx, &b.ID); err != nil || f.Get(campaign).Status != "PAUSED" {
		t.Fatalf("stop after rejection: %v %s", err, f.Get(campaign).Status)
	}

	// Staff fix the text and retry: back to approved, refund flag cleared,
	// and the launcher makes a new creative and ad in the same campaign.
	if err := h.boosts.StaffEditCopy(h.ctx, h.admin, b.ID, "A software business for sale", "A profitable software business, priced to sell."); err != nil {
		t.Fatal(err)
	}
	if err := h.boosts.RetryMeta(h.ctx, h.admin, b.ID); err != nil {
		t.Fatal(err)
	}
	r = h.row(b.ID)
	if r.Status != models.BoostApproved || r.RefundFlaggedAt != nil || r.RefundCents != 0 || r.EndedAt != nil || extInt(r, extRetries) != 1 ||
		r.SellerApprovedAt == nil || h.openTasks(b.ID, models.TaskBoostMetaRejected) != 0 || h.openTasks(b.ID, models.TaskBoostRefund) != 0 ||
		!h.audited(b.ID, "boost.approved", &h.admin) {
		t.Fatalf("retried = %+v", r)
	}
	if err := h.launch(b.ID); err != nil {
		t.Fatal(err)
	}
	r = h.row(b.ID)
	if r.Status != models.BoostScheduled || h.creates() != [4]int{1, 1, 2, 2} || extString(r, extAd) == ad ||
		extString(r, extCampaign) != campaign || !strings.Contains(f.Get(extString(r, extCreative)).Params["asset_feed_spec"], "priced to sell") {
		t.Fatalf("relaunched = %+v, creates %v", r, h.creates())
	}

	// Rejected again: no second retry.
	f.SetEffective(extString(r, extAd), "DISAPPROVED")
	if err := h.sync(b.ID); err != nil {
		t.Fatal(err)
	}
	if h.row(b.ID).Status != models.BoostRejected || h.outbox("boost_not_started", b.ID) != 2 {
		t.Fatal("second rejection not recorded")
	}
	if err := h.boosts.RetryMeta(h.ctx, h.admin, b.ID); err == nil {
		t.Fatal("retried twice")
	}
	if err := h.boosts.StaffEditCopy(h.ctx, h.admin, b.ID, "x", "y"); err == nil {
		t.Fatal("edited a boost that can't be retried")
	}
}

// Without the credentials nothing changes: boosts stay manual and Mark
// launched works. With them, a boost staff launched by hand is never synced.
func TestBoostManualWithoutCredentials(t *testing.T) {
	h := newMetaHarness(t)
	h.boosts.WithMeta(mapSettings{"META_PAGE_ID": "1", "META_APP_SECRET": "s"}) // phase A only
	productID, _, id := h.approvedBoost("Metamanual")
	if err := h.boosts.launchTick(h.ctx, &id); err != nil {
		t.Fatal(err)
	}
	if err := h.boosts.syncTick(h.ctx, &id); err != nil {
		t.Fatal(err)
	}
	r := h.row(id)
	if r.Status != models.BoostApproved || r.Fulfilment != models.BoostManual || h.creates() != [4]int{} {
		t.Fatalf("row = %+v", r)
	}
	if v, err := h.boosts.AdminDetail(h.ctx, h.admin, id); err != nil || v.Meta != nil {
		t.Fatalf("meta view on a manual boost: %+v %v", v.Meta, err)
	}
	if c := h.boosts.MetaConnection(h.ctx); c.Configured || len(c.Missing) != 2 {
		t.Fatalf("connection = %+v", c)
	}
	if err := h.boosts.ForceSync(h.ctx, h.admin, id); err == nil {
		t.Fatal("force sync without credentials")
	}
	if err := h.boosts.MarkLaunched(h.ctx, h.admin, id, nil, "120210000000009"); err != nil {
		t.Fatal(err)
	}
	if r := h.row(id); r.Status != models.BoostRunning || r.Fulfilment != models.BoostManual {
		t.Fatalf("manual launch = %+v", r)
	}
	// Ending it opens the Ads Manager task, as in phase B.
	if err := h.boosts.EndEarly(h.ctx, h.admin, id, "Check."); err != nil {
		t.Fatal(err)
	}
	if h.openTasks(id, models.TaskBoostStop) != 1 {
		t.Fatal("manual stop task missing")
	}

	// Credentials arrive: the hand-run boost is left alone.
	h.boosts.WithMeta(metaTestSettings)
	if err := h.boosts.syncTick(h.ctx, &id); err != nil {
		t.Fatal(err)
	}
	if err := h.boosts.launchTick(h.ctx, &id); err != nil {
		t.Fatal(err)
	}
	if r := h.row(id); r.Fulfilment != models.BoostManual || r.LastSyncedAt != nil || h.creates() != [4]int{} {
		t.Fatalf("manual boost touched: %+v", r)
	}
	_ = productID
	// And Mark launched is refused for a boost the launcher owns.
	_, _, id2 := h.approvedBoost("Metamanual two")
	if err := h.boosts.MarkLaunched(h.ctx, h.admin, id2, nil, "120210000000010"); err == nil {
		t.Fatal("marked launched by hand with the API configured")
	}
}

func TestMetaConnectionIsCached(t *testing.T) {
	h := newMetaHarness(t)
	c := h.boosts.MetaConnection(h.ctx)
	if !c.Configured || !c.OK || !c.Active || c.Currency != "USD" || c.AmountSpentCents != 12345 || c.RemainingCents == nil ||
		*c.RemainingCents != 1_000_000-12345 || c.AccountID != "1234" {
		t.Fatalf("connection = %+v", c)
	}
	h.fake.AccountJSON = map[string]any{"account_status": 101, "amount_spent": "1", "spend_cap": "0", "currency": "USD"}
	if again := h.boosts.MetaConnection(h.ctx); again.AccountStatus != "active" {
		t.Fatalf("not cached: %+v", again)
	}
	h.boosts.accountCache = &metaAccountCache{}
	h.fake.Fail("account", 190, 1)
	if c := h.boosts.MetaConnection(h.ctx); c.OK || !strings.Contains(c.Error, "token was refused") ||
		strings.Contains(c.Error, metaTestSettings["META_SYSTEM_USER_TOKEN"]) {
		t.Fatalf("bad token = %+v", c)
	}
}

func TestBoostMetaRetryRefusedWhenNothingToRetry(t *testing.T) {
	h := newMetaHarness(t)
	_, _, b := h.launched("Metanoretry")
	if err := h.boosts.RetryMeta(h.ctx, h.admin, b.ID); err == nil {
		t.Fatal("retried a scheduled boost")
	}
	if h.audited(b.ID, "boost.launch_retried", nil) {
		t.Fatal("a refused retry was audited")
	}
}
