package emailtpl_test

import (
	"strings"
	"testing"

	"github.com/productexit/productexit/server/internal/emailtpl"
)

func TestHTMLEscapesUntrustedText(t *testing.T) {
	body := "Hi <b>Sam</b>,\n\nAn offer on \"<script>alert(1)</script> & Co\" arrived.\nSee https://x.example/a?b=1&c=2.\n\nhttps://x.example/deals/1"
	out := emailtpl.HTML("Offer <i>", body, "\n--\nUnsubscribe from offer emails: https://x.example/u?t=1&v=2\n", "https://x.example/deals/1")
	for _, bad := range []string{"<script>", "<b>Sam", "<i>"} {
		if strings.Contains(out, bad) {
			t.Fatalf("unescaped %q in:\n%s", bad, out)
		}
	}
	for _, want := range []string{"&lt;script&gt;alert(1)&lt;/script&gt; &amp; Co", `href="https://x.example/a?b=1&amp;c=2"`,
		`Open on Product Exit`, `>Unsubscribe from offer emails</a>`, `href="https://x.example/u?t=1&amp;v=2"`, "Product Exit"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}

func TestHTMLIgnoresNonHTTPLinks(t *testing.T) {
	out := emailtpl.HTML("s", "javascript:alert(1) and ftp://x", "", "")
	if strings.Contains(out, "<a ") {
		t.Fatalf("unexpected anchor: %s", out)
	}
}
