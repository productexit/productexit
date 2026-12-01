package httpserver

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/productexit/productexit/server/internal/service"
)

func TestStampSigningTakesTheRequest(t *testing.T) {
	r := httptest.NewRequest("POST", "/", nil)
	r.RemoteAddr = "203.0.113.5:4000"
	r.Header.Set("User-Agent", "browser\xff"+strings.Repeat("x", 400))
	// Neither a client's headers nor its body choose the recorded address.
	r.Header.Set("X-Forwarded-For", "198.51.100.1")
	s := service.Signing{IP: "198.51.100.2"}
	(&handlers{}).stampSigning(r, &s)
	if s.IP != "203.0.113.5" || len([]rune(s.UserAgent)) != 300 || !strings.HasPrefix(s.UserAgent, "browserx") {
		t.Fatalf("stamped %q %q", s.IP, s.UserAgent)
	}
}
