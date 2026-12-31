package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/mailer"
	"github.com/productexit/productexit/server/internal/repos"
)

// composeEmail makes an email from its stored edit, or the built-in version,
// in the shared design. Every email people receive goes through it. An edit or
// a design that doesn't render is logged and passed over: it must never stop
// an email. footer is the sender's text with the preference links, or "".
func composeEmail(ctx context.Context, db repos.DBTX, origin, key string, data map[string]string, footer string) (emailtpl.Rendered, error) {
	def, ok := emailtpl.Lookup(key)
	if !ok {
		return emailtpl.Rendered{}, fmt.Errorf("unknown email template %q", key)
	}
	design, err := loadEmailDesign(ctx, db)
	if err != nil {
		return emailtpl.Rendered{}, err
	}
	stored, err := repos.GetEmailTemplate(ctx, db, key)
	switch {
	case err == nil:
		content, cerr := storedContent(stored)
		if cerr == nil {
			var r emailtpl.Rendered
			if r, cerr = emailtpl.Compose(def, content, design, data, footer, origin); cerr == nil {
				return r, nil
			}
		}
		slog.WarnContext(ctx, "stored email template failed to render; using default", "template", key, "err", cerr)
	case !errors.Is(err, repos.ErrNotFound):
		return emailtpl.Rendered{}, err
	}
	return emailtpl.Compose(def, def.Content(), design, data, footer, origin)
}

func storedContent(t repos.EmailTemplate) (emailtpl.Content, error) {
	c := emailtpl.Content{Subject: t.Subject, Body: t.Body}
	if len(t.Blocks) == 0 {
		return c, nil
	}
	err := json.Unmarshal(t.Blocks, &c.Blocks)
	return c, err
}

// loadEmailDesign returns the shared design. A stored one that isn't valid is
// passed over for the built-in one.
func loadEmailDesign(ctx context.Context, db repos.DBTX) (emailtpl.Design, error) {
	raw, _, err := repos.GetEmailDesign(ctx, db)
	if errors.Is(err, repos.ErrNotFound) {
		return emailtpl.DefaultDesign(), nil
	}
	if err != nil {
		return emailtpl.Design{}, err
	}
	d := emailtpl.DefaultDesign() // a setting added since keeps its default
	if err := json.Unmarshal(raw, &d); err == nil {
		// The site's address may have changed since the logo was uploaded.
		if err = d.Validate(""); err == nil {
			return d, nil
		}
	}
	slog.WarnContext(ctx, "stored email design is not valid; using default")
	return emailtpl.DefaultDesign(), nil
}

// sendComposed sends an email that isn't in the outbox.
func sendComposed(ctx context.Context, db repos.DBTX, m *mailer.Mailer, origin, to, key string, data map[string]string) error {
	r, err := composeEmail(ctx, db, origin, key, data, "")
	if err != nil {
		return err
	}
	return m.SendMessage(ctx, mailer.Message{To: to, Subject: r.Subject, Body: r.Text, HTML: r.HTML})
}
