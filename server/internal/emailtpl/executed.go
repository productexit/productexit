package emailtpl

// ExecutedDocument sends a party their executed copy of a signed document.
const ExecutedDocument = "executed_document"

func init() {
	defs = append(defs, Def{
		Key: ExecutedDocument, Name: "Signed copy of a document", Always: true,
		Description: "Sent to each party, with the executed PDF attached, once everyone required has signed an agreement, " +
			"letter of intent or NDA. Always sent: it is their copy of what was signed.",
		Variables: []Variable{
			{"Name", "The recipient's display name", "Alex Rivera"},
			{"Listing", "The listing's name, or \"Confidential listing\" while its NDA hides it from the recipient", "Acme Analytics"},
			{"Document", "The document's title", "Asset purchase agreement"},
			{"CopyNote", "Whether the PDF is attached", "The signed PDF is attached to this email."},
			{"URL", "Link to the page where the copy can be downloaded", "https://productexit.example/deals/123"},
		},
		Subject: "Your signed copy: {{.Document}} ({{.Listing}})",
		Body: `Hi {{.Name}},

Everyone required has signed the {{.Document}} for {{.Listing}}.

{{.CopyNote}} Keep it with your records. It shows the signed text, who signed and when, and an audit certificate.

You can also download it here:
{{.URL}}

The Product Exit team
`,
	})
}
