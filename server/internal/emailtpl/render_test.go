package emailtpl

import (
	"regexp"
	"strings"
	"testing"
)

const testOrigin = "https://x.example"

// testDef is an email with the placeholders these tests use.
var testDef = Def{
	Key: "test", Subject: "Hi {{.Name}}", Body: "Hi",
	Variables: []Variable{{"Name", "", "Sam"}, {"Listing", "", "Acme"}, {"URL", "", "https://x.example/a"}, {"Extra", "", "https://x.example/e"}},
	Optional:  []string{"Extra"},
}

func compose(t *testing.T, blocks []Block, data map[string]string) Rendered {
	t.Helper()
	all := map[string]string{"Name": "Sam", "Listing": "Acme", "URL": "https://x.example/a"}
	for k, v := range data {
		all[k] = v
	}
	r, err := Compose(testDef, Content{Subject: "Hi {{.Name}}", Blocks: blocks}, DefaultDesign(), all, "", testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestTextEmailHTML(t *testing.T) {
	d := testDef
	d.Body = "Hi {{.Name}},\n\nAn offer on \"{{.Listing}}\" arrived.\nSee https://x.example/a?b=1&c=2.\n\n{{.URL}}\n"
	r, err := Compose(d, d.Content(), DefaultDesign(), map[string]string{"Name": "<b>Sam</b>", "Listing": "<script>alert(1)</script> & Co", "URL": "https://x.example/deals/1"},
		"\n--\nUnsubscribe from offer emails: https://x.example/u?t=1&v=2\n", testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"<script>", "<b>Sam"} {
		if strings.Contains(r.HTML, bad) {
			t.Fatalf("unescaped %q in:\n%s", bad, r.HTML)
		}
	}
	for _, want := range []string{"&lt;script&gt;alert(1)&lt;/script&gt; &amp; Co", `href="https://x.example/a?b=1&amp;c=2"`, ">Open on Product Exit</a>",
		"Or paste this link into your browser", `>Unsubscribe from offer emails</a>`, `href="https://x.example/u?t=1&amp;v=2"`, ">Product Exit<"} {
		if !strings.Contains(r.HTML, want) {
			t.Fatalf("missing %q in:\n%s", want, r.HTML)
		}
	}
	if want := "Hi <b>Sam</b>,\n\nAn offer on \"<script>alert(1)</script> & Co\" arrived.\nSee https://x.example/a?b=1&c=2.\n\nhttps://x.example/deals/1\n\n--\nUnsubscribe from offer emails: https://x.example/u?t=1&v=2\n"; r.Text != want {
		t.Fatalf("text = %q\nwant   %q", r.Text, want)
	}
}

func TestValuesAreNeverMarkup(t *testing.T) {
	typed := `**Free** *x* [click](https://evil.example) <img src=x> "q"`
	blocks := []Block{
		{Type: "heading", Text: "{{.Listing}}"},
		{Type: "text", Text: "About **{{.Listing}}** and [{{.Listing}}]({{.URL}})\n\n- {{.Listing}}"},
		{Type: "button", Label: "{{.Listing}}", URL: "{{.URL}}"},
		{Type: "stats", Stats: []Stat{{Value: "{{.Listing}}", Label: "{{.Listing}}"}}},
		{Type: "image", Src: testOrigin + ImagePath + "a.png", Alt: "{{.Listing}}"},
		{Type: "box", Blocks: []Block{{Type: "text", Text: "{{.Listing}}"}}},
	}
	h := compose(t, blocks, map[string]string{"Listing": typed}).HTML
	for _, bad := range []string{"<img src=x>", ">click<", "<strong>Free", "<em>x"} {
		if strings.Contains(h, bad) {
			t.Errorf("typed text became markup: %q", bad)
		}
	}
	if n := strings.Count(h, "**Free** *x* [click]("); n != 9 {
		t.Errorf("the typed text shows %d times, want 9:\n%s", n, h)
	}
	if !strings.Contains(h, "<strong>**Free**") {
		t.Error("the block's own bold is missing")
	}
}

func TestAddressesInValuesShowThemselves(t *testing.T) {
	h := compose(t, []Block{{Type: "text", Text: "{{.Listing}}"}}, map[string]string{"Listing": "One\nhttps://x.example/1?a=1&b=2"}).HTML
	if !strings.Contains(h, `>https://x.example/1?a=1&amp;b=2</a>`) || !strings.Contains(h, "One<br>") {
		t.Fatal(h)
	}
}

func TestOnlyWebAddressesAreLinked(t *testing.T) {
	for _, u := range []string{"", "javascript:alert(1)", "https://", "https://x.example/a b", `https://x.example/"onclick=`} {
		h := compose(t, []Block{{Type: "button", Label: "Go", URL: "{{.Extra}}"}, {Type: "text", Text: "[there]({{.Extra}})"}}, map[string]string{"Extra": u})
		if strings.Contains(h.HTML, "javascript:") && strings.Contains(h.HTML, "<a ") || strings.Contains(h.HTML, ">Go<") || strings.Contains(h.HTML, `"onclick`) {
			t.Errorf("%q: %s", u, h.HTML)
		}
		if u == "" && strings.Contains(h.Text, "Go") {
			t.Errorf("the text part keeps a button with no address: %q", h.Text)
		}
	}
}

func TestShowIf(t *testing.T) {
	blocks := []Block{
		{Type: "text", Text: "Before"},
		{Type: "box", ShowIf: "Extra", Blocks: []Block{{Type: "heading", Text: "Offer"}, {Type: "button", Label: "Take it", URL: "{{.Extra}}"}}},
		{Type: "text", Text: "After"},
	}
	r := compose(t, blocks, map[string]string{"Extra": ""})
	if strings.Contains(r.HTML, "Offer") || r.Text != "Before\n\nAfter\n" {
		t.Fatalf("hidden: %q\n%s", r.Text, r.HTML)
	}
	r = compose(t, blocks, map[string]string{"Extra": "https://x.example/e"})
	if !strings.Contains(r.HTML, "Offer") || r.Text != "Before\n\nOffer\n\nTake it:\nhttps://x.example/e\n\nAfter\n" {
		t.Fatalf("shown: %q", r.Text)
	}
}

func TestTextFromBlocks(t *testing.T) {
	r := compose(t, []Block{
		{Type: "heading", Text: "News for {{.Name}}"},
		{Type: "text", Text: "**Bold** and *soft* and [a link](https://x.example/l).\n\n- one\n- two"},
		{Type: "stats", Stats: []Stat{{Value: "12", Label: "Views"}, {Value: "3", Label: "Offers"}}},
		{Type: "divider"}, {Type: "spacer", Height: 20},
		{Type: "apps"},
	}, nil)
	want := "News for Sam\n\nBold and soft and a link (https://x.example/l).\n\n- one\n- two\n\nViews: 12\nOffers: 3\n\niPhone: " + AppStoreURL + "\nAndroid: " + GooglePlayURL + "\n"
	if r.Text != want {
		t.Fatalf("got  %q\nwant %q", r.Text, want)
	}
	for _, w := range []string{"<strong>Bold</strong>", "<em>soft</em>", ">a link</a>", "<li", testOrigin + "/badges/app-store.png", AppStoreURL} {
		if !strings.Contains(r.HTML, w) {
			t.Errorf("missing %q", w)
		}
	}
}

var word = regexp.MustCompile(`[\p{L}\p{N}]+`)

// Every built-in email keeps its words and its link when it opens as blocks.
func TestEveryTemplateConverts(t *testing.T) {
	for _, d := range All() {
		blocks := BlocksFromText(d.Body)
		if got, want := strings.Join(word.FindAllString(TextTemplate(blocks), -1), " "), strings.Join(word.FindAllString(d.Body, -1), " "); got != want {
			t.Errorf("%s changed:\n%s\n%s", d.Key, got, want)
		}
		if templateLogic.MatchString(d.Body) && len(blocks) != 1 {
			t.Errorf("%s has logic and was split into %d blocks", d.Key, len(blocks))
		}
		if err := d.ValidateContent(Content{Subject: d.Subject, Blocks: blocks}, testOrigin); err != nil {
			t.Errorf("%s: %v", d.Key, err)
		}
		if d.Blocks != nil {
			continue
		}
		r, err := Compose(d, d.Content(), DefaultDesign(), d.Samples(), "", testOrigin)
		if err != nil {
			t.Errorf("%s: %v", d.Key, err)
			continue
		}
		if _, body, _ := Render(d.Subject, d.Body, d.Samples()); r.Text != body {
			t.Errorf("%s: an untouched email's text changed", d.Key)
		}
		if strings.Contains(d.Body, "\n{{.URL}}\n") && !strings.Contains(r.HTML, "Open on Product Exit") {
			t.Errorf("%s has no button", d.Key)
		}
	}
}

func TestLeadInLinkBecomesAButton(t *testing.T) {
	b := BlocksFromText("Hi\n\nFull analytics:\n{{.URL}}\n\nAgain: {{.URL}}\n\nBye")
	if len(b) != 5 || b[1].Text != "Full analytics:" || b[2].Type != "button" || b[2].URL != "{{.URL}}" || !b[2].Paste || b[3].Text != "Again: {{.URL}}" {
		t.Fatalf("%+v", b)
	}
}

func TestSecurityAlertIgnoresDesignAndEdits(t *testing.T) {
	d, _ := Lookup(AdminSecurityAlert)
	bad := DefaultDesign()
	bad.TextColor, bad.ContentColor = "#ffffff", "#fffffe"
	r, err := Compose(d, Content{Subject: "x", Body: "nothing to see"}, bad, d.Samples(), "", testOrigin)
	if err != nil || strings.Contains(r.HTML, "#fffffe") || strings.Contains(r.Text, "nothing to see") {
		t.Fatalf("%v\n%s", err, r.HTML)
	}
}

func TestFooterLinksStayReadable(t *testing.T) {
	for _, bg := range []string{"#ffffff", "#000000", "#6b7280", "#808080", "#ff0000", "#1f3a5f"} {
		if c := contrast(footerColor(bg), bg); c < 4.5 {
			t.Errorf("on %s: %.2f", bg, c)
		}
	}
}

func TestDesignIsApplied(t *testing.T) {
	d := DefaultDesign()
	d.LogoURL, d.LogoAlt, d.LogoWidth, d.ButtonColor, d.PageColor, d.FooterText = testOrigin+ImagePath+"l.png", "Acme <x>", 180, "#123456", "#abcdef", "1 Main St & Co"
	if err := d.Validate(testOrigin); err != nil {
		t.Fatal(err)
	}
	r, err := Compose(testDef, Content{Subject: "s", Blocks: []Block{{Type: "button", Label: "Go", URL: "https://x.example"}}}, d, testDef.Samples(), "\n--\nUnsubscribe: https://x.example/u\n", testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{testOrigin + ImagePath + "l.png", `alt="Acme &lt;x&gt;"`, `width="180"`, "#123456", "#abcdef", "1 Main St &amp; Co", ">Unsubscribe</a>"} {
		if !strings.Contains(r.HTML, w) {
			t.Errorf("missing %q", w)
		}
	}
	if !strings.Contains(r.Text, "1 Main St & Co") {
		t.Error("the text part has no footer text")
	}
}

func TestDesignValidation(t *testing.T) {
	for name, edit := range map[string]func(*Design){
		"color":        func(d *Design) { d.TextColor = "red" },
		"css":          func(d *Design) { d.TextColor = "#fff;}" },
		"foreign logo": func(d *Design) { d.LogoURL = "https://evil.example/l.png" },
		"font":         func(d *Design) { d.Font = "comic" },
		"radius":       func(d *Design) { d.ButtonRadius = 400 },
		"align":        func(d *Design) { d.HeaderAlign = "up" },
		"logo width":   func(d *Design) { d.LogoWidth = 5000 },
		"footer":       func(d *Design) { d.FooterText = strings.Repeat("a", 1001) },
	} {
		d := DefaultDesign()
		edit(&d)
		if d.Validate(testOrigin) == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if err := DefaultDesign().Validate(testOrigin); err != nil {
		t.Error(err)
	}
}

func TestBlockValidation(t *testing.T) {
	text := Block{Type: "text", Text: "x"}
	many := make([]Block, 51)
	for i := range many {
		many[i] = text
	}
	for name, blocks := range map[string][]Block{
		"none":            {},
		"unknown type":    {{Type: "video"}},
		"51 blocks":       many,
		"51 in boxes":     {{Type: "box", Blocks: many[:30]}, {Type: "box", Blocks: many[:30]}},
		"box in a box":    {{Type: "box", Blocks: []Block{{Type: "box", Blocks: []Block{text}}}}},
		"stats in a box":  {{Type: "box", Blocks: []Block{{Type: "stats", Stats: []Stat{{"1", "a"}}}}}},
		"5 stats":         {{Type: "stats", Stats: make([]Stat, 5)}},
		"no stats":        {{Type: "stats"}},
		"placeholder":     {{Type: "text", Text: "{{.Nope}}"}},
		"broken":          {{Type: "text", Text: "{{.Name"}},
		"split logic":     {{Type: "text", Text: "{{if .Name}}a"}, {Type: "text", Text: "b{{end}}"}},
		"show if unknown": {{Type: "text", Text: "a", ShowIf: "Nope"}},
		"button address":  {{Type: "button", Label: "Go", URL: "javascript:alert(1)"}},
		"not a link":      {{Type: "button", Label: "Go", URL: "{{.Name}}"}},
		"no label":        {{Type: "button", URL: "https://x.example"}},
		"foreign image":   {{Type: "image", Src: "https://evil.example/a.png"}},
		"color":           {{Type: "text", Text: "a", Color: "red"}},
		"size":            {{Type: "text", Text: "a", Size: 400}},
		"space":           {{Type: "text", Text: "a", SpaceBelow: -4}},
	} {
		if testDef.ValidateContent(Content{Subject: "s", Blocks: blocks}, testOrigin) == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if err := testDef.ValidateContent(Content{Subject: "s", Blocks: []Block{text, {Type: "button", Label: "Go", URL: "{{.URL}}", Color: "#112233", SpaceBelow: 16}}}, testOrigin); err != nil {
		t.Error(err)
	}
}

func TestWeeklyReportBlocks(t *testing.T) {
	d, _ := Lookup(ListingWeeklyReport)
	if d.Blocks == nil || d.Body != TextTemplate(d.Blocks) {
		t.Fatal("the report must be built from blocks, and its text from them")
	}
	if err := d.ValidateContent(d.Content(), testOrigin); err != nil {
		t.Fatal(err)
	}
	r, err := Compose(d, d.Content(), DefaultDesign(), d.Samples(), "", testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"Get seen on the front page", "7 days for $9.99", ">Feature it</a>", "/studio/listings/123#feature", ">See full analytics</a>",
		AppStoreURL, "Get it on Google Play", ">128</div>", "Watchers"} {
		if !strings.Contains(r.HTML, w) {
			t.Errorf("HTML has no %q", w)
		}
	}
	for _, w := range []string{"Get seen on the front page", "$9.99", "Views: 128", "Android: " + GooglePlayURL} {
		if !strings.Contains(r.Text, w) {
			t.Errorf("text has no %q:\n%s", w, r.Text)
		}
	}
	data := d.Samples()
	data["FeaturePrice"], data["FeatureDays"], data["FeatureURL"] = "", "", ""
	if r, err = Compose(d, d.Content(), DefaultDesign(), data, "", testOrigin); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(r.HTML, "front page") || strings.Contains(r.HTML, "Feature it") || strings.Contains(r.Text, "front page") || strings.Contains(r.Text, "\n\n\n") {
		t.Fatalf("no offer, yet: %s", r.Text)
	}
}

// A box has its own background, so the design's colors may not be readable on it.
func TestBoxTextStaysReadable(t *testing.T) {
	d, _ := Lookup(ListingWeeklyReport)
	dark := DefaultDesign()
	dark.ContentColor, dark.TextColor, dark.LinkColor = "#101010", "#ffffff", "#ffff99"
	box := Block{Type: BlockBox, Color: "#eef4fb", Blocks: []Block{
		{Type: BlockHeading, Text: "In the box"}, {Type: BlockText, Text: "See https://a.example"}, {Type: BlockText, Text: "Mine", Color: "#ff0000"}}}
	r, err := Compose(d, Content{Subject: "s", Blocks: []Block{{Type: BlockHeading, Text: "Outside"}, box}}, dark, d.Samples(), "", testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	at := strings.Index(r.HTML, `bgcolor="#eef4fb"`)
	outside, inside := r.HTML[:at], r.HTML[at:]
	if !strings.Contains(outside, "color:#ffffff;\">Outside") {
		t.Error("the design's text color was lost outside the box")
	}
	if strings.Contains(inside, "color:#ffffff") || strings.Contains(inside, "#ffff99") {
		t.Errorf("unreadable colors in the box: %s", inside)
	}
	if !strings.Contains(inside, "color:#ff0000") {
		t.Error("a color chosen for the block itself must stand")
	}
}
