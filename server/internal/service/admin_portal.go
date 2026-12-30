package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/integrations"
	"github.com/productexit/productexit/server/internal/mailer"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/safego"
)

const maxSuspensionReasonLen = 1000

// WithIntegrations lets the portal read and edit stored credentials.
// dedicatedKey says whether they are encrypted with their own secret.
func (s *AdminService) WithIntegrations(store *integrations.Store, dedicatedKey bool) *AdminService {
	s.store = store
	s.dedicatedKey = dedicatedKey
	return s
}

// WithMailer lets the portal send email.
func (s *AdminService) WithMailer(m *mailer.Mailer) *AdminService {
	s.mailer = m
	return s
}

// SearchUsers finds accounts by name, email or account id, optionally by role
// and suspension state.
func (s *AdminService) SearchUsers(ctx context.Context, actorID uuid.UUID, f repos.AdminUserFilter, limit, offset int) (models.AdminUserList, error) {
	if err := s.Authorize(ctx, actorID); err != nil {
		return models.AdminUserList{}, err
	}
	f.Query = strings.TrimSpace(f.Query)
	if utf8.RuneCountInString(f.Query) > maxAdminQueryLen {
		return models.AdminUserList{}, apierr.Validation("Search must be 100 characters or fewer.")
	}
	if f.Role != "" && !models.ValidPlatformRole(f.Role) {
		return models.AdminUserList{}, apierr.Validation("Role must be user, support, or admin.")
	}
	if f.Status != "" && f.Status != "active" && f.Status != "suspended" {
		return models.AdminUserList{}, apierr.Validation("Status must be active or suspended.")
	}
	if f.Sort.Column != "" && !repos.ValidAdminUserSort(f.Sort.Column) {
		return models.AdminUserList{}, apierr.Validation("Accounts can't be sorted by that column.")
	}
	if limit <= 0 {
		limit = adminPageSize
	}
	if limit > adminPageMax {
		limit = adminPageMax
	}
	if offset < 0 {
		return models.AdminUserList{}, apierr.Validation("offset must be a non-negative whole number.")
	}
	return repos.ListAdminUsers(ctx, s.pool, f, limit, offset)
}

// UserDetail returns the lookup view of one account.
func (s *AdminService) UserDetail(ctx context.Context, actorID, targetID uuid.UUID) (models.AdminUserDetail, error) {
	if err := s.Authorize(ctx, actorID); err != nil {
		return models.AdminUserDetail{}, err
	}
	d, err := repos.GetAdminUserDetail(ctx, s.pool, targetID)
	if errors.Is(err, repos.ErrNotFound) {
		return models.AdminUserDetail{}, apierr.NotFound("No account with that id.")
	}
	if err != nil {
		return models.AdminUserDetail{}, err
	}
	d.ReferralDefaultBps, err = freeLimit(ctx, s.pool, "referral_reward_bps", defaultRewardBps)
	if err != nil {
		return models.AdminUserDetail{}, err
	}
	if err := repos.GetSetting(ctx, s.pool, "success_fee_bps", &d.SuccessFeeBps); err != nil {
		return models.AdminUserDetail{}, fmt.Errorf("success_fee_bps: %w", err)
	}
	return d, nil
}

// SetSuccessFeeWaiver waives Product Exit's success fee for one seller, or
// restores it. A deal snapshots its fee when it opens (listingFeeSQL), so the
// change applies to deals opened from now on; open deals keep theirs.
func (s *AdminService) SetSuccessFeeWaiver(ctx context.Context, actorID, targetID uuid.UUID, waived bool) (models.AdminUserDetail, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := s.lockActorAndTarget(ctx, tx, actorID, targetID); err != nil {
			return err
		}
		before, err := repos.SetSuccessFeeWaived(ctx, tx, targetID, waived)
		if err != nil {
			return err
		}
		if before == waived {
			return nil
		}
		return repos.AddAudit(ctx, tx, actorID, "billing.success_fee_waiver_set", "user", targetID, map[string]any{
			"waived": waived,
		})
	})
	if err != nil {
		return models.AdminUserDetail{}, err
	}
	return s.UserDetail(ctx, actorID, targetID)
}

// SetReferralReward gives one referrer a negotiated share of the success fee
// (basis points, 0 to 10,000), or with nil puts them back on the platform rate.
// It applies to rewards earned from now on; earned rewards keep their amount.
func (s *AdminService) SetReferralReward(ctx context.Context, actorID, targetID uuid.UUID, bps *int) (models.AdminUserDetail, error) {
	if bps != nil && (*bps < 0 || *bps > 10_000) {
		return models.AdminUserDetail{}, apierr.Validation("The share must be between 0% and 100% of the success fee.")
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := s.lockActorAndTarget(ctx, tx, actorID, targetID); err != nil {
			return err
		}
		before, err := repos.GetReferralRewardBps(ctx, tx, targetID)
		if err != nil {
			return err
		}
		if err := repos.SetReferralRewardBps(ctx, tx, targetID, bps); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "referral.reward_rate_set", "user", targetID, map[string]any{
			"fromBps": before, "toBps": bps,
		})
	})
	if err != nil {
		return models.AdminUserDetail{}, err
	}
	return s.UserDetail(ctx, actorID, targetID)
}

// ClearEmailSuppression lets mail to the account resume, and clears the same
// flag on a newsletter signup that shares the address. Password reset, address
// confirmation and suspension notices were never stopped.
func (s *AdminService) ClearEmailSuppression(ctx context.Context, actorID, targetID uuid.UUID) (models.AdminUserDetail, error) {
	var reason string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := s.lockActorAndTarget(ctx, tx, actorID, targetID); err != nil {
			return err
		}
		var err error
		reason, err = repos.ClearEmailSuppression(ctx, tx, targetID)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.Conflict("This address isn't suppressed.")
		}
		if err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "email.suppression_cleared", "user", targetID, map[string]any{
			"reason": reason,
		})
	})
	if err != nil {
		return models.AdminUserDetail{}, err
	}
	return s.UserDetail(ctx, actorID, targetID)
}

var errAlreadySuspended = apierr.Conflict("This account is already suspended.")

// Suspend blocks an account and emails the person the reason. In the same
// transaction it takes them out of the market (suspendMarketActivity). The
// suspension is saved even when the email can't be sent; the result says
// which happened.
func (s *AdminService) Suspend(ctx context.Context, actorID, targetID uuid.UUID, reason string) (models.SuspensionResult, error) {
	if err := s.Authorize(ctx, actorID); err != nil {
		return models.SuspensionResult{}, err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return models.SuspensionResult{}, apierr.Validation("Give a reason. The person will see it.")
	}
	if utf8.RuneCountInString(reason) > maxSuspensionReasonLen {
		return models.SuspensionResult{}, apierr.Validation(fmt.Sprintf("The reason must be %d characters or fewer.", maxSuspensionReasonLen))
	}
	if actorID == targetID {
		return models.SuspensionResult{}, apierr.Validation("You can't suspend your own account.")
	}

	var out models.AdminUser
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := repos.LockMarketActivity(ctx, tx, targetID); err != nil {
			return err
		}
		target, err := s.lockActorAndTarget(ctx, tx, actorID, targetID)
		if err != nil {
			return err
		}
		if target.PlatformRole == models.RoleAdmin {
			return apierr.Conflict("Remove this person's admin role before suspending them.")
		}
		if target.SuspendedAt != nil {
			return errAlreadySuspended
		}
		out, err = repos.SetSuspension(ctx, tx, targetID, true, reason)
		if err != nil {
			return err
		}
		// Sign them out everywhere. Their access token stops working on the next request.
		if err := repos.RevokeAllRefreshTokens(ctx, tx, targetID); err != nil {
			return err
		}
		if err := repos.DeleteUserPushDevices(ctx, tx, targetID); err != nil {
			return err
		}
		// Take them out of the market: listings, offers, bids; open deals are flagged.
		cleanup, err := suspendMarketActivity(ctx, tx, actorID, targetID)
		if err != nil {
			return err
		}
		data := cleanup.audit()
		data["reason"] = reason
		return repos.AddAudit(ctx, tx, actorID, "user.suspended", "user", targetID, data)
	})
	if err != nil {
		return models.SuspensionResult{}, err
	}
	return s.notify(ctx, actorID, out, emailtpl.AccountSuspended, "user.suspension_email", map[string]string{
		"Name": out.DisplayName, "Email": out.Email, "Reason": reason,
	}), nil
}

// Reinstate lifts a suspension and tells the person. Listings the suspension
// removed return to draft (restoreSuspensionRemovals); nothing goes live again
// until the seller publishes it.
func (s *AdminService) Reinstate(ctx context.Context, actorID, targetID uuid.UUID) (models.SuspensionResult, error) {
	var out models.AdminUser
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		target, err := s.lockActorAndTarget(ctx, tx, actorID, targetID)
		if err != nil {
			return err
		}
		if target.SuspendedAt == nil {
			return apierr.Conflict("This account isn't suspended.")
		}
		out, err = repos.SetSuspension(ctx, tx, targetID, false, "")
		if err != nil {
			return err
		}
		// Listings the suspension removed go back to draft, never live.
		restored, err := restoreSuspensionRemovals(ctx, tx, actorID, targetID)
		if err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "user.reinstated", "user", targetID, map[string]any{
			"previousReason": target.SuspensionReason, "restoredListings": restored,
		})
	})
	if err != nil {
		return models.SuspensionResult{}, err
	}
	return s.notify(ctx, actorID, out, emailtpl.AccountReinstated, "user.reinstatement_email", map[string]string{
		"Name": out.DisplayName, "Email": out.Email,
	}), nil
}

// lockActorAndTarget checks the actor is an admin and returns the locked target.
func (s *AdminService) lockActorAndTarget(ctx context.Context, tx pgx.Tx, actorID, targetID uuid.UUID) (models.User, error) {
	actor, err := repos.LockUser(ctx, tx, actorID)
	if errors.Is(err, repos.ErrNotFound) {
		return models.User{}, apierr.Unauthorized("Your session has expired. Please log in again.")
	}
	if err != nil {
		return models.User{}, err
	}
	if actor.PlatformRole != models.RoleAdmin {
		return models.User{}, apierr.Forbidden("You need the admin role to do that.")
	}
	target, err := repos.LockUser(ctx, tx, targetID)
	if errors.Is(err, repos.ErrNotFound) {
		return models.User{}, apierr.NotFound("No account with that id.")
	}
	return target, err
}

// notify sends a templated email after the state change has committed and
// records whether it went out.
func (s *AdminService) notify(ctx context.Context, actorID uuid.UUID, user models.AdminUser, key, auditAction string, data map[string]string) models.SuspensionResult {
	res := models.SuspensionResult{User: user}
	sendErr := s.sendTemplate(ctx, user.Email, key, data)
	if sendErr == nil {
		res.EmailSent = true
	} else {
		slog.WarnContext(ctx, "admin email failed", "template", key, "err", sendErr)
		res.EmailError = emailFailureMessage(sendErr)
	}
	audit := map[string]any{"sent": res.EmailSent}
	if res.EmailError != "" {
		audit["error"] = res.EmailError
	}
	if err := repos.AddAudit(ctx, s.pool, actorID, auditAction, "user", user.ID, audit); err != nil {
		slog.ErrorContext(ctx, "audit email result failed", "err", err)
	}
	return res
}

func emailFailureMessage(err error) string {
	switch {
	case errors.Is(err, mailer.ErrNotConfigured):
		return "Email isn't set up, so no message was sent. Add SMTP details under Integrations."
	case errors.Is(err, ErrSuppressedAddress):
		return "This address is suppressed after a hard bounce or complaint, so the email was not sent."
	default:
		return "The email could not be sent: " + err.Error()
	}
}

// sendTemplate renders the current version of a template and sends it.
func (s *AdminService) sendTemplate(ctx context.Context, to, key string, data map[string]string) error {
	if s.mailer == nil {
		return mailer.ErrNotConfigured
	}
	if skip, err := skipSuppressed(ctx, s.pool, to, key); err != nil {
		return err
	} else if skip {
		logSkippedSuppressed(ctx, key, uuid.Nil)
		return ErrSuppressedAddress
	}
	subject, body, err := s.renderTemplate(ctx, key, data)
	if err != nil {
		return err
	}
	return s.mailer.Send(ctx, to, subject, body)
}

// renderTemplate uses the stored override when there is one, else the default.
func (s *AdminService) renderTemplate(ctx context.Context, key string, data map[string]string) (string, string, error) {
	return renderEmail(ctx, s.pool, key, data)
}

// renderEmail renders the stored override of a template when there is one,
// else the default. A stored override that no longer renders falls back to the
// default so a bad edit can't stop a notice from going out.
func renderEmail(ctx context.Context, db repos.DBTX, key string, data map[string]string) (string, string, error) {
	def, ok := emailtpl.Lookup(key)
	if !ok {
		return "", "", fmt.Errorf("unknown email template %q", key)
	}
	if key == emailtpl.AdminSecurityAlert {
		return emailtpl.Render(def.Subject, def.Body, data) // never an edit: see SaveEmailTemplate
	}
	data = def.Fill(data)
	stored, err := repos.GetEmailTemplate(ctx, db, key)
	if err == nil {
		if subject, body, rerr := emailtpl.Render(stored.Subject, stored.Body, data); rerr == nil {
			return subject, body, nil
		}
		slog.WarnContext(ctx, "stored email template failed to render; using default", "template", key)
	} else if !errors.Is(err, repos.ErrNotFound) {
		return "", "", err
	}
	return emailtpl.Render(def.Subject, def.Body, data)
}

// Integrations lists every editable setting. Secret values are masked.
func (s *AdminService) Integrations(ctx context.Context, actorID uuid.UUID) (models.IntegrationList, error) {
	if err := s.Authorize(ctx, actorID); err != nil {
		return models.IntegrationList{}, err
	}
	if s.store == nil {
		return models.IntegrationList{}, apierr.Unavailable("Integration settings are not available.")
	}
	entries, err := s.store.Entries(ctx)
	if err != nil {
		return models.IntegrationList{}, err
	}
	out := models.IntegrationList{Groups: []models.IntegrationGroup{}, StorageKeyDedicated: s.dedicatedKey}
	for _, g := range integrations.Groups {
		group := models.IntegrationGroup{ID: g.ID, Label: g.Label, Help: g.Help, Settings: []models.IntegrationSetting{}}
		for _, e := range entries {
			if e.Group != g.ID {
				continue
			}
			group.Settings = append(group.Settings, models.IntegrationSetting{
				Key: e.Key, Label: e.Label, Help: e.Help, Secret: e.Secret,
				Source: e.Source, Set: e.Set, Value: e.Value, Hint: e.Hint,
			})
		}
		out.Groups = append(out.Groups, group)
	}
	return out, nil
}

// UpdateIntegrations saves new values. A key left out is unchanged; an empty
// value removes the stored override so the environment variable applies again.
func (s *AdminService) UpdateIntegrations(ctx context.Context, actorID uuid.UUID, values map[string]string) (models.IntegrationList, error) {
	if err := s.Authorize(ctx, actorID); err != nil {
		return models.IntegrationList{}, err
	}
	if s.store == nil {
		return models.IntegrationList{}, apierr.Unavailable("Integration settings are not available.")
	}
	if len(values) == 0 {
		return models.IntegrationList{}, apierr.Validation("Nothing to save.")
	}
	if err := s.store.Check(values); err != nil {
		return models.IntegrationList{}, err
	}
	// A change to the mail settings is announced first, over the settings that
	// still work, so whoever makes it can't also silence the notice.
	touched := make([]string, 0, len(values))
	mailChange := false
	for k := range values {
		touched = append(touched, k)
		mailChange = mailChange || strings.HasPrefix(k, "SMTP_") || k == "EMAIL_FROM"
	}
	slices.Sort(touched)
	alert := "is changing these integration settings: " + strings.Join(touched, ", ")
	if mailChange {
		alertCtx, cancel := context.WithTimeout(ctx, adminAlertTimeout)
		s.alertAdmins(alertCtx, actorID, alert)
		cancel()
	}
	changes, err := s.store.Apply(ctx, actorID, values)
	if err != nil {
		return models.IntegrationList{}, err
	}
	if len(changes) > 0 {
		keys := make([]string, 0, len(changes))
		cleared := []string{}
		for _, c := range changes {
			keys = append(keys, c.Key)
			if c.Cleared {
				cleared = append(cleared, c.Key)
			}
		}
		// Keys only. Values never reach the log.
		if err := repos.AddAudit(ctx, s.pool, actorID, "integrations.updated", "integrations", actorID,
			map[string]any{"keys": keys, "cleared": cleared}); err != nil {
			slog.ErrorContext(ctx, "audit integrations update failed", "err", err)
		}
		if !mailChange {
			s.alertAdminsAsync(ctx, actorID, alert)
		}
	}
	return s.Integrations(ctx, actorID)
}

const adminAlertTimeout = 15 * time.Second

// alertAdmins emails every admin about a change that could be used to take the
// platform over. A failure is logged: the change itself is audited anyway.
func (s *AdminService) alertAdmins(ctx context.Context, actorID uuid.UUID, change string) {
	if s.mailer == nil || !s.mailer.Configured() {
		return
	}
	actor, err := repos.GetUserByID(ctx, s.pool, actorID)
	if err != nil {
		slog.ErrorContext(ctx, "admin alert failed", "err", err)
		return
	}
	admins, err := repos.LiveAdmins(ctx, s.pool)
	if err != nil {
		slog.ErrorContext(ctx, "admin alert failed", "err", err)
		return
	}
	err = safego.Each(ctx, "admin alert", admins, func(a models.User) error {
		return s.sendTemplate(ctx, a.Email, emailtpl.AdminSecurityAlert, map[string]string{
			"Name": a.DisplayName, "Actor": actor.DisplayName + " (" + actor.Email + ")", "Change": change,
		})
	})
	if err != nil {
		metrics.Fail(ctx, fmt.Errorf("admin alert: %w", err))
		slog.ErrorContext(ctx, "admin alert failed", "err", err)
	}
}

func (s *AdminService) alertAdminsAsync(ctx context.Context, actorID uuid.UUID, change string) {
	ctx = context.WithoutCancel(ctx)
	s.alerts.Add(1)
	safego.Go(ctx, "admin alert", func() {
		defer s.alerts.Done()
		s.alertAdmins(ctx, actorID, change)
	})
}

// EmailTemplates lists every email with its current text.
func (s *AdminService) EmailTemplates(ctx context.Context, actorID uuid.UUID) (models.EmailTemplateList, error) {
	if err := s.Authorize(ctx, actorID); err != nil {
		return models.EmailTemplateList{}, err
	}
	stored, err := repos.ListEmailTemplates(ctx, s.pool)
	if err != nil {
		return models.EmailTemplateList{}, err
	}
	out := models.EmailTemplateList{Templates: []models.EmailTemplateView{}, EmailConfigured: s.mailer.Configured()}
	for _, d := range emailtpl.All() {
		out.Templates = append(out.Templates, templateView(d, stored[d.Key]))
	}
	return out, nil
}

func templateView(d emailtpl.Def, stored repos.EmailTemplate) models.EmailTemplateView {
	v := models.EmailTemplateView{
		Key: d.Key, Name: d.Name, Description: d.Description,
		Variables:      make([]models.EmailVariable, 0, len(d.Variables)),
		Subject:        d.Subject,
		Body:           d.Body,
		DefaultSubject: d.Subject,
		DefaultBody:    d.Body,
	}
	for _, p := range d.Variables {
		v.Variables = append(v.Variables, models.EmailVariable{Name: p.Name, Help: p.Help})
	}
	if stored.Key != "" {
		v.Subject, v.Body, v.Customized = stored.Subject, stored.Body, true
		t := stored.UpdatedAt
		v.UpdatedAt = &t
	}
	return v
}

func (s *AdminService) templateDef(key string) (emailtpl.Def, error) {
	def, ok := emailtpl.Lookup(key)
	if !ok {
		return emailtpl.Def{}, apierr.NotFound("No email template with that name.")
	}
	return def, nil
}

// SaveEmailTemplate stores an edited subject and body.
func (s *AdminService) SaveEmailTemplate(ctx context.Context, actorID uuid.UUID, key, subject, body string) (models.EmailTemplateView, error) {
	if err := s.Authorize(ctx, actorID); err != nil {
		return models.EmailTemplateView{}, err
	}
	def, err := s.templateDef(key)
	if err != nil {
		return models.EmailTemplateView{}, err
	}
	if key == emailtpl.AdminSecurityAlert {
		return models.EmailTemplateView{}, apierr.Conflict("This email can't be edited, so nobody can hide a security change from the other admins.")
	}
	subject, body = strings.TrimSpace(subject), strings.TrimSpace(body)+"\n"
	if err := def.Validate(subject, body); err != nil {
		return models.EmailTemplateView{}, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := repos.SaveEmailTemplate(ctx, tx, actorID, key, subject, body); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "email_template.updated", "email_template", actorID, map[string]any{"key": key})
	})
	if err != nil {
		return models.EmailTemplateView{}, err
	}
	stored, err := repos.GetEmailTemplate(ctx, s.pool, key)
	if err != nil {
		return models.EmailTemplateView{}, err
	}
	return templateView(def, stored), nil
}

// ResetEmailTemplate drops the edit so the built-in text applies again.
func (s *AdminService) ResetEmailTemplate(ctx context.Context, actorID uuid.UUID, key string) (models.EmailTemplateView, error) {
	if err := s.Authorize(ctx, actorID); err != nil {
		return models.EmailTemplateView{}, err
	}
	def, err := s.templateDef(key)
	if err != nil {
		return models.EmailTemplateView{}, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := repos.DeleteEmailTemplate(ctx, tx, key); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, actorID, "email_template.reset", "email_template", actorID, map[string]any{"key": key})
	})
	if err != nil {
		return models.EmailTemplateView{}, err
	}
	return templateView(def, repos.EmailTemplate{}), nil
}

// PreviewEmailTemplate renders unsaved text with sample data.
func (s *AdminService) PreviewEmailTemplate(ctx context.Context, actorID uuid.UUID, key, subject, body string) (models.EmailPreview, error) {
	if err := s.Authorize(ctx, actorID); err != nil {
		return models.EmailPreview{}, err
	}
	def, err := s.templateDef(key)
	if err != nil {
		return models.EmailPreview{}, err
	}
	if err := def.Validate(subject, body); err != nil {
		return models.EmailPreview{}, err
	}
	rs, rb, err := emailtpl.Render(subject, body, def.Samples())
	if err != nil {
		return models.EmailPreview{}, apierr.Validation("The template could not be rendered.")
	}
	return models.EmailPreview{Subject: rs, Body: rb}, nil
}

// SendTestEmail sends unsaved text, filled with sample data, to the admin.
func (s *AdminService) SendTestEmail(ctx context.Context, actorID uuid.UUID, key, subject, body string) (models.TestEmailResult, error) {
	preview, err := s.PreviewEmailTemplate(ctx, actorID, key, subject, body)
	if err != nil {
		return models.TestEmailResult{}, err
	}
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
	if err := s.mailer.Send(ctx, actor.Email, "[Test] "+preview.Subject, preview.Body); err != nil {
		slog.WarnContext(ctx, "test email failed", "err", err)
		return models.TestEmailResult{}, apierr.Unavailable(emailFailureMessage(err))
	}
	return models.TestEmailResult{SentTo: actor.Email}, nil
}

// emailDeliveryLimit is how many recent emails the portal lists.
const emailDeliveryLimit = 100

// EmailDeliveries lists the most recent outbox rows with their status and
// error, optionally for one template.
func (s *AdminService) EmailDeliveries(ctx context.Context, actorID uuid.UUID, templateKey string) (models.EmailDeliveryList, error) {
	if err := s.Authorize(ctx, actorID); err != nil {
		return models.EmailDeliveryList{}, err
	}
	if templateKey != "" {
		if _, err := s.templateDef(templateKey); err != nil {
			return models.EmailDeliveryList{}, apierr.Validation("That isn't an email template.")
		}
	}
	rows, err := repos.RecentDeliveries(ctx, s.pool, templateKey, emailDeliveryLimit)
	return models.EmailDeliveryList{Deliveries: rows}, err
}
