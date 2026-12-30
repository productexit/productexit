package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/gif"
	"log/slog"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/gate"
	"github.com/productexit/productexit/server/internal/mailer"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/storage"
)

// MaxEmailImageBytes is the largest image an email can hold. Everyone who
// opens the email downloads it.
const MaxEmailImageBytes = 1 << 20

// WithEmailSite sets where email images are kept and the site's address, which
// emails load them from.
func (s *AdminService) WithEmailSite(images *storage.Images, origin string) *AdminService {
	s.images, s.webOrigin = images, strings.TrimRight(origin, "/")
	return s
}

// EmailDesign returns the shared look of all emails.
func (s *AdminService) EmailDesign(ctx context.Context, actorID uuid.UUID) (models.EmailDesignView, error) {
	if err := s.Authorize(ctx, actorID); err != nil {
		return models.EmailDesignView{}, err
	}
	d, err := loadEmailDesign(ctx, s.pool)
	if err != nil {
		return models.EmailDesignView{}, err
	}
	v := models.EmailDesignView{Design: d, DefaultDesign: emailtpl.DefaultDesign(), Fonts: []models.EmailFont{}}
	for _, f := range emailtpl.Fonts {
		v.Fonts = append(v.Fonts, models.EmailFont{Key: f.Key, Label: f.Label})
	}
	_, updated, err := repos.GetEmailDesign(ctx, s.pool)
	if errors.Is(err, repos.ErrNotFound) {
		return v, nil
	}
	v.Customized, v.UpdatedAt = true, &updated
	return v, err
}

// SaveEmailDesign changes the look of every email from the next one sent.
func (s *AdminService) SaveEmailDesign(ctx context.Context, actorID uuid.UUID, d emailtpl.Design) (models.EmailDesignView, error) {
	if err := s.Authorize(ctx, actorID); err != nil {
		return models.EmailDesignView{}, err
	}
	if err := d.Validate(s.webOrigin); err != nil {
		return models.EmailDesignView{}, err
	}
	raw, err := json.Marshal(d)
	if err != nil {
		return models.EmailDesignView{}, err
	}
	return s.changeEmailDesign(ctx, actorID, "email_design.updated", func(tx pgx.Tx) error { return repos.SaveEmailDesign(ctx, tx, actorID, raw) })
}

// ResetEmailDesign goes back to the built-in look.
func (s *AdminService) ResetEmailDesign(ctx context.Context, actorID uuid.UUID) (models.EmailDesignView, error) {
	if err := s.Authorize(ctx, actorID); err != nil {
		return models.EmailDesignView{}, err
	}
	return s.changeEmailDesign(ctx, actorID, "email_design.reset", func(tx pgx.Tx) error { return repos.DeleteEmailDesign(ctx, tx) })
}

func (s *AdminService) changeEmailDesign(ctx context.Context, actorID uuid.UUID, action string, change func(pgx.Tx) error) (models.EmailDesignView, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := change(tx); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, action, "email_design", actorID, nil)
	})
	if err != nil {
		return models.EmailDesignView{}, err
	}
	return s.EmailDesign(ctx, actorID)
}

// PreviewEmailDesign shows one email, as it is now, in an unsaved design.
func (s *AdminService) PreviewEmailDesign(ctx context.Context, actorID uuid.UUID, d emailtpl.Design, key string) (models.EmailPreview, error) {
	if err := s.Authorize(ctx, actorID); err != nil {
		return models.EmailPreview{}, err
	}
	def, err := s.templateDef(key)
	if err != nil {
		return models.EmailPreview{}, err
	}
	if err := d.Validate(s.webOrigin); err != nil {
		return models.EmailPreview{}, err
	}
	content := def.Content()
	stored, err := repos.GetEmailTemplate(ctx, s.pool, key)
	if err == nil {
		if c, err := storedContent(stored); err == nil {
			content = c
		}
	} else if !errors.Is(err, repos.ErrNotFound) {
		return models.EmailPreview{}, err
	}
	return s.previewEmail(def, content, d)
}

// SendDesignTest emails the admin one email in an unsaved design.
func (s *AdminService) SendDesignTest(ctx context.Context, actorID uuid.UUID, d emailtpl.Design, key string) (models.TestEmailResult, error) {
	p, err := s.PreviewEmailDesign(ctx, actorID, d, key)
	if err != nil {
		return models.TestEmailResult{}, err
	}
	return s.sendPreview(ctx, actorID, key, p)
}

// previewEmail fills an email with sample data.
func (s *AdminService) previewEmail(def emailtpl.Def, c emailtpl.Content, d emailtpl.Design) (models.EmailPreview, error) {
	footer := ""
	if def.Category != "" {
		settings := s.webOrigin + "/studio/settings"
		footer = "\n--\nUnsubscribe from " + emailtpl.CategoryLabel(def.Category) + " emails: " + settings + "\nManage your emails: " + settings + "\n"
	}
	r, err := emailtpl.Compose(def, c, d, def.Samples(), footer, s.webOrigin)
	if err != nil {
		return models.EmailPreview{}, apierr.Validation("The email could not be rendered.")
	}
	return models.EmailPreview{Subject: r.Subject, Body: r.Text, HTML: r.HTML}, nil
}

func (s *AdminService) sendPreview(ctx context.Context, actorID uuid.UUID, key string, p models.EmailPreview) (models.TestEmailResult, error) {
	actor, err := repos.GetUserByID(ctx, s.pool, actorID)
	if err != nil {
		return models.TestEmailResult{}, err
	}
	if s.mailer == nil || !s.mailer.Configured() {
		return models.TestEmailResult{}, apierr.Unavailable(emailFailureMessage(mailer.ErrNotConfigured))
	}
	if skip, err := skipSuppressed(ctx, s.pool, actor.Email, ""); err != nil {
		return models.TestEmailResult{}, err
	} else if skip {
		logSkippedSuppressed(ctx, key, actor.ID)
		return models.TestEmailResult{}, apierr.Unavailable(emailFailureMessage(ErrSuppressedAddress))
	}
	if err := s.mailer.SendMessage(ctx, mailer.Message{To: actor.Email, Subject: "[Test] " + p.Subject, Body: p.Body, HTML: p.HTML}); err != nil {
		slog.WarnContext(ctx, "test email failed", "template", key, "err", err)
		return models.TestEmailResult{}, apierr.Unavailable(emailFailureMessage(err))
	}
	return models.TestEmailResult{SentTo: actor.Email}, nil
}

const emailImageProblem = "Use a PNG, JPEG or GIF image under 1 MB."

// UploadEmailImage stores an image for emails and returns its public address.
// It is kept for good, because emails already sent still show it.
func (s *AdminService) UploadEmailImage(ctx context.Context, actorID uuid.UUID, data []byte) (string, error) {
	if err := s.Authorize(ctx, actorID); err != nil {
		return "", err
	}
	if s.images == nil {
		return "", apierr.Unavailable("File storage isn't configured.")
	}
	if len(data) == 0 || len(data) > MaxEmailImageBytes {
		return "", apierr.Validation(emailImageProblem)
	}
	ext, ok := sniffImage(data)
	switch {
	case ok && ext != ".webp": // Outlook doesn't show WebP
		clean, err := stripImageMetadata(ctx, data, ext)
		if gate.Busy(err) || ctx.Err() != nil {
			return "", err
		}
		if err != nil {
			return "", apierr.Validation(emailImageProblem)
		}
		data = clean
	case http.DetectContentType(data) == "image/gif":
		if _, err := gif.DecodeConfig(bytes.NewReader(data)); err != nil {
			return "", apierr.Validation(emailImageProblem)
		}
		ext = ".gif"
	default:
		return "", apierr.Validation(emailImageProblem)
	}
	name := uuid.NewString() + ext
	if err := s.images.PutImage(ctx, storage.PrefixEmailImages, name, data, contentType(name)); err != nil {
		return "", storageErr(err)
	}
	if err := repos.AddAudit(ctx, s.pool, actorID, "email_image.uploaded", "email_design", actorID, map[string]any{"image": name}); err != nil {
		return "", err
	}
	return s.webOrigin + emailtpl.ImagePath + name, nil
}

// OpenEmailImage loads an uploaded email image. Anyone may see it.
func (s *AdminService) OpenEmailImage(ctx context.Context, name string) ([]byte, string, error) {
	return readImage(ctx, s.images, storage.PrefixEmailImages, name, "Image not found.")
}
