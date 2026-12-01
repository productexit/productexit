package service

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"time"

	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/models"
)

const (
	// maxFailedLogins is the hard lock: failures for one email from one client
	// address. It is per address so someone elsewhere can't lock the owner out.
	maxFailedLogins = 10
	// maxFailedLoginsAnyIP is the email-wide backstop across all addresses, so
	// guessing spread over many IPs is still slowed.
	maxFailedLoginsAnyIP = 50
	loginLockWindow      = 15 * time.Minute
	lockEmailBackoff     = 24 * time.Hour
)

// LoginMeta describes where a sign-in attempt came from.
type LoginMeta struct {
	IP        string
	UserAgent string
}

// loginLocked reports whether this email has too many recent failed sign-ins,
// either from this client address or, at a higher count, from all addresses.
func (s *AuthService) loginLocked(ctx context.Context, email, ip string) (bool, error) {
	var fromIP, all int
	err := s.pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE COALESCE(data->>'ip', '') = $3), count(*) FROM audit_log
		WHERE action = 'login_failed' AND entity = 'login' AND entity_id = $1 AND created_at > now() - $2::interval`,
		email, loginLockWindow.String(), ip).Scan(&fromIP, &all)
	return fromIP >= maxFailedLogins || all >= maxFailedLoginsAnyIP, err
}

// recordFailedLogin writes the attempt to the audit log (never the password).
// The attempt that reaches the limit starts the lockout and, once a day, emails
// the owner. Failures here are logged, not returned: they must not change the
// answer to the caller.
func (s *AuthService) recordFailedLogin(ctx context.Context, user *models.User, email string, meta LoginMeta) {
	data, _ := json.Marshal(map[string]string{"ip": meta.IP, "userAgent": meta.UserAgent})
	var actor any
	if user != nil {
		actor = user.ID
	}
	if _, err := s.pool.Exec(ctx,
		`INSERT INTO audit_log (actor_id, action, entity, entity_id, data) VALUES ($1, 'login_failed', 'login', $2, $3)`,
		actor, email, data); err != nil {
		slog.ErrorContext(ctx, "record failed login", "err", err)
		return
	}
	if user == nil {
		return
	}
	locked, err := s.loginLocked(ctx, email, meta.IP)
	if err != nil || !locked {
		return
	}
	// Only the attempt that crosses the line sends the email, and only if none
	// went out in the last day.
	var already bool
	if err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM audit_log
		               WHERE action = 'login_locked' AND entity = 'login' AND entity_id = $1 AND created_at > now() - $2::interval)`,
		email, lockEmailBackoff.String()).Scan(&already); err != nil || already {
		return
	}
	if _, err := s.pool.Exec(ctx,
		`INSERT INTO audit_log (actor_id, action, entity, entity_id, data) VALUES ($1, 'login_locked', 'login', $2, $3)`,
		user.ID, email, data); err != nil {
		slog.ErrorContext(ctx, "record login lockout", "err", err)
		return
	}
	s.sendAsync(ctx, *user, emailtpl.LoginLocked, map[string]string{"Minutes": strconv.Itoa(int(loginLockWindow / time.Minute))})
}
