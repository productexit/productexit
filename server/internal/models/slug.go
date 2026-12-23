package models

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/google/uuid"
)

// GenericListingSlug stands in for a web app's name an NDA keeps confidential,
// so the real name never appears in a URL.
const GenericListingSlug = "saas-business"

const maxSlugLen = 50

// Slugify turns a name into lowercase ASCII words joined by hyphens.
func Slugify(s string) string {
	var b strings.Builder
	dash := true // swallows leading hyphens
	for _, r := range strings.ToLower(s) {
		switch {
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
			dash = false
		case !dash:
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.TrimRight(b.String(), "-")
	if len(out) > maxSlugLen {
		out = strings.TrimRight(out[:maxSlugLen], "-")
	}
	return out
}

// ListingShortID is the first eight hex characters of a listing id.
func ListingShortID(id uuid.UUID) string { return strings.ReplaceAll(id.String(), "-", "")[:8] }

// ListingPath is a web app's canonical address. Use ListingPathFor when the
// listing can be of another type.
func ListingPath(id uuid.UUID, name string, hideIdentity bool) string {
	return ListingPathFor(AssetWebApp, id, name, hideIdentity)
}

// ListingPathFor is a listing's canonical address: /listings/<slug>-<shortId>.
// The slug is cosmetic: links resolve by the short id, so renaming a listing
// never breaks one. hideIdentity swaps the name for a generic slug that says
// only what is being sold ("saas-business", "youtube-channel").
func ListingPathFor(assetType string, id uuid.UUID, name string, hideIdentity bool) string {
	slug := Slugify(AssetNounOr(assetType, GenericListingSlug))
	if !hideIdentity {
		if s := Slugify(name); s != "" {
			slug = s
		}
	}
	return "/listings/" + slug + "-" + ListingShortID(id)
}

var shortIDPattern = regexp.MustCompile(`(?:^|-)([0-9a-f]{8})$`)

// ParseListingRef reads what follows /listings/ in a URL: a full id (the old
// form), or any slug ending in the short id. exactID is set only for the full form.
func ParseListingRef(ref string) (exactID uuid.UUID, shortID string, ok bool) {
	if id, err := uuid.Parse(ref); err == nil {
		return id, ListingShortID(id), true
	}
	m := shortIDPattern.FindStringSubmatch(strings.ToLower(ref))
	if m == nil {
		return uuid.Nil, "", false
	}
	return uuid.Nil, m[1], true
}

var categoryLabels = map[string]string{
	CategoryAgriculture: "Agriculture", CategoryConstruction: "Construction", CategoryDeveloperTools: "Developer tools",
	CategoryEcommerce: "Ecommerce", CategoryEducation: "Education", CategoryEnergy: "Energy", CategoryFinance: "Finance",
	CategoryFoodAndBeverage: "Food & beverage", CategoryGovernment: "Government", CategoryHealthcare: "Healthcare",
	CategoryHospitality: "Hospitality", CategoryHumanResources: "Human resources", CategoryInsurance: "Insurance",
	CategoryLegal: "Legal", CategoryLogistics: "Logistics", CategoryManufacturing: "Manufacturing",
	CategoryMarketing: "Marketing", CategoryMedia: "Media", CategoryNonprofit: "Nonprofit",
	CategoryProductivity: "Productivity", CategoryProfessionalServices: "Professional services",
	CategoryRealEstate: "Real estate", CategoryRetail: "Retail", CategorySecurity: "Security", CategoryOther: "Other",
}

// CategoryLabel is a category as buyers read it.
func CategoryLabel(category string) string {
	if l, ok := categoryLabels[category]; ok {
		return l
	}
	return category
}
