// Package errtrack sends errors and panics to Sentry. It is off until Init is
// given a DSN, and every function is then a no-op.
//
// Events are rebuilt from an allowlist before they are sent (see sanitize), so
// request bodies, headers, cookies, URLs, user records, breadcrumbs, local
// variables and host names can't leave the process, whatever the SDK collects.
package errtrack

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// Options configure error tracking.
type Options struct {
	// DSN of the Sentry project. Empty leaves tracking off.
	DSN         string
	Environment string
	Release     string
	// Transport replaces the network transport, for tests.
	Transport sentry.Transport
}

// Tags label an event. Only the keys in allowedTags are sent.
type Tags map[string]string

var allowedTags = []string{"task", "loop", "source", "method", "route", "request_id"}

// How often the same error may be sent again. A broken loop or route would
// otherwise use up the project's quota in minutes.
const (
	requestRepeat = time.Minute
	taskRepeat    = 15 * time.Minute
	maxRemembered = 500
)

type reporter struct {
	client *sentry.Client

	mu   sync.Mutex
	seen map[string]time.Time
	now  func() time.Time
}

var current atomic.Pointer[reporter]

// Init turns error tracking on when a DSN is given. A bad DSN is returned as
// an error and leaves tracking off; the message never repeats the DSN.
func Init(o Options) error {
	if strings.TrimSpace(o.DSN) == "" {
		current.Store(nil)
		return nil
	}
	client, err := sentry.NewClient(sentry.ClientOptions{
		Dsn:         strings.TrimSpace(o.DSN),
		Environment: o.Environment,
		Release:     o.Release,
		Transport:   o.Transport,
		// No automatic context, source lines, module list or request data.
		Integrations:           func([]sentry.Integration) []sentry.Integration { return nil },
		SendDefaultPII:         false,
		MaxBreadcrumbs:         -1,
		DisableClientReports:   true,
		DisableTelemetryBuffer: true,
		BeforeSend:             sanitize,
	})
	if err != nil {
		current.Store(nil)
		return errors.New("SENTRY_DSN is not a valid Sentry DSN")
	}
	current.Store(&reporter{client: client, seen: map[string]time.Time{}, now: time.Now})
	return nil
}

// Enabled reports whether events are being sent.
func Enabled() bool { return current.Load() != nil }

// Flush waits for queued events to be sent, for use at shutdown.
func Flush(timeout time.Duration) {
	if r := current.Load(); r != nil {
		r.client.Flush(timeout)
	}
}

// Capture reports an error from background work.
func Capture(ctx context.Context, err error, tags Tags) {
	if r := current.Load(); r != nil && err != nil {
		r.capture(err, sentry.LevelError, withRequestID(ctx, tags), taskRepeat)
	}
}

// CapturePanic reports a recovered panic. Call it from the deferred function
// that recovered, so the stack still shows where it happened.
func CapturePanic(ctx context.Context, value any, tags Tags) {
	if r := current.Load(); r != nil && value != nil {
		r.capture(panicError{fmt.Sprint(value)}, sentry.LevelFatal, withRequestID(ctx, tags), requestRepeat)
	}
}

// CaptureRequest reports an unexpected error that became a 500. Only the method
// and the route pattern identify the request, never its URL.
func CaptureRequest(req *http.Request, err error) {
	r := current.Load()
	if r == nil || err == nil || req == nil {
		return
	}
	// The visitor went away: nothing is broken.
	if errors.Is(err, context.Canceled) && req.Context().Err() != nil {
		return
	}
	r.capture(err, sentry.LevelError, withRequestID(req.Context(), RequestTags(req)), requestRepeat)
}

// CaptureRequestPanic reports a panic in a request handler.
func CaptureRequestPanic(req *http.Request, value any) {
	CapturePanic(req.Context(), value, RequestTags(req))
}

// RequestTags describe a request without anything the visitor sent.
func RequestTags(req *http.Request) Tags {
	route := ""
	if rctx := chi.RouteContext(req.Context()); rctx != nil {
		route = rctx.RoutePattern()
	}
	if route == "" {
		route = "unmatched"
	}
	return Tags{"method": req.Method, "route": route}
}

func withRequestID(ctx context.Context, tags Tags) Tags {
	id := middleware.GetReqID(ctx)
	if id == "" {
		return tags
	}
	out := Tags{}
	for k, v := range tags {
		out[k] = v
	}
	// chi's ids start with the host name; only the counter is kept.
	if i := strings.LastIndexByte(id, '-'); i >= 0 {
		id = id[i+1:]
	}
	out["request_id"] = id
	return out
}

type panicError struct{ msg string }

func (e panicError) Error() string { return "panic: " + e.msg }

func (r *reporter) capture(err error, level sentry.Level, tags Tags, repeat time.Duration) {
	key := tags["task"] + "|" + tags["loop"] + "|" + tags["route"] + "|" + fmt.Sprintf("%T|", err) + Scrub(err.Error())
	if !r.allow(key, repeat) {
		return
	}
	scope := sentry.NewScope()
	for _, k := range allowedTags {
		if v := tags[k]; v != "" {
			scope.SetTag(k, v)
		}
	}
	scope.SetLevel(level)
	r.client.CaptureException(err, &sentry.EventHint{OriginalException: err}, scope)
}

func (r *reporter) allow(key string, repeat time.Duration) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	if until, ok := r.seen[key]; ok && now.Before(until) {
		return false
	}
	if len(r.seen) >= maxRemembered {
		clear(r.seen)
	}
	r.seen[key] = now.Add(repeat)
	return true
}

// sanitize builds the event that is actually sent, copying only what is safe.
func sanitize(in *sentry.Event, _ *sentry.EventHint) *sentry.Event {
	out := &sentry.Event{
		EventID:     in.EventID,
		Timestamp:   in.Timestamp,
		Level:       in.Level,
		Platform:    in.Platform,
		Release:     in.Release,
		Environment: in.Environment,
		Sdk:         in.Sdk,
		Message:     Scrub(in.Message),
		Tags:        map[string]string{},
	}
	for _, k := range allowedTags {
		if v := in.Tags[k]; v != "" {
			out.Tags[k] = Scrub(v)
		}
	}
	// The route pattern holds placeholders such as {token}, not values.
	if route := in.Tags["route"]; route != "" {
		out.Tags["route"] = route
		out.Transaction = strings.TrimSpace(in.Tags["method"] + " " + route)
	}
	for _, e := range in.Exception {
		clean := sentry.Exception{Type: e.Type, Value: Scrub(e.Value), Module: e.Module}
		if e.Stacktrace != nil {
			st := &sentry.Stacktrace{}
			for _, f := range e.Stacktrace.Frames {
				file := f.Filename
				if f.AbsPath != "" {
					file = f.AbsPath
				}
				// Two path segments: enough to find the file, without the
				// build machine's directories.
				if file != "" {
					file = path.Join(path.Base(path.Dir(file)), path.Base(file))
				}
				st.Frames = append(st.Frames, sentry.Frame{
					Function: f.Function, Module: f.Module, Filename: file, Lineno: f.Lineno, InApp: f.InApp,
				})
			}
			clean.Stacktrace = st
		}
		out.Exception = append(out.Exception, clean)
	}
	return out
}
