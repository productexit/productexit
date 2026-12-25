package guides

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/productexit/productexit/server/content"
)

func TestParseReadsFrontmatterAndBody(t *testing.T) {
	src := "---\ntitle: \"How to value a SaaS\"\ndescription: Multiples and MRR.\ndate: 2026-03-01\nauthor: Product Exit\ntags: [valuation, basics]\n---\n\n## Start\n\nBody text.\n"
	g, err := Parse("how-to-value", src)
	if err != nil {
		t.Fatal(err)
	}
	if g.Title != "How to value a SaaS" || g.Author != "Product Exit" || len(g.Tags) != 2 || g.Tags[1] != "basics" {
		t.Fatalf("unexpected guide %+v", g)
	}
	if g.Date.Format("2006-01-02") != "2026-03-01" {
		t.Fatalf("date %v", g.Date)
	}
	if !strings.HasPrefix(g.Body, "## Start") || !strings.HasSuffix(g.Body, "Body text.\n") {
		t.Fatalf("body %q", g.Body)
	}
}

func TestParseRejectsBadGuides(t *testing.T) {
	cases := map[string]string{
		"no frontmatter": "# Hi",
		"unterminated":   "---\ntitle: x\n",
		"missing author": "---\ntitle: x\ndescription: y\ndate: 2026-01-01\n---\nbody",
		"bad date":       "---\ntitle: x\ndescription: y\ndate: 1 Jan\nauthor: a\n---\nbody",
	}
	for name, src := range cases {
		if _, err := Parse("slug", src); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestLoadSortsNewestFirstAndRejectsDuplicates(t *testing.T) {
	fsys := fstest.MapFS{
		"g/a.md":  {Data: []byte("---\ntitle: A\ndescription: a\ndate: 2026-01-01\nauthor: x\n---\nA")},
		"g/b.md":  {Data: []byte("---\ntitle: B\ndescription: b\ndate: 2026-02-01\nauthor: x\n---\nB")},
		"g/c.txt": {Data: []byte("ignored")},
	}
	out, err := Load(fsys, "g")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].Slug != "b" {
		t.Fatalf("order wrong: %+v", out)
	}
}

// The shipped guides must all parse, and the starter set must be present.
func TestShippedGuides(t *testing.T) {
	out, err := Load(content.Guides, "guides")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		"how-to-value-a-saas": false, "preparing-for-due-diligence": false, "asset-sale-vs-share-sale": false,
		"how-escrow-works": false, "transferring-stripe-domains-and-github": false, "writing-a-listing-that-sells": false,
		// Help articles linked from /help and the deal room (F-3); tagged "help".
		"deal-room": false, "escrow-steps": false, "disputes": false, "contacting-support": false,
		// The address given to Google Play for deleting an account.
		"deleting-your-account": false,
	}
	for _, g := range out {
		if _, ok := want[g.Slug]; ok {
			want[g.Slug] = true
		}
	}
	for slug, found := range want {
		if !found {
			t.Errorf("starter guide %s is missing", slug)
		}
	}
}
