package httpserver

import (
	"errors"
	"testing"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/service"
)

func TestSessionEnded(t *testing.T) {
	cases := map[string]struct {
		err  error
		want bool
	}{
		"invalid session": {apierr.Unauthorized("expired"), true},
		"suspended":       {apierr.New(403, service.CodeAccountSuspended, "suspended"), true},
		"server error":    {errors.New("connection reset"), false},
		"rate limited":    {apierr.New(429, "RATE_LIMITED", "slow down"), false},
	}
	for name, c := range cases {
		if got := sessionEnded(c.err); got != c.want {
			t.Errorf("%s: sessionEnded = %v, want %v", name, got, c.want)
		}
	}
}
