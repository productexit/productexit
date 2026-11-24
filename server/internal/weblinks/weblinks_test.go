package weblinks

import (
	"testing"

	"github.com/productexit/productexit/server/internal/models"
)

func TestSocials(t *testing.T) {
	got, msg := Socials(map[string]string{
		"youtube": "www.youtube.com/@acme", "github": " https://github.com/acme#readme ", "x": "https://twitter.com/acme", "tiktok": "",
	})
	if msg != "" || len(got) != 3 {
		t.Fatalf("got %+v, %q", got, msg)
	}
	if got[0].Platform != "github" || got[0].URL != "https://github.com/acme" || got[2].URL != "https://www.youtube.com/@acme" {
		t.Fatalf("order/normalize: %+v", got)
	}
	for platform, in := range map[string]string{
		"github":    "https://evil.example/github.com",
		"x":         "https://x.com.evil.io/acme",
		"instagram": "javascript:alert(1)",
		"facebook":  "https://user:pw@facebook.com/a",
		"tiktok":    "ftp://tiktok.com/@a",
		"youtube":   "not a url",
		"nope":      "https://github.com/a",
	} {
		if got, msg := Socials(map[string]string{platform: in}); msg == "" {
			t.Errorf("%s %q accepted: %+v", platform, in, got)
		}
	}
}

func TestLinks(t *testing.T) {
	got, msg := Links([]models.LabeledLink{{Label: " Docs ", URL: "docs.example.com/start"}, {}})
	if msg != "" || len(got) != 1 || got[0].Label != "Docs" || got[0].URL != "https://docs.example.com/start" {
		t.Fatalf("got %+v, %q", got, msg)
	}
	if _, msg := Links([]models.LabeledLink{{Label: "", URL: "https://a.com"}}); msg == "" {
		t.Error("missing label accepted")
	}
	for _, bad := range []string{"javascript:alert(1)", "data:text/html,x", "mailto:a@b.co", "localhost", "https://"} {
		if _, msg := Links([]models.LabeledLink{{Label: "x", URL: bad}}); msg == "" {
			t.Errorf("%q accepted", bad)
		}
	}
	many := make([]models.LabeledLink, 11)
	for i := range many {
		many[i] = models.LabeledLink{Label: "a", URL: "https://a.com"}
	}
	if _, msg := Links(many); msg == "" {
		t.Error("11 links accepted")
	}
	if got, _ := Links([]models.LabeledLink{{Label: "Site", URL: "localhost:3000/x"}}); got != nil {
		t.Error("localhost accepted")
	}
}
