package models

// NewsletterOverview is what admins see about the weekly digest.
type NewsletterOverview struct {
	// NextIssueRecipients counts accounts and subscribers, each person once.
	NextIssueRecipients int                `json:"nextIssueRecipients"`
	LastIssue           *NewsletterIssue   `json:"lastIssue"`
	Sources             []NewsletterSource `json:"sources"`
}

// NewsletterIssue is one Monday's digest. Recipients is 0 for a week with nothing to send.
type NewsletterIssue struct {
	Week       string `json:"week"`
	Recipients int    `json:"recipients"`
}

// NewsletterSource counts the signups made from one page.
type NewsletterSource struct {
	Source       string `json:"source"`
	Active       int    `json:"active"`
	Waiting      int    `json:"waiting"`
	Unsubscribed int    `json:"unsubscribed"`
}
