package metrics_test

import (
	"context"
	"testing"
	"time"

	"github.com/productexit/productexit/server/internal/metrics"
)

type fixedGate bool

func (g fixedGate) Lead(_ context.Context, loop string) bool {
	metrics.SetLeader(loop, bool(g))
	return bool(g)
}

// A follower skips the iteration and records no run, so the stalled-loop
// alerts only see the leader's.
func TestGateSkipsFollowerIterations(t *testing.T) {
	loop := metrics.NewLoop("gate_test_loop", time.Minute)
	ran := 0
	get := func(name string) float64 {
		return value(t, scrape(metrics.Handler()), "productexit_"+name+`{loop="gate_test_loop"}`)
	}

	loop.Run(metrics.WithGate(context.Background(), fixedGate(false)), func(context.Context) { ran++ })
	if ran != 0 || get("loop_runs_total") != 0 || get("loop_last_run_timestamp_seconds") != 0 || get("loop_leader") != 0 {
		t.Fatalf("follower ran: ran=%d runs=%v leader=%v", ran, get("loop_runs_total"), get("loop_leader"))
	}

	loop.Run(metrics.WithGate(context.Background(), fixedGate(true)), func(context.Context) { ran++ })
	if ran != 1 || get("loop_runs_total") != 1 || get("loop_leader") != 1 {
		t.Fatalf("leader: ran=%d runs=%v leader=%v", ran, get("loop_runs_total"), get("loop_leader"))
	}

	// No gate (tests, tools): always runs and counts as leading.
	metrics.SetLeader("gate_test_loop", false)
	loop.Run(context.Background(), func(context.Context) { ran++ })
	if ran != 2 || get("loop_leader") != 1 {
		t.Fatalf("ungated: ran=%d leader=%v", ran, get("loop_leader"))
	}
}
