// Package safego keeps a panic in background work from ending the process. The
// HTTP server recovers panics in handlers; nothing else does, so every loop
// iteration and every goroutine goes through here.
package safego

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"

	"github.com/productexit/productexit/server/internal/errtrack"
	"github.com/productexit/productexit/server/internal/metrics"
)

// Call runs fn and turns a panic into an error, after logging it with its
// stack. Use it per item in a queue, so the failed item can be recorded or
// skipped and the ones behind it still run.
func Call(ctx context.Context, task string, fn func() error) (err error) {
	defer func() {
		if v := recover(); v != nil {
			slog.ErrorContext(ctx, "panic recovered", "task", task, "panic", fmt.Sprint(v), "stack", string(debug.Stack()))
			errtrack.CapturePanic(ctx, v, errtrack.Tags{"task": task})
			metrics.Panicked(ctx)
			err = fmt.Errorf("panic in %s: %v", task, v)
		}
	}()
	return fn()
}

// Run runs fn, logging and swallowing a panic. Wrap each iteration of a
// background loop in it, never the whole loop, which would stop for good.
func Run(ctx context.Context, task string, fn func()) {
	_ = Call(ctx, task, func() error {
		fn()
		return nil
	})
}

// Go runs fn in a new goroutine under Run.
func Go(ctx context.Context, task string, fn func()) {
	go Run(ctx, task, fn)
}
