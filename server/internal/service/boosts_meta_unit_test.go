package service

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// metaTestSettings are Marketing API credentials for tests.
var metaTestSettings = mapSettings{
	"META_AD_ACCOUNT_ID":     "act_1234",
	"META_SYSTEM_USER_TOKEN": "EAA-test-system-user-token",
	"META_PAGE_ID":           "5550001",
	"META_APP_SECRET":        "test-app-secret",
}

func TestBoostMetaConfiguredOnlyWithEveryCredential(t *testing.T) {
	s := NewBoostService(nil, nil, nil, nil, "https://productexit.test", nil)
	if s.meta() != nil || len(s.metaMissing()) != 4 {
		t.Fatalf("no settings: missing %v", s.metaMissing())
	}
	for _, key := range metaAdsKeys {
		partial := mapSettings{}
		for k, v := range metaTestSettings {
			if k != key {
				partial[k] = v
			}
		}
		s.WithMeta(partial)
		if s.meta() != nil {
			t.Fatalf("configured without %s", key)
		}
		if b := (repos.BoostRow{Status: models.BoostApproved, Fulfilment: models.BoostManual}); s.metaView(b) != nil {
			t.Fatalf("a manual boost shows a Meta section without %s", key)
		}
	}
	s.WithMeta(metaTestSettings)
	m := s.meta()
	if m == nil || m.account != "1234" || m.pageID != "5550001" {
		t.Fatalf("meta = %+v", m)
	}
	v := s.metaView(repos.BoostRow{Status: models.BoostApproved, Fulfilment: models.BoostManual, External: map[string]any{}})
	if v == nil || !v.Configured || v.CanForceSync || v.CanRetry {
		t.Fatalf("approved view = %+v", v)
	}
}

func TestMetaAdKeyFollowsTheApprovedAd(t *testing.T) {
	s := NewBoostService(nil, nil, nil, nil, "https://productexit.test", nil)
	b := repos.BoostRow{ID: uuid.New(), External: map[string]any{}, Creative: models.BoostCreative{Version: 1, ContentHash: "abc",
		Copy: models.BoostCopy{Headline: "H", PrimaryText: "P"}, Inputs: models.BoostCreativeInputs{Path: "/listings/saas-business-1234abcd"}}}
	key := s.metaAdKey(b)
	if len(key) != 12 || s.metaAdKey(b) != key {
		t.Fatalf("key = %q", key)
	}
	for name, change := range map[string]func(*repos.BoostRow){
		"copy":    func(b *repos.BoostRow) { b.Creative.Copy.Headline = "H2" },
		"version": func(b *repos.BoostRow) { b.Creative.Version = 2 },
		"content": func(b *repos.BoostRow) { b.Creative.ContentHash = "def" },
		"path":    func(b *repos.BoostRow) { b.Creative.Inputs.Path = "/listings/other-1234abcd" },
		"retry":   func(b *repos.BoostRow) { b.External = map[string]any{extRetries: float64(1)} },
	} {
		c := b
		c.External = map[string]any{}
		change(&c)
		if s.metaAdKey(c) == key {
			t.Errorf("%s change kept the ad key", name)
		}
	}
	if boostMetaName(b.ID) != "PE-boost-"+b.ID.String() {
		t.Fatal(boostMetaName(b.ID))
	}
}

func TestMetaRetryableOnce(t *testing.T) {
	now := time.Now()
	ok := repos.BoostRow{Status: models.BoostRejected, Fulfilment: models.BoostMetaAPI, EndReason: boostCauseRejected,
		External: map[string]any{extFeedback: "Policy: text"}}
	if !metaRetryable(ok) {
		t.Fatal("a Meta rejection is not retryable")
	}
	for name, b := range map[string]repos.BoostRow{
		"staff rejection": {Status: models.BoostRejected, Fulfilment: models.BoostMetaAPI, EndReason: boostCauseRejected, External: map[string]any{}},
		"manual":          {Status: models.BoostRejected, Fulfilment: models.BoostManual, EndReason: boostCauseRejected, External: ok.External},
		"retried": {Status: models.BoostRejected, Fulfilment: models.BoostMetaAPI, EndReason: boostCauseRejected,
			External: map[string]any{extFeedback: "x", extRetries: float64(1)}},
		"refunded": {Status: models.BoostRejected, Fulfilment: models.BoostMetaAPI, EndReason: boostCauseRejected,
			External: ok.External, RefundIssuedAt: &now, RefundIssuedCents: 100},
		"ran first":    {Status: models.BoostRejected, Fulfilment: models.BoostMetaAPI, EndReason: boostCausePlatformRejected, External: ok.External},
		"not rejected": {Status: models.BoostCancelled, Fulfilment: models.BoostMetaAPI, EndReason: boostCauseRejected, External: ok.External},
	} {
		if metaRetryable(b) {
			t.Errorf("%s is retryable", name)
		}
	}
}

func TestBoostMetaMovesAndResume(t *testing.T) {
	for _, m := range [][2]string{
		{models.BoostRunning, models.BoostRejected}, {models.BoostPaused, models.BoostRejected}, {models.BoostRejected, models.BoostApproved},
	} {
		if !boostMoveAllowed(m[0], m[1]) {
			t.Errorf("%s -> %s refused", m[0], m[1])
		}
	}
	if boostMoveAllowed(models.BoostRejected, models.BoostRunning) || boostMoveAllowed(models.BoostCompleted, models.BoostApproved) {
		t.Fatal("a finished boost can restart")
	}
	// A Marketing API boost that hasn't delivered has no start: it resumes to scheduled.
	now := time.Now()
	b := repos.BoostRow{Status: models.BoostPaused, PausedAt: &now, External: map[string]any{}}
	if got := resumeBoost(&b, now.Add(time.Hour)); got != models.BoostScheduled || b.External["desired_status"] != "active" {
		t.Fatalf("resume = %s", got)
	}
	// The results of a Marketing API boost wait for the final sync.
	start := now.Add(-48 * time.Hour)
	r := repos.BoostRow{Status: models.BoostRunning, StartsAt: &start, Fulfilment: models.BoostMetaAPI, External: map[string]any{},
		MediaBudgetCents: 100, MinReach: 10}
	endBoost(&r, boostCauseCompleted, now)
	if r.ResultsDueAt == nil || r.ResultsDueAt.Sub(now) != boostMetaFinalSync {
		t.Fatalf("results due %v", r.ResultsDueAt)
	}
	r.Fulfilment = models.BoostManual
	endBoost(&r, boostCauseCompleted, now)
	if r.ResultsDueAt.Sub(now) != boostResultsDelay {
		t.Fatalf("manual results due %v", r.ResultsDueAt)
	}
}

func TestLaunchBackoffGrows(t *testing.T) {
	prev := time.Duration(0)
	for i := 1; i <= boostMetaMaxAttempts; i++ {
		d := launchBackoff(i)
		if d < prev {
			t.Fatalf("attempt %d waits %v, less than %v", i, d, prev)
		}
		prev = d
	}
}
