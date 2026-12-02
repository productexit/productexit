package emailtpl

// Team seats on the Pro buyer membership.
const (
	TeamInvitation    = "team_invitation"
	TeamMemberJoined  = "team_member_joined"
	TeamMemberRemoved = "team_member_removed"
	TeamMemberLeft    = "team_member_left"
)

func init() {
	defs = append(defs, []Def{
		{
			Key: TeamInvitation, Name: "Team invitation", Always: true,
			Description: "Sent to the address a Pro buyer invites to their team. It holds a single-use link, so it is sent directly and never waits in the outbox.",
			Variables: []Variable{
				{"Inviter", "The display name of the Pro buyer who sent the invitation", "Alex Rivera"},
				{"URL", "The link that accepts the invitation", "https://productexit.example/team/join?token=abc123"},
				{"Days", "How many days the link stays valid", "7"},
			},
			Subject: "{{.Inviter}} invited you to their Product Exit Pro team",
			Body: `Hi,

{{.Inviter}} invited you to join their team on Product Exit. Team members get the Pro buyer membership's benefits, such as early access to new listings, while keeping their own offers, NDAs, watchlist and saved searches private.

To accept, sign in (or create an account) with this email address, confirm it, and open this link within {{.Days}} days:

{{.URL}}

If you weren't expecting this, ignore this email.

The Product Exit team
`,
		},
		{
			Key: TeamMemberJoined, Name: "Team member joined (owner)", Always: true,
			Description: "Sent to the Pro buyer when someone accepts their team invitation.",
			Variables: []Variable{
				{"Name", "The recipient's display name", "Alex Rivera"},
				{"Member", "The display name of the person who joined", "Sam Lee"},
				{"URL", "Link to the team page", "https://productexit.example/account/team"},
			},
			Subject: "{{.Member}} joined your Product Exit team",
			Body: `Hi {{.Name}},

{{.Member}} accepted your invitation and now shares your Pro buyer membership.

Manage your team:
{{.URL}}

The Product Exit team
`,
		},
		{
			Key: TeamMemberRemoved, Name: "Removed from a team (member)", Always: true,
			Description: "Sent to a team member when the Pro buyer who manages the team removes them.",
			Variables: []Variable{
				{"Name", "The recipient's display name", "Sam Lee"},
				{"Owner", "The display name of the Pro buyer who manages the team", "Alex Rivera"},
				{"URL", "Link to the pricing page", "https://productexit.example/pricing"},
			},
			Subject: "You're no longer on {{.Owner}}'s Product Exit team",
			Body: `Hi {{.Name}},

{{.Owner}} removed you from their team, so the Pro buyer benefits it shared with you have ended. Your offers, NDAs, watchlist and saved searches are still yours; searches beyond the free limit are paused until you have Pro again.

See the Pro membership:
{{.URL}}

The Product Exit team
`,
		},
		{
			Key: TeamMemberLeft, Name: "Team member left (owner)", Always: true,
			Description: "Sent to the Pro buyer when a member leaves their team.",
			Variables: []Variable{
				{"Name", "The recipient's display name", "Alex Rivera"},
				{"Member", "The display name of the person who left", "Sam Lee"},
				{"URL", "Link to the team page", "https://productexit.example/account/team"},
			},
			Subject: "{{.Member}} left your Product Exit team",
			Body: `Hi {{.Name}},

{{.Member}} left your team. Their seat is free to give to someone else.

Manage your team:
{{.URL}}

The Product Exit team
`,
		},
	}...)
}
