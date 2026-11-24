package models

// Limits for a listing's links.
const (
	MaxCustomLinks    = 10
	MaxLinkLabelRunes = 40
	MaxLinkURLLength  = 300
)

// SocialLink is a seller's profile on one platform: github | x | instagram |
// facebook | tiktok | youtube.
type SocialLink struct {
	Platform string `json:"platform"`
	URL      string `json:"url"`
}

// LabeledLink is a free-form link with a seller-chosen label.
type LabeledLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}
