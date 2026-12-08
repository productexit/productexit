package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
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
	body := r.Body
	if kind == "fees" && !strings.Contains(body, taxPlaceholder) {
		// Fees pages published before tax was set up get the tax section added at read time.
		body += "\n## Tax\n\n" + taxPlaceholder + "\n"
	}
	if doc.Body, err = s.render(ctx, body); err != nil {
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
	// Only Terms and Privacy are ever re-accepted (PendingLegalFor). On another
	// kind the flag would email everyone and impose 14 days' notice for nothing.
	if in.RequiresReacceptance && in.Kind != models.LegalTerms && in.Kind != models.LegalPrivacy {
		return models.AdminLegalDocument{}, apierr.Validation("Only the Terms of Service and the Privacy Policy can ask people to accept them again.")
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
		if err := legalPublishCheck(r.Body); err != nil {
			return err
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

// taxPlaceholder is filled from billing_automatic_tax when a fees page is read.
const taxPlaceholder = "{{tax_treatment}}"

// The tax statements on the fees page. They say what happens today, so the
// page never promises tax handling that is not switched on.
const (
	taxStatementOn  = "Product Exit's fees may be subject to VAT or sales tax where that applies. Where it does, we add the tax to the invoice, based on the billing address and any VAT ID you give us."
	taxStatementOff = "Product Exit's fees are invoiced without tax added at the moment. We will update this page when that changes."
)

// CodeLegalHasPlaceholders is returned when a draft with blanks is published.
const CodeLegalHasPlaceholders = "LEGAL_HAS_PLACEHOLDERS"

// legalBlank matches the all-capitals bracketed blanks of the legal drafts,
// such as [COMPANY LEGAL NAME] or [SQUARE BRACKETS]. Citations ([1]), Markdown
// links ([Fees](/legal/fees)) and mixed-case brackets don't match.
var legalBlank = regexp.MustCompile(`\[[A-Z][A-Z0-9 ,.'/&;:()-]{2,}\]`)

// legalDraftNote matches the "> **DRAFT FOR LEGAL REVIEW..." note at the top
// of a shipped draft. It comes out when counsel signs the text off.
var legalDraftNote = regexp.MustCompile(`(?m)^>\s*\*\*DRAFT\b`)

// legalToken matches a {{placeholder}} filled when the document is read.
var legalToken = regexp.MustCompile(`\{\{([^{}]*)\}\}`)

// legalPublishCheck refuses a version that isn't finished: one with
// all-capitals [BRACKETED] blanks, the draft note, or a {{placeholder}} that
// render doesn't know (it would show to readers as raw braces). Known
// placeholders such as {{success_fee_percent}} are not blanks. The error lists
// every problem in Missing, in order.
func legalPublishCheck(body string) *apierr.Error {
	missing := legalBlanks(body)
	blanks := len(missing)
	seen := map[string]bool{}
	var unknown []string
	for _, m := range legalToken.FindAllStringSubmatch(body, -1) {
		if legalPlaceholders[m[1]] == nil && !seen[m[0]] {
			seen[m[0]] = true
			unknown = append(unknown, m[0])
		}
	}
	missing = append(missing, unknown...)
	note := legalDraftNote.MatchString(body)
	if note {
		missing = append(missing, "the DRAFT FOR LEGAL REVIEW note")
	}
	if len(missing) == 0 {
		return nil
	}
	var parts []string
	if blanks > 0 {
		parts = append(parts, "it still has blanks to fill in: "+strings.Join(missing[:blanks], ", "))
	}
	if len(unknown) > 0 {
		parts = append(parts, "it uses placeholders that don't exist: "+strings.Join(unknown, ", "))
	}
	if note {
		parts = append(parts, "the draft note at the top is still there (delete it once counsel has approved the text)")
	}
	e := apierr.New(http.StatusConflict, CodeLegalHasPlaceholders, "This version can't be published yet: "+strings.Join(parts, "; ")+".")
	e.Missing = missing
	return e
}

// legalBlanks lists the distinct blanks in a document, in order.
func legalBlanks(body string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range legalBlank.FindAllString(body, -1) {
		if !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	return out
}
