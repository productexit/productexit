package service

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/repos"
)

// WaitlistService holds the launch waitlist and its platform_settings toggle.
type WaitlistService struct {
	pool *pgxpool.Pool
}

// NewWaitlistService creates a WaitlistService.
func NewWaitlistService(pool *pgxpool.Pool) *WaitlistService {
	return &WaitlistService{pool: pool}
}

// WaitlistStatus is the admin view: the toggle and how many people signed up.
type WaitlistStatus struct {
	Enabled bool `json:"enabled"`
	Count   int  `json:"count"`
}

var waitlistRoles = map[string]bool{"buyer": true, "seller": true, "both": true}

// Join records a signup. It behaves the same whether or not the address is
// already on the list, so it reveals nothing about who signed up.
func (s *WaitlistService) Join(ctx context.Context, rawEmail, role, source string) error {
	email, err := NormalizeNewsletterEmail(rawEmail)
	if err != nil {
		return err
	}
	if role == "" {
		role = "both"
	}
	if !waitlistRoles[role] {
		return apierr.Validation("Role must be buyer, seller or both.")
	}
	if !newsletterSourcePattern.MatchString(source) {
		return apierr.Validation("That signup source isn't valid.")
	}
	if source == "" {
		source = "waitlist_panel"
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO waitlist_signups (email, role, source) VALUES ($1, $2, $3) ON CONFLICT (email) DO NOTHING`,
		email, role, source)
	return err
}

// Status returns the toggle and the signup count.
func (s *WaitlistService) Status(ctx context.Context) (WaitlistStatus, error) {
	out := WaitlistStatus{}
	err := repos.GetSetting(ctx, s.pool, "waitlist_mode", &out.Enabled)
	if err != nil && !errors.Is(err, repos.ErrNotFound) {
		return out, fmt.Errorf("read waitlist_mode: %w", err)
	}
	err = s.pool.QueryRow(ctx, `SELECT count(*)::int FROM waitlist_signups`).Scan(&out.Count)
	return out, err
}

// SetEnabled turns waitlist mode on or off and audits the change.
func (s *WaitlistService) SetEnabled(ctx context.Context, actor uuid.UUID, enabled bool) error {
	raw, err := json.Marshal(enabled)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO platform_settings (key, value) VALUES ('waitlist_mode', $1)
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, raw); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actor, "settings.waitlist_mode", "platform_settings", uuid.Nil, map[string]any{"enabled": enabled})
	})
}

// ExportCSV writes every signup, oldest first. Cells that start with a formula
// character are prefixed so a spreadsheet doesn't run them.
func (s *WaitlistService) ExportCSV(ctx context.Context, w io.Writer) error {
	rows, err := s.pool.Query(ctx, `SELECT email, role, source, created_at FROM waitlist_signups ORDER BY created_at, email`)
	if err != nil {
		return err
	}
	defer rows.Close()
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"email", "role", "source", "created_at"})
	for rows.Next() {
		var email, role, source string
		var at time.Time
		if err := rows.Scan(&email, &role, &source, &at); err != nil {
			return err
		}
		_ = cw.Write([]string{csvSafe(email), role, csvSafe(source), at.UTC().Format(time.RFC3339)})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	cw.Flush()
	return cw.Error()
}

func csvSafe(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}
