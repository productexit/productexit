package emailtpl

// Revenue connector handover after a sale (F-19).
const (
	// RevenueSourceRetired tells the seller their connector was disconnected
	// after the sale and that they should revoke it at the provider too.
	RevenueSourceRetired = "revenue_source_retired"
	// RevenueConnectPrompt asks the new owner to connect their own account.
	RevenueConnectPrompt = "revenue_connect_prompt"
)

func init() {
	defs = append(defs,
		Def{
			Key: RevenueSourceRetired, Name: "Revenue connection ended after a sale", Always: true,
			Description: "Sent to the seller when their Stripe, Paddle, Lemon Squeezy or Dodo Payments connection on a sold product is disconnected " +
				"automatically, once no earnout measurement needs it. Always sent: it is about their own credential.",
			Variables: []Variable{
				{"Name", "The recipient's display name", "Alex Rivera"},
				{"Product", "The product's name", "Acme Analytics"},
				{"Provider", "The payment provider", "Stripe"},
				{"RevokeHint", "Where to revoke the access at the provider", "In Stripe, open Developers > API keys and delete the key you gave us."},
				{"URL", "Link to the sold product in the seller's archive", "https://productexit.example/studio/archive/123"},
			},
			Subject: "{{.Provider}} disconnected from {{.Product}}",
			Body: `Hi {{.Name}},

{{.Product}} now belongs to its buyer, and no earnout measurement needs your {{.Provider}} data any more, so we disconnected your {{.Provider}} account from it and deleted the access we held. The buyer never received it. Months already imported stay on the product's history.

{{.RevokeHint}}

{{.URL}}

The Product Exit team
`,
		},
		Def{
			Key: RevenueConnectPrompt, Name: "Connect your revenue account (new owner)", Category: CategoryDeals,
			Description: "Sent to the buyer of a product when the seller's revenue connection ends, asking them to connect their own Stripe, Paddle, Lemon Squeezy or Dodo Payments account.",
			Variables: []Variable{
				{"Name", "The recipient's display name", "Alex Rivera"},
				{"Product", "The product's name", "Acme Analytics"},
				{"Provider", "The seller's payment provider that stopped", "Stripe"},
				{"URL", "Link to the product in the buyer's Studio", "https://productexit.example/studio/listings/123"},
			},
			Subject: "Connect your own revenue account for {{.Product}}",
			Body: `Hi {{.Name}},

The seller's {{.Provider}} connection on {{.Product}} has ended. Their access was never shared with you. Connect your own Stripe, Paddle, Lemon Squeezy or Dodo Payments account (read-only) to keep the product's revenue up to date. The months before the sale keep the seller's figures.

{{.URL}}

The Product Exit team
`,
		},
	)
}
