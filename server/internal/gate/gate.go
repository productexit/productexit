// Package gate limits how many expensive jobs run at once, so a burst of
// requests waits its turn instead of using up the server's memory.
package gate

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/productexit/productexit/server/internal/apierr"
)

// Gate lets n jobs in at a time.
type Gate struct {
	slots chan struct{}
	wait  time.Duration
	bytes int64
}

var held atomic.Int64

// Held is about how much memory the jobs running now may use, for the gates
// that say (Using).
func Held() int64 { return held.Load() }

// Using notes how much memory one job of this gate may use.
func (g *Gate) Using(bytes int64) *Gate {
	g.bytes = bytes
	return g
}

// New returns a gate for n jobs. A caller waits at most wait for its turn.
func New(n int, wait time.Duration) *Gate {
	return &Gate{slots: make(chan struct{}, n), wait: wait}
}

// Enter waits for a turn and returns the function that ends it. When the wait
// is over it answers 503, which clients may retry.
func (g *Gate) Enter(ctx context.Context) (leave func(), err error) {
	enter := func() (func(), error) {
		held.Add(g.bytes)
		return func() {
			held.Add(-g.bytes)
			<-g.slots
		}, nil
	}
	select {
	case g.slots <- struct{}{}:
		return enter()
	default:
	}
	timer := time.NewTimer(g.wait)
	defer timer.Stop()
	select {
	case g.slots <- struct{}{}:
		return enter()
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		e := apierr.Unavailable("Product Exit is busy right now. Try again in a moment.")
		e.RetryAfter = 5 * time.Second
		return nil, e
	}
}

// Busy reports whether err is Enter's answer to a wait that was too long.
func Busy(err error) bool {
	var e *apierr.Error
	return errors.As(err, &e) && e.Status == 503
}
