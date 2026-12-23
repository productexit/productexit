package safego

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
)

// Each runs fn for every item, even after one fails or panics, so a bad row
// never holds up the rows behind it. Each failure is logged. The joined errors
// are returned for the caller to report (metrics.Fail). It stops early only
// when ctx ends.
func Each[T any](ctx context.Context, task string, items []T, fn func(T) error) error {
	var errs []error
	for _, item := range items {
		if ctx.Err() != nil {
			return errors.Join(append(errs, ctx.Err())...)
		}
		if err := Call(ctx, task, func() error { return fn(item) }); err != nil {
			slog.ErrorContext(ctx, task+": item failed", "err", err)
			errs = append(errs, fmt.Errorf("%s: %w", task, err))
		}
	}
	return errors.Join(errs...)
}
