package models

import (
	"testing"
	"time"
)

func sampleChannel() *ListingChannel {
	url, notes, n, now := "https://www.youtube.com/@acme", "Licensed music", int64(100), time.Now()
	return &ListingChannel{Platform: ChannelYouTube, ChannelURL: &url, Niche: "Finance", Subscribers: &n, MonthlyViews: &n,
		Monetized: true, BrandAccount: true, ContentNotes: &notes, MonthlyRevenueCents: &n, MonthlyProfitCents: &n, RevenueReviewedAt: &now}
}

// Each NDA section hides its own part of a channel, on the page and the card.
func TestNDAMasksChannel(t *testing.T) {
	hidden := map[string]func(*ListingChannel) bool{
		NDASectionIdentity:    func(c *ListingChannel) bool { return c.ChannelURL == nil },
		NDASectionDescription: func(c *ListingChannel) bool { return c.ContentNotes == nil },
		NDASectionTraction:    func(c *ListingChannel) bool { return c.Subscribers == nil && c.MonthlyViews == nil },
		NDASectionFinancials: func(c *ListingChannel) bool {
			return c.MonthlyRevenueCents == nil && c.MonthlyProfitCents == nil && c.RevenueReviewedAt == nil
		},
	}
	for section := range hidden {
		original := sampleChannel()
		s := NDASettings{Mode: NDABuiltin, Hidden: []string{section}}
		d, x := ListingDetail{Channel: original}, ListingSummary{Channel: original}
		s.MaskDetail(&d)
		s.MaskSummary(&x)
		for where, c := range map[string]*ListingChannel{"detail": d.Channel, "summary": x.Channel} {
			for other, gone := range hidden {
				if gone(c) != (other == section) {
					t.Errorf("%s with %s hidden: %s hidden = %v", where, section, other, gone(c))
				}
			}
			if c.Niche != "Finance" || !c.Monetized || !c.BrandAccount {
				t.Errorf("%s with %s hidden lost a fact that is always shown: %+v", where, section, c)
			}
		}
		for other, gone := range hidden {
			if gone(original) {
				t.Errorf("masking changed the shared value (%s)", other)
			}
		}
	}
	var d ListingDetail
	NDASettings{Mode: NDABuiltin, Hidden: []string{NDASectionIdentity}}.MaskDetail(&d)
	if d.Channel != nil {
		t.Error("a product that isn't a channel got one")
	}
}
