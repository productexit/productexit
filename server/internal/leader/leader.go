// Package leader picks one API instance to run each background loop.
//
// Every instance starts the same Run* loops. An Elector holds one dedicated
// Postgres connection (never a pool connection, because a session advisory
// lock belongs to the connection that took it) and takes one session-level
// advisory lock per loop name, so different loops can lead on different
// instances. Before each iteration metrics.Loop.Run asks Lead, which re-checks
// the lock on that connection. If the connection drops, the server releases
// the locks; the elector stops leading everything, reconnects with backoff and
// competes again. Watch retries free locks every few seconds, so a loop whose
// leader died is picked up quickly even when its own interval is hours.
//
// Leadership is an optimisation, not a guarantee: two instances can overlap
// for an iteration (a leader that lost its connection mid-iteration finishes
// it), so loops must stay safe to run concurrently (SKIP LOCKED, unique keys).
//
// DATABASE_URL must be a direct or session-mode connection: a transaction
// pooler hands each statement to any server connection, which breaks session
// locks.
package leader

import (
	"context"
	"hash/fnv"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/safego"
)

// lockSpace is the first half of every two-key advisory lock this package
// takes, so loop locks can't collide with other advisory locks (migrations use
// the one-key form).
const lockSpace int32 = 0x4c454144 // "LEAD"

const (
	checkTimeout = 5 * time.Second
	minBackoff   = time.Second
	maxBackoff   = 30 * time.Second
)

// lockKey maps a loop name to the second key.
func lockKey(name string) int32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	return int32(h.Sum32() & 0x7fffffff)
}

// holdSQL returns true when this session holds the lock, taking it if free.
// Session advisory locks stack, so it checks pg_locks first instead of
// calling pg_try_advisory_lock again on a lock already held.
const holdSQL = `
SELECT CASE WHEN EXISTS (
	SELECT 1 FROM pg_locks
	WHERE locktype = 'advisory' AND pid = pg_backend_pid() AND granted
	  AND objsubid = 2 AND classid::bigint = $1 AND objid::bigint = $2
) THEN true ELSE pg_try_advisory_lock($1::int, $2::int) END`

// Elector holds the leader locks of this instance. It is safe for concurrent
// use; queries on its connection are serialised.
type Elector struct {
	url    string
	logger *slog.Logger

	mu       sync.Mutex
	conn     *pgx.Conn
	held     map[string]bool // every loop asked about; true while led
	closed   bool
	nextDial time.Time
	backoff  time.Duration
}

// New returns an elector for databaseURL. It connects lazily.
func New(databaseURL string, logger *slog.Logger) *Elector {
	if logger == nil {
		logger = slog.Default()
	}
	return &Elector{url: databaseURL, logger: logger, held: map[string]bool{}}
}

// Lead reports whether this instance leads loop, taking the lock if it is
// free. Any error (no database, a dropped connection) means "not leading".
func (e *Elector) Lead(ctx context.Context, loop string) (leads bool) {
	defer func() {
		if v := recover(); v != nil {
			e.logger.ErrorContext(ctx, "leader check panicked", "loop", loop, "panic", v)
			leads = false
		}
	}()
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, ok := e.held[loop]; !ok {
		e.held[loop] = false
		metrics.SetLeader(loop, false)
	}
	if ctx.Err() != nil || e.closed {
		return false
	}
	return e.checkLocked(ctx, loop)
}

// Watch re-checks every lock each interval until ctx ends: it notices a
// dropped connection and takes over loops whose leader went away.
func (e *Elector) Watch(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		safego.Run(ctx, "leader election", func() { e.refresh(ctx) })
	}
}

func (e *Elector) refresh(ctx context.Context) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return
	}
	for loop := range e.held {
		if ctx.Err() != nil {
			return
		}
		e.checkLocked(ctx, loop)
		if e.conn == nil {
			return // no connection: the next tick tries again
		}
	}
}

// checkLocked runs holdSQL for one loop. e.mu must be held.
func (e *Elector) checkLocked(ctx context.Context, loop string) bool {
	if e.conn == nil && !e.dialLocked(ctx) {
		return false
	}
	qctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	var ok bool
	if err := e.conn.QueryRow(qctx, holdSQL, lockSpace, lockKey(loop)).Scan(&ok); err != nil {
		if ctx.Err() == nil {
			e.logger.WarnContext(ctx, "leader lock check failed; giving up every loop until reconnected", "loop", loop, "err", err)
		}
		e.dropLocked()
		return false
	}
	e.setLocked(ctx, loop, ok)
	return ok
}

func (e *Elector) setLocked(ctx context.Context, loop string, leads bool) {
	if e.held[loop] != leads {
		if leads {
			e.logger.InfoContext(ctx, "leading background loop", "loop", loop)
		} else {
			e.logger.InfoContext(ctx, "another instance leads background loop", "loop", loop)
		}
	}
	e.held[loop] = leads
	metrics.SetLeader(loop, leads)
}

func (e *Elector) dialLocked(ctx context.Context) bool {
	if time.Now().Before(e.nextDial) {
		return false
	}
	cfg, err := pgx.ParseConfig(e.url)
	if err == nil {
		cfg.RuntimeParams["application_name"] = "productexit-leader"
		// A hung statement must not hold e.mu (and every loop) for long.
		cfg.RuntimeParams["statement_timeout"] = "5000"
		dctx, cancel := context.WithTimeout(ctx, checkTimeout)
		var conn *pgx.Conn
		conn, err = pgx.ConnectConfig(dctx, cfg)
		cancel()
		if err == nil {
			e.conn = conn
			e.backoff = 0
			return true
		}
	}
	if e.backoff == 0 {
		e.backoff = minBackoff
	} else if e.backoff *= 2; e.backoff > maxBackoff {
		e.backoff = maxBackoff
	}
	e.nextDial = time.Now().Add(e.backoff)
	if ctx.Err() == nil {
		e.logger.WarnContext(ctx, "leader connection failed", "err", err, "retry_in", e.backoff)
	}
	return false
}

// dropLocked closes the connection, which releases its locks on the server,
// and stops leading everything.
func (e *Elector) dropLocked() {
	if e.conn != nil {
		cctx, cancel := context.WithTimeout(context.Background(), time.Second)
		_ = e.conn.Close(cctx)
		cancel()
		e.conn = nil
	}
	for loop := range e.held {
		e.held[loop] = false
		metrics.SetLeader(loop, false)
	}
	// Reconnect at once on the next check; only failed dials back off.
}

// Close releases every lock and the connection. Lead returns false afterwards.
func (e *Elector) Close(ctx context.Context) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.closed = true
	if e.conn != nil {
		qctx, cancel := context.WithTimeout(ctx, checkTimeout)
		_, _ = e.conn.Exec(qctx, "SELECT pg_advisory_unlock_all()")
		cancel()
	}
	e.dropLocked()
}
