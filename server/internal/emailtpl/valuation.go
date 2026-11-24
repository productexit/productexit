package emailtpl

// ValuationReport is the email a visitor asks for after using the calculator.
const ValuationReport = "valuation_report"

func init() {
	defs = append(defs, Def{
		Key: ValuationReport, Name: "Valuation report", Always: true,
		Description: "Sent to someone who asked for the full report after using the public valuation calculator. It goes only to the address they typed.",
		Variables: []Variable{
			{"Inputs", "The figures they entered, one per line", "• Monthly recurring revenue: $4,000\n• Monthly churn: 2.5%"},
			{"Low", "Low end of the range", "$96,000"},
			{"Mid", "Middle of the range", "$120,000"},
			{"High", "High end of the range", "$150,000"},
			{"Multiple", "Implied multiple of annual revenue", "2.5x"},
			{"ProfitMultiple", "Implied multiple of annual profit, or a dash", "3.9x"},
			{"Factors", "What moved the multiple most, one per line", "• Low churn: +0.4x"},
			{"URL", "Link to start a listing", "https://productexit.example/valuation"},
		},
		Subject: "Your SaaS valuation: {{.Low}} to {{.High}}",
		Body: `Hi,

Here is the valuation you asked for from Product Exit.

Estimated value: {{.Low}} to {{.High}} (middle: {{.Mid}})
Implied multiple of annual revenue: {{.Multiple}}
Implied multiple of annual profit: {{.ProfitMultiple}}

What you entered:
{{.Inputs}}

What moved the multiple most:
{{.Factors}}

This is an estimate from public small-business SaaS benchmarks and the figures above. It is not financial advice, and a real sale price depends on buyers and diligence.

Ready to see what buyers would pay? List your SaaS on Product Exit:
{{.URL}}

The Product Exit team
`,
	})
}
