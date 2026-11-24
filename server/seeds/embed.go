// Package seeds embeds development seed data. It is never applied
// automatically; run it with `make seed`.
package seeds

import _ "embed"

// DevSQL inserts demo marketplace, studio and deal data.
//
//go:embed dev.sql
var DevSQL string

// DemoUser is a user the seed creates before running DevSQL.
type DemoUser struct {
	ID, Email, Name, Headline, KYC, Role string
	// PlatformRole is stored on the account. Empty means user.
	PlatformRole string
	// Login users get the printed password; the rest get an unknown one.
	Login bool
}

// DemoUsers are referenced by fixed ID from DevSQL.
var DemoUsers = []DemoUser{
	{ID: "00000000-0000-4000-8000-00000000d3e0", Email: "priya@productexit.invalid", Name: "Priya N.",
		Headline: "Full-stack engineer", KYC: "verified", Role: "seller: Studio, offers, ShipLog deal",
		PlatformRole: "admin", Login: true},
	{ID: "00000000-0000-4000-8000-00000000d3e1", Email: "marcus@productexit.invalid", Name: "Marcus R.",
		Headline: "Indie acquirer", KYC: "verified", Role: "buyer: ShipLog deal room", Login: true},
	{ID: "00000000-0000-4000-8000-00000000d3e2", Email: "sam@productexit.invalid", Name: "Sam K.",
		Headline: "Serial builder", KYC: "unverified"},
	{ID: "00000000-0000-4000-8000-00000000d3e3", Email: "jordan@productexit.invalid", Name: "Jordan T.",
		KYC: "unverified"},
	{ID: "00000000-0000-4000-8000-00000000d3e4", Email: "lena@productexit.invalid", Name: "Lena W.",
		Headline: "Bootstrapped founder", KYC: "verified"},
	{ID: "00000000-0000-4000-8000-00000000d3e5", Email: "diego@productexit.invalid", Name: "Diego M.",
		Headline: "Backend engineer", KYC: "verified"},
}
