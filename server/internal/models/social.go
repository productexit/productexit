package models

import (
	"time"

	"github.com/google/uuid"
)

// Networks Product Exit auto-posts new listings to (epic 32 phase A).
const (
	SocialFacebookPage = "facebook_page"
	SocialX            = "x"
)

// SocialNetworks lists every network, in the order staff see them.
var SocialNetworks = []string{SocialFacebookPage, SocialX}

// Statuses of a social post row.
const (
	SocialPending = "pending"
	SocialPosted  = "posted"
	SocialFailed  = "failed"
	SocialDeleted = "deleted"
	SocialSkipped = "skipped"
)

// SocialAutopost is platform_settings.social_autopost. Plans empty means every plan.
type SocialAutopost struct {
	Enabled  bool     `json:"enabled"`
	Networks []string `json:"networks"`
	Plans    []string `json:"plans"`
}

// SocialPosting tells the seller where their listing is or will be posted:
// the networks that are switched on, configured and allowed for the listing's
// plan, plus any network it still has a live post on. Plans is the setting's
// plan list (empty means every plan) so a draft can say which plans qualify.
type SocialPosting struct {
	Networks []string `json:"networks"`
	Plans    []string `json:"plans"`
}

// SocialNetworkState says whether a network can post: enabled in the setting
// and its credentials set.
type SocialNetworkState struct {
	Network    string `json:"network"`
	Enabled    bool   `json:"enabled"`
	Configured bool   `json:"configured"`
}

// AdminSocialPost is one post on /admin/social. Staff see the real listing name.
type AdminSocialPost struct {
	ID                uuid.UUID  `json:"id"`
	ListingID         *uuid.UUID `json:"listingId"`
	ListingName       string     `json:"listingName"`
	ListingStatus     string     `json:"listingStatus"`
	Network           string     `json:"network"`
	Status            string     `json:"status"`
	URL               string     `json:"url"`
	Attempts          int        `json:"attempts"`
	LastError         string     `json:"lastError"`
	NextAttemptAt     time.Time  `json:"nextAttemptAt"`
	PostedAt          *time.Time `json:"postedAt"`
	DeleteRequestedAt *time.Time `json:"deleteRequestedAt"`
	// DeleteReason says why it was taken down or never posted.
	DeleteReason string     `json:"deleteReason"`
	DeletedAt    *time.Time `json:"deletedAt"`
	CreatedAt    time.Time  `json:"createdAt"`
	// InDoubtAt is set when a publish call ended without a clear answer (or
	// its result was never saved): the post may be live on the network.
	// Staff check the page before retrying.
	InDoubtAt *time.Time `json:"inDoubtAt"`
}
