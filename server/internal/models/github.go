package models

import "time"

// GitHubInstallation is an installation of the Product Exit GitHub App a
// seller made.
type GitHubInstallation struct {
	ID           int64  `json:"id"`
	AccountLogin string `json:"accountLogin"`
	AccountType  string `json:"accountType"`
}

// GitHubRepo is a repository linked to a product, as its seller sees it.
type GitHubRepo struct {
	RepoID         int64      `json:"repoId"`
	InstallationID int64      `json:"installationId"`
	FullName       string     `json:"fullName"`
	Private        bool       `json:"private"`
	ShowName       bool       `json:"showName"`
	Languages      []Language `json:"languages"`
	Commits30d     *int       `json:"commits30d"`
	Commits90d     *int       `json:"commits90d"`
	LastCommitAt   *time.Time `json:"lastCommitAt"`
	Contributors   *int       `json:"contributors"`
	RepoCreatedAt  *time.Time `json:"repoCreatedAt"`
	OpenIssues     *int       `json:"openIssues"`
	CIConfigured   *bool      `json:"ciConfigured"`
	SyncedAt       *time.Time `json:"syncedAt"`
	SyncError      string     `json:"syncError"`
}

// GitHubAvailableRepo is a repository the seller's installations can see.
type GitHubAvailableRepo struct {
	RepoID         int64  `json:"repoId"`
	InstallationID int64  `json:"installationId"`
	FullName       string `json:"fullName"`
	Private        bool   `json:"private"`
	// Linked is true when the repository already belongs to a product.
	Linked bool `json:"linked"`
}

// GitHubSettings is the Studio view of a product's GitHub connection.
type GitHubSettings struct {
	Configured    bool                  `json:"configured"`
	Installations []GitHubInstallation  `json:"installations"`
	Available     []GitHubAvailableRepo `json:"available"`
	Repos         []GitHubRepo          `json:"repos"`
	// SuggestedTechStack is the languages the code uses, for the seller to confirm.
	SuggestedTechStack []string `json:"suggestedTechStack"`
}

// ListingCode is the public "Code" card, verified through GitHub. Repository
// names appear only when the seller chose to show them.
type ListingCode struct {
	Verified      bool       `json:"verified"`
	Languages     []Language `json:"languages"`
	Commits30d    int        `json:"commits30d"`
	Commits90d    int        `json:"commits90d"`
	LastCommitAt  *time.Time `json:"lastCommitAt"`
	Contributors  int        `json:"contributors"`
	RepoAgeMonths int        `json:"repoAgeMonths"`
	OpenIssues    int        `json:"openIssues"`
	// ApproxLines is estimated from bytes of code, not counted.
	ApproxLines  int64      `json:"approxLines"`
	CIConfigured bool       `json:"ciConfigured"`
	RepoNames    []string   `json:"repoNames"`
	SyncedAt     *time.Time `json:"syncedAt"`
}

// GitHubIdentity is the GitHub account a user proved they own.
type GitHubIdentity struct {
	Login    string    `json:"login"`
	LinkedAt time.Time `json:"linkedAt"`
}
