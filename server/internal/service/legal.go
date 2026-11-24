package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// Error codes the web app reacts to.
const (
	CodeTermsNotAccepted          = "TERMS_NOT_ACCEPTED"
	CodeTermsReacceptanceRequired = "TERMS_REACCEPTANCE_REQUIRED"
)

// noticeDays is how long before a material change takes effect people are told.
const noticeDays = 14

var errTermsReacceptance = apierr.New(http.StatusForbidden, CodeTermsReacceptanceRequired,
	"We updated our Terms or Privacy Policy. Review and accept them to continue.")

// requireCurrentTerms returns 403 TERMS_REACCEPTANCE_REQUIRED while the user
// hasn't accepted an in-force version that asks for re-acceptance. It runs with
// the email check, in front of every market action.
func requireCurrentTerms(ctx context.Context, db repos.DBTX, userID uuid.UUID) error {
	pending, err := repos.PendingLegalFor(ctx, db, userID)
	if err != nil {
		return err
	}
	if len(pending) > 0 {
		return errTermsReacceptance
	}
	return nil
}

// LegalService serves the legal documents and records who accepted them.
type LegalService struct {
	pool *pgxpool.Pool
}

// NewLegalService creates a LegalService.
func NewLegalService(pool *pgxpool.Pool) *LegalService { return &LegalService{pool: pool} }

var errLegalNotFound = apierr.NotFound("Document not found.")

func (s *LegalService) kind(slug string) (string, error) {
	kind, ok := models.LegalKindFromSlug(slug)
	if !ok {
		return "", errLegalNotFound
	}
	return kind, nil
}

// render fills the fee placeholders from the live settings, so the fee page
// can't drift from what is charged.
func (s *LegalService) render(ctx context.Context, body string) (string, error) {
	if !strings.Contains(body, "{{") {
		return body, nil
	}
	var bps int
	if err := repos.GetSetting(ctx, s.pool, "success_fee_bps", &bps); err != nil {
		return "", fmt.Errorf("success_fee_bps: %w", err)
	}
	payer := "buyer"
	if err := repos.GetSetting(ctx, s.pool, "escrow_fee_payer", &payer); err != nil && !errors.Is(err, repos.ErrNotFound) {
		return "", err
	}
	percent := strconv.FormatFloat(float64(bps)/100, 'f', -1, 64) + "%"
	payerText := map[string]string{"buyer": "the buyer", "seller": "the seller", "split": "the buyer and the seller, split equally"}[payer]
	if payerText == "" {
		payerText = payer
	}
	return strings.NewReplacer("{{success_fee_percent}}", percent, "{{escrow_fee_payer}}", payerText).Replace(body), nil
}

// Current lists the version in force of every document.
func (s *LegalService) Current(ctx context.Context) ([]models.LegalSummary, error) {
	out := []models.LegalSummary{}
	for _, kind := range models.LegalKinds {
		r, err := repos.CurrentLegal(ctx, s.pool, kind)
		if errors.Is(err, repos.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, models.LegalSummary{Kind: kind, Title: models.LegalTitle(kind), Version: r.Version, EffectiveAt: r.EffectiveAt})
	}
	return out, nil
}

// Get returns the version in force of a document (version 0) or an earlier one.
func (s *LegalService) Get(ctx context.Context, slug string, version int) (models.LegalDocument, error) {
	kind, err := s.kind(slug)
	if err != nil {
		return models.LegalDocument{}, err
	}
	var r repos.LegalRow
	if version == 0 {
		r, err = repos.CurrentLegal(ctx, s.pool, kind)
	} else {
		r, err = repos.LegalVersion(ctx, s.pool, kind, version)
	}
	if errors.Is(err, repos.ErrNotFound) {
		return models.LegalDocument{}, errLegalNotFound
	}
	if err != nil {
		return models.LegalDocument{}, err
	}
	doc := models.LegalDocument{LegalVersionRef: r.LegalVersionRef, Kind: kind, Title: models.LegalTitle(kind)}
	if doc.Body, err = s.render(ctx, r.Body); err != nil {
		return doc, err
	}
	if doc.Versions, err = repos.LegalVersions(ctx, s.pool, kind); err != nil {
		return doc, err
	}
	cur, err := repos.CurrentLegal(ctx, s.pool, kind)
	doc.Current = err == nil && cur.Version == r.Version
	if doc.Upcoming, err = repos.UpcomingLegal(ctx, s.pool, kind); err != nil {
		return doc, err
	}
	return doc, nil
}

// Pending lists what the user still has to accept.
func (s *LegalService) Pending(ctx context.Context, userID uuid.UUID) ([]models.PendingLegal, error) {
	return repos.PendingLegalFor(ctx, s.pool, userID)
}

// Accept records the user's acceptance of the given versions, which must be
// the ones pending for them.
func (s *LegalService) Accept(ctx context.Context, userID uuid.UUID, documentIDs []uuid.UUID, ip, userAgent string) error {
	if len(documentIDs) == 0 {
		return apierr.Validation("Choose what you are accepting.")
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		for _, id := range documentIDs {
			doc, err := repos.LegalByID(ctx, tx, id)
			if errors.Is(err, repos.ErrNotFound) || (err == nil && doc.PublishedAt == nil) {
				return errLegalNotFound
			}
			if err != nil {
				return err
			}
			if err := repos.AcceptLegal(ctx, tx, userID, id, ip, userAgent); err != nil {
				return err
			}
			if err := repos.AddAudit(ctx, tx, userID, "legal.accepted", "legal_document", id, map[string]any{"kind": doc.Kind, "version": doc.Version}); err != nil {
				return err
			}
		}
		return nil
	})
}

// acceptSignup checks the versions a new account claims to accept are the
// current ones and records both. It runs inside the signup transaction.
func acceptSignup(ctx context.Context, tx repos.DBTX, userID uuid.UUID, in SignupInput) error {
	for kind, version := range map[string]int{models.LegalTerms: in.AcceptedTerms, models.LegalPrivacy: in.AcceptedPrivacy} {
		cur, err := repos.CurrentLegal(ctx, tx, kind)
		if err != nil {
			return err
		}
		if version != cur.Version && !in.AcceptCurrent {
			return apierr.New(http.StatusBadRequest, CodeTermsNotAccepted,
				"Accept the current Terms of Service and Privacy Policy to create an account.")
		}
		if err := repos.AcceptLegal(ctx, tx, userID, cur.ID, in.IP, in.UserAgent); err != nil {
			return err
		}
	}
	return nil
}

// ---- admin ----

func (s *LegalService) adminDoc(ctx context.Context, r repos.LegalRow) (models.AdminLegalDocument, error) {
	rendered, err := s.render(ctx, r.Body)
	return models.AdminLegalDocument{
		LegalVersionRef: r.LegalVersionRef, Kind: r.Kind, Title: models.LegalTitle(r.Kind), Body: r.Body,
		RenderedBody: rendered, Draft: r.PublishedAt == nil,
	}, err
}

// All lists every version of every document, drafts first. The caller checks the role.
func (s *LegalService) All(ctx context.Context) ([]models.AdminLegalDocument, error) {
	rows, err := repos.AllLegal(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	out := make([]models.AdminLegalDocument, 0, len(rows))
	for _, r := range rows {
		d, err := s.adminDoc(ctx, r)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// SaveDraftInput is a draft being written.
type SaveDraftInput struct {
	Kind                 string    `json:"kind"`
	Body                 string    `json:"body"`
	EffectiveAt          time.Time `json:"effectiveAt"`
	RequiresReacceptance bool      `json:"requiresReacceptance"`
}

// SaveDraft creates the draft for a kind, or replaces the one that exists.
func (s *LegalService) SaveDraft(ctx context.Context, actorID uuid.UUID, in SaveDraftInput) (models.AdminLegalDocument, error) {
	if !models.Valid(in.Kind, models.LegalKinds) {
		return models.AdminLegalDocument{}, apierr.Validation("Unknown document kind.")
	}
	body := strings.TrimSpace(in.Body)
	if err := checkLen("Text", body, 1, 200_000); err != nil {
		return models.AdminLegalDocument{}, err
	}
	if in.EffectiveAt.IsZero() {
		return models.AdminLegalDocument{}, apierr.Validation("Choose when it takes effect.")
	}
	id, err := repos.SaveLegalDraft(ctx, s.pool, in.Kind, body, in.EffectiveAt, in.RequiresReacceptance, actorID)
	if err != nil {
		return models.AdminLegalDocument{}, err
	}
	r, err := repos.LegalByID(ctx, s.pool, id)
	if err != nil {
		return models.AdminLegalDocument{}, err
	}
	return s.adminDoc(ctx, r)
}

// DeleteDraft discards an unpublished draft.
func (s *LegalService) DeleteDraft(ctx context.Context, id uuid.UUID) error {
	err := repos.DeleteLegalDraft(ctx, s.pool, id)
	if errors.Is(err, repos.ErrNotFound) {
		return apierr.NotFound("Draft not found.")
	}
	return err
}

// Publish makes a draft permanent. A change that needs re-acceptance must take
// effect at least 14 days out, and every active user is emailed notice.
func (s *LegalService) Publish(ctx context.Context, actorID, id uuid.UUID) (models.AdminLegalDocument, error) {
	var out models.AdminLegalDocument
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		r, err := repos.LegalByID(ctx, tx, id)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.NotFound("Draft not found.")
		}
		if err != nil {
			return err
		}
		if r.PublishedAt != nil {
			return apierr.Conflict("This version is already published.")
		}
		notify := r.RequiresReacceptance && r.Version > 1
		if notify && r.EffectiveAt.Before(time.Now().Add(noticeDays*24*time.Hour-time.Minute)) {
			return apierr.Validation(fmt.Sprintf("A change that needs re-acceptance must take effect at least %d days from now, so people get notice.", noticeDays))
		}
		if err := repos.PublishLegal(ctx, tx, id); err != nil {
			return err
		}
		if err := repos.AddAudit(ctx, tx, actorID, "legal.published", "legal_document", id,
			map[string]any{"kind": r.Kind, "version": r.Version, "requiresReacceptance": r.RequiresReacceptance}); err != nil {
			return err
		}
		if notify {
			n, err := repos.QueueTermsUpdated(ctx, tx, r, models.LegalTitle(r.Kind), r.EffectiveAt.UTC().Format("January 2, 2006"))
			if err != nil {
				return err
			}
			if err := repos.AddAudit(ctx, tx, actorID, "legal.notice_queued", "legal_document", id, map[string]any{"recipients": n}); err != nil {
				return err
			}
		}
		r, err = repos.LegalByID(ctx, tx, id)
		if err != nil {
			return err
		}
		out, err = s.adminDoc(ctx, r)
		return err
	})
	return out, err
}
