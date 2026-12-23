package models

import (
	"testing"

	"github.com/google/uuid"
)

func TestAssetWording(t *testing.T) {
	for assetType, want := range map[string]string{
		AssetWebApp:           "a SaaS business in Finance", // must not change
		"":                    "a SaaS business in Finance",
		AssetMobileApp:        "a mobile app in Finance",
		AssetBrowserExtension: "a browser extension in Finance",
		AssetAPI:              "an API in Finance",
		AssetCompany:          "a software company in Finance",
		AssetSocialChannel:    "a YouTube channel in Finance",
		AssetOther:            "a software product in Finance",
	} {
		if got := HiddenListingName(assetType, CategoryFinance); got != want {
			t.Errorf("%q: %q, want %q", assetType, got, want)
		}
		if got := HiddenListingTitle(assetType, CategoryFinance); got != "A"+want[1:] {
			t.Errorf("%q: title %q", assetType, got)
		}
	}
	for _, assetType := range AssetTypes {
		if assetType != AssetWebApp && AssetNounOr(assetType, "") == "" {
			t.Errorf("%s has no name", assetType)
		}
	}
	if AssetNounOr(AssetWebApp, "software") != "software" {
		t.Error("a web app takes the surface's own wording")
	}
}

func TestListingPathForType(t *testing.T) {
	id := uuid.MustParse("a1b2c3d4-1111-4222-8333-444455556666")
	for assetType, want := range map[string]string{
		AssetWebApp: "saas-business", AssetAPI: "api", AssetSocialChannel: "youtube-channel", AssetMobileApp: "mobile-app",
	} {
		if got := ListingPathFor(assetType, id, "Secret", true); got != "/listings/"+want+"-a1b2c3d4" {
			t.Errorf("%s: %s", assetType, got)
		}
		if got := ListingPathFor(assetType, id, "Shown Name", false); got != "/listings/shown-name-a1b2c3d4" {
			t.Errorf("%s: %s", assetType, got)
		}
	}
}
