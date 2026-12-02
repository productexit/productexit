package metrics

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/productexit/productexit/server/internal/errtrack"
)

func loopGauge(name, help string) *prometheus.GaugeVec {
	return prometheus.NewGaugeVec(prometheus.GaugeOpts{Namespace: namespace, Name: name, Help: help}, []string{"loop"})
}

func loopCounter(name, help string) *prometheus.CounterVec {
	return prometheus.NewCounterVec(prometheus.CounterOpts{Namespace: namespace, Name: name, Help: help}, []string{"loop"})
}

var (
	loopRuns        = loopCounter("loop_runs_total", "Finished iterations of a background loop.")
	loopErrors      = loopCounter("loop_errors_total", "Errors and panics in a background loop, including ones it carried on from.")
	loopLastRun     = loopGauge("loop_last_run_timestamp_seconds", "When the loop last finished an iteration; 0 before the first.")
	loopLastSuccess = loopGauge("loop_last_success_timestamp_seconds", "When the loop last finished an iteration with no errors; 0 before the first.")
	loopInterval    = loopGauge("loop_interval_seconds", "How often the loop is meant to run.")
	loopRegistered  = loopGauge("loop_registered_timestamp_seconds", "When the loop started in this process.")
	loopLeader      = loopGauge("loop_leader", "1 while this instance holds the loop's leader lock and runs it, 0 while another instance does.")
)

// Gate decides whether this instance runs a loop's next iteration. The leader
// package implements it with a Postgres advisory lock per loop.
type Gate interface {
	Lead(ctx context.Context, loop string) bool
}

type gateKey struct{}

// WithGate makes every Loop.Run under ctx ask g first and skip the iteration
// (recording nothing) when this instance is not the loop's leader. Without a
// gate every iteration runs, as in tests.
func WithGate(ctx context.Context, g Gate) context.Context {
	return context.WithValue(ctx, gateKey{}, g)
}

// SetLeader reports whether this instance leads the loop.
func SetLeader(loop string, leads bool) {
	v := 0.0
	if leads {
		v = 1
	}
	loopLeader.WithLabelValues(loop).Set(v)
}

// Loop is one background loop's metrics.
type Loop struct{ name string }

// NewLoop registers a loop that runs every interval. Call it where the loop
// starts, so a loop that never completes an iteration is still visible.
func NewLoop(name string, interval time.Duration) *Loop {
	loopRuns.WithLabelValues(name)
	loopErrors.WithLabelValues(name)
	loopLastRun.WithLabelValues(name)
	loopLastSuccess.WithLabelValues(name)
	loopInterval.WithLabelValues(name).Set(interval.Seconds())
	loopRegistered.WithLabelValues(name).Set(seconds(time.Now()))
	loopLeader.WithLabelValues(name)
	return &Loop{name: name}
}

type iteration struct {
	loop   string
	failed atomic.Bool
}

type iterationKey struct{}

// Run runs one iteration. Anything below it that is given fn's context can
// record a failure with Fail, even if it then carries on.
//
// Under a Gate (WithGate) an instance that does not lead the loop skips the
// iteration: fn does not run and the run and timestamp metrics stay as they
// were, so the stalled-loop alerts look at the leader across instances.
func (l *Loop) Run(ctx context.Context, fn func(ctx context.Context)) {
	if g, ok := ctx.Value(gateKey{}).(Gate); ok && g != nil {
		if !g.Lead(ctx, l.name) {
			return
		}
	} else {
		SetLeader(l.name, true)
	}
	it := &iteration{loop: l.name}
	finished := false
	defer func() {
		now := seconds(time.Now())
		loopRuns.WithLabelValues(l.name).Inc()
		loopLastRun.WithLabelValues(l.name).Set(now)
		// An iteration cut short by shutdown or a panic is not a success.
		if finished && !it.failed.Load() && ctx.Err() == nil {
			loopLastSuccess.WithLabelValues(l.name).Set(now)
		}
	}()
	fn(context.WithValue(ctx, iterationKey{}, it))
	finished = true
}

// Fail records an error that background work logged and carried on from: it
// counts against the running loop and is sent to error tracking. Errors caused
// by shutting down are ignored. The caller still does the logging.
func Fail(ctx context.Context, err error) {
	if err == nil || (ctx.Err() != nil && errors.Is(err, context.Canceled)) {
		return
	}
	tags := errtrack.Tags{}
	if it := count(ctx); it != nil {
		tags["loop"] = it.loop
	}
	errtrack.Capture(ctx, err, tags)
}

// Panicked counts a recovered panic against the running loop. safego, which
// calls it, has already reported the panic itself.
func Panicked(ctx context.Context) { count(ctx) }

func count(ctx context.Context) *iteration {
	it, _ := ctx.Value(iterationKey{}).(*iteration)
	if it != nil {
		it.failed.Store(true)
		loopErrors.WithLabelValues(it.loop).Inc()
	}
	return it
}

func seconds(t time.Time) float64 { return float64(t.UnixNano()) / 1e9 }
