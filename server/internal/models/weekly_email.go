package models

import (
	"time"

	"github.com/google/uuid"
)

// WeeklyEmails is what admins see about the digest and the seller reports.
type WeeklyEmails struct {
	Emails []WeeklyEmail `json:"emails"`
	// Sends are the queued one-off sends, then the latest finished ones.
	Sends []ScheduledEmail `json:"sends"`
}

// WeeklyEmail is one kind and its weekly time.
type WeeklyEmail struct {
	Kind    string `json:"kind"`
	Enabled bool   `json:"enabled"`
	// Weekday is 0 for Sunday.
	Weekday int `json:"weekday"`
	// Hour is in UTC for the digest, and in each seller's time zone for reports.
	Hour int `json:"hour"`
	// Recipients is how many emails it would send now.
	Recipients int `json:"recipients"`
}

// ScheduledEmail is a one-off send of one kind.
type ScheduledEmail struct {
	ID         uuid.UUID  `json:"id"`
	Kind       string     `json:"kind"`
	SendAt     time.Time  `json:"sendAt"`
	Status     string     `json:"status"`
	Recipients int        `json:"recipients"`
	Note       string     `json:"note"`
	FinishedAt *time.Time `json:"finishedAt"`
}

// WeeklyEmailTest says where a test went, and whether it had to use sample data.
type WeeklyEmailTest struct {
	SentTo string `json:"sentTo"`
	Sample bool   `json:"sample"`
}
