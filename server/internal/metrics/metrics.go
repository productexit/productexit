// Package metrics holds the process's Prometheus metrics. The API serves them
// at /metrics behind a bearer token; docs/MONITORING.md lists them and
// deploy/monitoring/alerts.yml alerts on them.
//
// Label values must come from fixed sets: route patterns, never paths, and
// never ids, addresses or error text.
package metrics

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const namespace = "productexit"

var registry = prometheus.NewRegistry()

var (
	httpRequests = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: namespace, Name: "http_requests_total", Help: "HTTP requests by method, route pattern and status.",
	}, []string{"method", "route", "status"})
	httpDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: namespace, Name: "http_request_duration_seconds", Help: "HTTP request latency by method and route pattern.",
		Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 30},
	}, []string{"method", "route"})
	escrowSyncFailures = prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: namespace, Name: "escrow_sync_failures_total",
		Help: "Escrow.com transactions that could not be mirrored: sync, webhook and refresh failures and mismatches.",
	})
	emailFailures = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: namespace, Name: "email_delivery_failures_total",
		Help: "Failed outbox deliveries: outcome retry is tried again, gave_up marks the row failed.",
	}, []string{"outcome"})
	boostOverspend = prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: namespace, Name: "boost_overspend_total",
		Help: "Boosts whose Meta spend went more than 2% over their media budget (counted once per boost).",
	})
	boostSpendGuardHolds = prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: namespace, Name: "boost_spend_guard_holds_total",
		Help: "Boost launches held because open media budgets would pass boost_max_open_budget_cents.",
	})
	boostLaunchGaveUp = prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: namespace, Name: "boost_launch_gave_up_total",
		Help: "Boosts the Marketing API launcher stopped retrying after repeated failures (a staff task is open).",
	})
)

// Outcomes of a failed email delivery.
const (
	EmailRetry  = "retry"
	EmailGaveUp = "gave_up"
)

func init() {
	registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		httpRequests, httpDuration, escrowSyncFailures, emailFailures,
		boostOverspend, boostSpendGuardHolds, boostLaunchGaveUp,
		loopRuns, loopErrors, loopLastRun, loopLastSuccess, loopInterval, loopRegistered, loopLeader,
	)
	// Present at zero, so the first failure shows as an increase.
	emailFailures.WithLabelValues(EmailRetry)
	emailFailures.WithLabelValues(EmailGaveUp)
}

// Handler serves the metrics, plus those of any extra collectors.
func Handler(extra ...prometheus.Collector) http.Handler {
	gatherers := prometheus.Gatherers{registry}
	if len(extra) > 0 {
		own := prometheus.NewRegistry()
		own.MustRegister(extra...)
		gatherers = append(gatherers, own)
	}
	return promhttp.HandlerFor(gatherers, promhttp.HandlerOpts{ErrorHandling: promhttp.ContinueOnError})
}

// ObserveHTTP records one finished request. route is the router's pattern.
func ObserveHTTP(method, route string, status int, took time.Duration) {
	method = knownMethod(method)
	httpRequests.WithLabelValues(method, route, strconv.Itoa(status)).Inc()
	httpDuration.WithLabelValues(method, route).Observe(took.Seconds())
}

// InitRoute creates a route's counters at zero for the given statuses, so an
// alert on increase() also catches the first one.
func InitRoute(method, route string, statuses ...int) {
	for _, status := range statuses {
		httpRequests.WithLabelValues(knownMethod(method), route, strconv.Itoa(status))
	}
}

// knownMethod keeps a made-up method from creating new series.
func knownMethod(m string) string {
	switch m {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return m
	default:
		return "other"
	}
}

// EscrowSyncFailed counts an Escrow.com transaction that could not be mirrored.
func EscrowSyncFailed() { escrowSyncFailures.Inc() }

// EmailFailed counts a failed delivery; outcome is EmailRetry or EmailGaveUp.
func EmailFailed(outcome string) { emailFailures.WithLabelValues(outcome).Inc() }

// BoostOverspent counts a boost whose spend passed its media budget by more than 2%.
func BoostOverspent() { boostOverspend.Inc() }

// BoostSpendGuardHeld counts a launch held by the open-budget guard.
func BoostSpendGuardHeld() { boostSpendGuardHolds.Inc() }

// BoostLaunchGaveUp counts a boost the launcher stopped retrying.
func BoostLaunchGaveUp() { boostLaunchGaveUp.Inc() }
