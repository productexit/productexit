package emailtpl

// DraftReminder tells a seller that a listing they started is still a draft.
const DraftReminder = "draft_reminder"

func init() {
	defs = append(defs, Def{
		Key: DraftReminder, Name: "Unfinished draft (seller)", Category: CategoryReports,
		Description: "Sent once per draft, 5 days after a seller started a listing they haven't published, when they haven't edited it for 2 days. Several drafts share one email. Skipped if they turned off listing reports and reminders.",
		Variables: []Variable{
			{"Name", "The seller's display name", "Alex Rivera"},
			{"Listing", `The draft's name, or "your 2 drafts" when there are several`, "Acme Analytics"},
			{"Drafts", "Each draft with the required steps it still needs", "Acme Analytics\nStill to do:\n- Confirm price and format\n- Sign handover terms"},
			{"URL", "Link to the draft in Studio, or to Studio when there are several", "https://productexit.example/studio/listings/123"},
		},
		Subject: "You can still finish listing {{.Listing}}",
		Body: `Hi {{.Name}},

You started listing on Product Exit but haven't published yet. Your work is saved, so you can pick up where you left off.

{{.Drafts}}

Continue in Studio:
{{.URL}}

If you've changed your mind, there's nothing you need to do. We won't remind you about this again.

The Product Exit team
`,
	})
}
