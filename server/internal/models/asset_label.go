package models

// AssetNounOr names what is being sold as people read it: "mobile app",
// "YouTube channel". A web app (or an unknown type) takes forWebApp, because
// each surface already has its own wording for one ("SaaS business",
// "software business") and that wording must not change.
func AssetNounOr(assetType, forWebApp string) string {
	switch assetType {
	case AssetMobileApp:
		return "mobile app"
	case AssetBrowserExtension:
		return "browser extension"
	case AssetAPI:
		return "API"
	case AssetCompany:
		return "software company"
	case AssetSocialChannel:
		return "YouTube channel" // the only platform so far (ChannelYouTube)
	case AssetOther:
		return "software product"
	}
	return forWebApp
}

// AssetNoun is AssetNounOr with the usual wording for a web app.
func AssetNoun(assetType string) string { return AssetNounOr(assetType, "SaaS business") }

// HiddenListingName is how a listing whose NDA hides its identity is described
// inside a sentence: "a SaaS business in Finance", "an API in Finance".
func HiddenListingName(assetType, category string) string {
	return article(assetType) + " " + AssetNoun(assetType) + " in " + CategoryLabel(category)
}

// HiddenListingTitle is HiddenListingName at the start of a line.
func HiddenListingTitle(assetType, category string) string {
	name := HiddenListingName(assetType, category)
	return "A" + name[1:]
}

func article(assetType string) string {
	if assetType == AssetAPI {
		return "an"
	}
	return "a"
}
