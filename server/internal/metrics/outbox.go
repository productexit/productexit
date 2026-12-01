package metrics

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// OutboxStats is the state of the email outbox.
type OutboxStats struct {
	// Pending rows, including ones scheduled for later.
	Pending int64
	// Due pending rows, and how long the oldest of them has been due.
	Due          int64
	OldestDueAge time.Duration
	// Failed rows: delivery was given up on.
	Failed int64
}

const (
	outboxCacheFor = 15 * time.Second
	outboxTimeout  = 3 * time.Second
)

var (
	outboxRowsDesc = prometheus.NewDesc(namespace+"_email_outbox_rows", "Email outbox rows by status.", []string{"status"}, nil)
	outboxDueDesc  = prometheus.NewDesc(namespace+"_email_outbox_due_rows", "Pending emails that are due to be sent.", nil, nil)
	outboxAgeDesc  = prometheus.NewDesc(namespace+"_email_outbox_oldest_due_age_seconds", "How long the oldest due email has waited.", nil, nil)
	outboxUpDesc   = prometheus.NewDesc(namespace+"_email_outbox_up", "1 when the outbox could be read, 0 when it could not.", nil, nil)
)

type outboxCollector struct {
	read func(context.Context) (OutboxStats, error)

	mu    sync.Mutex
	at    time.Time
	stats OutboxStats
	ok    bool
}

// NewOutboxCollector reads the outbox when scraped, at most once every few
// seconds.
func NewOutboxCollector(read func(context.Context) (OutboxStats, error)) prometheus.Collector {
	return &outboxCollector{read: read}
}

func (c *outboxCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- outboxRowsDesc
	ch <- outboxDueDesc
	ch <- outboxAgeDesc
	ch <- outboxUpDesc
}

func (c *outboxCollector) Collect(ch chan<- prometheus.Metric) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Since(c.at) > outboxCacheFor {
		ctx, cancel := context.WithTimeout(context.Background(), outboxTimeout)
		defer cancel()
		stats, err := c.read(ctx)
		if err != nil {
			slog.Error("metrics: read email outbox", "err", err)
		}
		c.at, c.stats, c.ok = time.Now(), stats, err == nil
	}
	gauge := func(d *prometheus.Desc, v float64, labels ...string) {
		ch <- prometheus.MustNewConstMetric(d, prometheus.GaugeValue, v, labels...)
	}
	if !c.ok {
		// No counts at all: a zero would look like an empty outbox.
		gauge(outboxUpDesc, 0)
		return
	}
	gauge(outboxUpDesc, 1)
	gauge(outboxRowsDesc, float64(c.stats.Pending), "pending")
	gauge(outboxRowsDesc, float64(c.stats.Failed), "failed")
	gauge(outboxDueDesc, float64(c.stats.Due))
	gauge(outboxAgeDesc, c.stats.OldestDueAge.Seconds())
}
