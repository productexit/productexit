package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/githubapp"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/safego"
)

// GitHubOptions configures GitHubService.
type GitHubOptions struct {
	// Secret signs the install and sign-in state values (the JWT secret).
	Secret string
	// Origin is the public web origin; GitHub returns users to Origin/github/callback.
	Origin                string
	AllowUnsignedWebhooks bool
}

// statsMaxAge is how old a repository's stats get before the syncer refreshes them.
const statsMaxAge = 24 * time.Hour

const (
	stateInstall = "install"
	stateLink    = "link"
	stateTTL     = 30 * time.Minute
)

// GitHubService links sellers' repositories through a GitHub App, keeps their
// code statistics fresh, and checks repository transfers during handover.
// Source code is never read or stored.
type GitHubService struct {
	pool     *pgxpool.Pool
	deals    *DealService
	settings Settings
	opts     GitHubOptions
	client   cachedClient[*githubapp.Client]
	now      func() time.Time
	// override lets tests supply a client built for a fake GitHub.
	override *githubapp.Client
}

// NewGitHubService creates a GitHubService. Credentials come from settings
// (GITHUB_*), so an admin's change applies without a restart.
func NewGitHubService(pool *pgxpool.Pool, deals *DealService, settings Settings, opts GitHubOptions) *GitHubService {
	return &GitHubService{pool: pool, deals: deals, settings: settings, opts: opts, now: time.Now}
}

func (s *GitHubService) gh() *githubapp.Client {
	if s.override != nil {
		return s.override
	}
	if s.settings == nil {
		return nil
	}
	id, key := s.settings.Get("GITHUB_APP_ID"), s.settings.Get("GITHUB_APP_PRIVATE_KEY")
	cfg := githubapp.Config{
		AppID: id, PrivateKey: key,
		ClientID: s.settings.Get("GITHUB_CLIENT_ID"), ClientSecret: s.settings.Get("GITHUB_CLIENT_SECRET"),
		APIBase: s.settings.Get("GITHUB_API_BASE"), WebBase: s.settings.Get("GITHUB_WEB_BASE"),
	}
	cfgKey := strings.Join([]string{id, key, cfg.ClientID, cfg.ClientSecret, cfg.APIBase, cfg.WebBase}, "\x00")
	return s.client.get(cfgKey, id != "" && key != "", func() *githubapp.Client {
		c, err := githubapp.New(cfg)
		if err != nil {
			slog.Error("github app credentials rejected", "err", err)
			return nil
		}
		return c
	})
}

// Configured reports whether the GitHub App credentials are usable.
func (s *GitHubService) Configured() bool { return s.gh() != nil }

func (s *GitHubService) require() (*githubapp.Client, error) {
	c := s.gh()
	if c == nil {
		return nil, apierr.Unavailable("GitHub isn't connected on this server yet.")
	}
	return c, nil
}

func (s *GitHubService) redirectURI() string {
	return strings.TrimRight(s.opts.Origin, "/") + "/github/callback"
}

// --- signed state ---

type ghState struct {
	Purpose   string    `json:"p"`
	UserID    uuid.UUID `json:"u"`
	ProductID uuid.UUID `json:"r,omitempty"`
	Expires   int64     `json:"e"`
}

func (s *GitHubService) sign(st ghState) string {
	st.Expires = s.now().Add(stateTTL).Unix()
	raw, _ := json.Marshal(st)
	body := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, []byte("productexit/github-state/v1:"+s.opts.Secret))
	mac.Write([]byte(body))
	return body + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *GitHubService) verify(token string) (ghState, bool) {
	body, sig, ok := strings.Cut(token, ".")
	if !ok {
		return ghState{}, false
	}
	mac := hmac.New(sha256.New, []byte("productexit/github-state/v1:"+s.opts.Secret))
	mac.Write([]byte(body))
	want, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !hmac.Equal(want, mac.Sum(nil)) {
		return ghState{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return ghState{}, false
	}
	var st ghState
	if json.Unmarshal(raw, &st) != nil || s.now().Unix() > st.Expires {
		return ghState{}, false
	}
	return st, true
}

var errBadGitHubState = apierr.Validation("This GitHub link expired. Start again from Product Exit.")

// ownedProduct returns nil when ownerID owns the product.
func (s *GitHubService) ownedProduct(ctx context.Context, ownerID, productID uuid.UUID) error {
	var owner uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT owner_id FROM products WHERE id = $1`, productID).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && owner != ownerID) {
		return errProductNotFound
	}
	return err
}

// InstallURL returns GitHub's page for installing the app on the seller's
// account, which returns to /github/callback.
func (s *GitHubService) InstallURL(ctx context.Context, ownerID, productID uuid.UUID) (string, error) {
	c, err := s.require()
	if err != nil {
		return "", err
	}
	slug := s.settings.Get("GITHUB_APP_SLUG")
	if slug == "" || !c.OAuthConfigured() {
		return "", apierr.Unavailable("GitHub isn't fully set up on this server yet.")
	}
	if err := s.ownedProduct(ctx, ownerID, productID); err != nil {
		return "", err
	}
	if err := requireNotChannel(ctx, s.pool, productID); err != nil {
		return "", err
	}
	return c.WebBase() + "/apps/" + slug + "/installations/new?state=" + s.sign(ghState{Purpose: stateInstall, UserID: ownerID, ProductID: productID}), nil
}

// LinkURL returns GitHub's authorize page, where a buyer proves their account.
func (s *GitHubService) LinkURL(userID uuid.UUID) (string, error) {
	c, err := s.require()
	if err != nil {
		return "", err
	}
	if !c.OAuthConfigured() {
		return "", apierr.Unavailable("Signing in with GitHub isn't set up on this server yet.")
	}
	return c.AuthorizeURL(s.sign(ghState{Purpose: stateLink, UserID: userID}), s.redirectURI()), nil
}

// CallbackResult says what a finished GitHub round trip did.
type CallbackResult struct {
	Purpose   string     `json:"purpose"` // install | link
	ProductID *uuid.UUID `json:"productId"`
	Login     string     `json:"login"`
}

// Callback finishes an install or a sign-in. The OAuth code proves who is
// calling: an installation is accepted only if GitHub lists it for the
// signed-in GitHub user, so a made-up installation id can't be claimed.
func (s *GitHubService) Callback(ctx context.Context, userID uuid.UUID, code, state string, installationID int64) (CallbackResult, error) {
	c, err := s.require()
	if err != nil {
		return CallbackResult{}, err
	}
	st, ok := s.verify(state)
	if !ok || st.UserID != userID {
		return CallbackResult{}, errBadGitHubState
	}
	if code == "" {
		return CallbackResult{}, apierr.Validation("GitHub didn't return an authorization code. Try again.")
	}
	token, err := c.ExchangeCode(ctx, code)
	if err != nil {
		return CallbackResult{}, githubFailure(ctx, err, "GitHub rejected the sign-in. Try again.")
	}
	user, err := c.CurrentUser(ctx, token)
	if err != nil {
		return CallbackResult{}, githubFailure(ctx, err, "Couldn't read your GitHub account.")
	}
	switch st.Purpose {
	case stateLink:
		err := repos.SaveGitHubIdentity(ctx, s.pool, userID, user.ID, user.Login)
		if errors.Is(err, repos.ErrConflict) {
			return CallbackResult{}, apierr.Conflict("That GitHub account is linked to another Product Exit account.")
		}
		if err != nil {
			return CallbackResult{}, err
		}
		return CallbackResult{Purpose: stateLink, Login: user.Login}, nil
	case stateInstall:
		if installationID == 0 {
			return CallbackResult{}, apierr.Validation("GitHub didn't say which installation to use.")
		}
		ids, err := c.UserInstallationIDs(ctx, token)
		if err != nil {
			return CallbackResult{}, githubFailure(ctx, err, "Couldn't check your GitHub installations.")
		}
		found := false
		for _, id := range ids {
			found = found || id == installationID
		}
		if !found {
			return CallbackResult{}, apierr.Forbidden("That installation doesn't belong to your GitHub account.")
		}
		inst, err := c.GetInstallation(ctx, installationID)
		if err != nil {
			return CallbackResult{}, githubFailure(ctx, err, "Couldn't read the installation.")
		}
		err = repos.UpsertGitHubInstallation(ctx, s.pool, userID, installationID, inst.AccountLogin, inst.AccountType)
		if errors.Is(err, repos.ErrConflict) {
			return CallbackResult{}, apierr.Conflict("That installation is connected to another Product Exit account.")
		}
		if err != nil {
			return CallbackResult{}, err
		}
		pid := st.ProductID
		return CallbackResult{Purpose: stateInstall, ProductID: &pid}, nil
	}
	return CallbackResult{}, errBadGitHubState
}

// Identity returns the GitHub account the user linked, or nil.
func (s *GitHubService) Identity(ctx context.Context, userID uuid.UUID) (*models.GitHubIdentity, error) {
	g, _, err := repos.GitHubIdentity(ctx, s.pool, userID)
	if errors.Is(err, repos.ErrNotFound) {
		return nil, nil
	}
	return &g, err
}

// UnlinkIdentity forgets the user's GitHub account.
func (s *GitHubService) UnlinkIdentity(ctx context.Context, userID uuid.UUID) error {
	return repos.DeleteGitHubIdentity(ctx, s.pool, userID)
}

// Settings returns the product's GitHub connection: the seller's
// installations, the repositories they could link, and the linked ones.
func (s *GitHubService) Settings(ctx context.Context, ownerID, productID uuid.UUID) (models.GitHubSettings, error) {
	out := models.GitHubSettings{Installations: []models.GitHubInstallation{}, Available: []models.GitHubAvailableRepo{},
		Repos: []models.GitHubRepo{}, SuggestedTechStack: []string{}}
	if err := s.ownedProduct(ctx, ownerID, productID); err != nil {
		return out, err
	}
	rows, err := repos.ProductRepos(ctx, s.pool, productID)
	if err != nil {
		return out, err
	}
	for _, r := range rows {
		out.Repos = append(out.Repos, presentRepo(r))
	}
	for _, l := range repos.AggregateLanguages(rows) {
		if l.ShareBps >= 500 && len(out.SuggestedTechStack) < 6 {
			out.SuggestedTechStack = append(out.SuggestedTechStack, l.Name)
		}
	}
	c := s.gh()
	out.Configured = c != nil && c.OAuthConfigured() && s.settings != nil && s.settings.Get("GITHUB_APP_SLUG") != ""
	if c == nil {
		return out, nil
	}
	insts, err := repos.GitHubInstallations(ctx, s.pool, ownerID)
	if err != nil {
		return out, err
	}
	var all []models.GitHubAvailableRepo
	for _, in := range insts {
		tok, err := c.InstallationToken(ctx, in.ID)
		if githubapp.IsNotFound(err) {
			// Uninstalled on GitHub; the webhook may have been missed.
			if err := s.forgetInstallation(ctx, in.ID); err != nil {
				return out, err
			}
			continue
		}
		if err != nil {
			slog.WarnContext(ctx, "github installation token failed", "err", err)
			continue
		}
		list, err := c.InstallationRepos(ctx, tok)
		if err != nil {
			slog.WarnContext(ctx, "github repo list failed", "err", err)
			continue
		}
		out.Installations = append(out.Installations, in)
		for _, r := range list {
			all = append(all, models.GitHubAvailableRepo{RepoID: r.ID, InstallationID: in.ID, FullName: r.FullName, Private: r.Private})
		}
	}
	ids := make([]int64, 0, len(all))
	for _, r := range all {
		ids = append(ids, r.RepoID)
	}
	linked, err := repos.LinkedRepoIDs(ctx, s.pool, ids)
	if err != nil {
		return out, err
	}
	for _, r := range all {
		r.Linked = linked[r.RepoID]
		out.Available = append(out.Available, r)
	}
	sort.Slice(out.Available, func(i, j int) bool { return out.Available[i].FullName < out.Available[j].FullName })
	return out, nil
}

func presentRepo(r repos.ProductRepoRow) models.GitHubRepo {
	langs := []models.Language{}
	if len(r.Languages) > 0 {
		langs = repos.AggregateLanguages([]repos.ProductRepoRow{r})
	}
	return models.GitHubRepo{RepoID: r.RepoID, InstallationID: r.InstallationID, FullName: r.FullName, Private: r.Private,
		ShowName: r.ShowName, Languages: langs, Commits30d: r.Commits30d, Commits90d: r.Commits90d,
		LastCommitAt: r.LastCommitAt, Contributors: r.Contributors, RepoCreatedAt: r.RepoCreatedAt, OpenIssues: r.OpenIssues,
		CIConfigured: r.CIConfigured, SyncedAt: r.SyncedAt, SyncError: r.SyncError}
}

func (s *GitHubService) forgetInstallation(ctx context.Context, id int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		products, err := repos.DeleteGitHubInstallation(ctx, tx, id)
		if err != nil {
			return err
		}
		for _, p := range products {
			if err := repos.RefreshGitHubSource(ctx, tx, p); err != nil {
				return err
			}
		}
		return nil
	})
}

// LinkRepo adds a repository to the product. The repository must be visible to
// one of the seller's installations, and can belong to one product only.
func (s *GitHubService) LinkRepo(ctx context.Context, ownerID, productID uuid.UUID, installationID, repoID int64) (models.GitHubSettings, error) {
	c, err := s.require()
	if err != nil {
		return models.GitHubSettings{}, err
	}
	inst, err := repos.GitHubInstallationOwner(ctx, s.pool, installationID)
	if errors.Is(err, repos.ErrNotFound) || (err == nil && inst != ownerID) {
		return models.GitHubSettings{}, apierr.NotFound("Installation not found.")
	}
	if err != nil {
		return models.GitHubSettings{}, err
	}
	tok, err := c.InstallationToken(ctx, installationID)
	if err != nil {
		return models.GitHubSettings{}, githubFailure(ctx, err, "Couldn't reach GitHub for that installation.")
	}
	list, err := c.InstallationRepos(ctx, tok)
	if err != nil {
		return models.GitHubSettings{}, githubFailure(ctx, err, "Couldn't list the repositories.")
	}
	var repo *githubapp.Repo
	for i := range list {
		if list[i].ID == repoID {
			repo = &list[i]
		}
	}
	if repo == nil {
		return models.GitHubSettings{}, apierr.Validation("That repository isn't available to the Product Exit app. Add it in your GitHub installation settings.")
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := lockOwnedContent(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		if err := requireNotChannel(ctx, tx, productID); err != nil {
			return err
		}
		if err := repos.LinkProductRepo(ctx, tx, productID, installationID, repoID, repo.FullName, repo.Private); err != nil {
			if errors.Is(err, repos.ErrConflict) {
				return apierr.Conflict("That repository is already linked to a product.")
			}
			return err
		}
		return repos.AddAudit(ctx, tx, ownerID, "product.github_repo_linked", "product", productID, map[string]any{"repoId": repoID})
	})
	if err != nil {
		return models.GitHubSettings{}, err
	}
	if row, err := repos.ProductRepo(ctx, s.pool, productID, repoID); err == nil {
		s.syncRepo(ctx, row)
	}
	return s.Settings(ctx, ownerID, productID)
}

// UnlinkRepo removes a repository from the product.
func (s *GitHubService) UnlinkRepo(ctx context.Context, ownerID, productID uuid.UUID, repoID int64) (models.GitHubSettings, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := lockOwnedContent(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		ok, err := repos.UnlinkProductRepo(ctx, tx, productID, repoID)
		if err != nil {
			return err
		}
		if !ok {
			return apierr.NotFound("Repository not found.")
		}
		if err := repos.RefreshGitHubSource(ctx, tx, productID); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, ownerID, "product.github_repo_unlinked", "product", productID, map[string]any{"repoId": repoID})
	})
	if err != nil {
		return models.GitHubSettings{}, err
	}
	return s.Settings(ctx, ownerID, productID)
}

// SetShowName chooses whether a repository's name appears on the listing.
func (s *GitHubService) SetShowName(ctx context.Context, ownerID, productID uuid.UUID, repoID int64, show bool) (models.GitHubSettings, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := lockOwnedContent(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		err := repos.SetRepoShowName(ctx, tx, productID, repoID, show)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.NotFound("Repository not found.")
		}
		return err
	})
	if err != nil {
		return models.GitHubSettings{}, err
	}
	return s.Settings(ctx, ownerID, productID)
}

// SyncNow refreshes the product's repository stats on demand.
func (s *GitHubService) SyncNow(ctx context.Context, ownerID, productID uuid.UUID) (models.GitHubSettings, error) {
	if err := s.ownedProduct(ctx, ownerID, productID); err != nil {
		return models.GitHubSettings{}, err
	}
	rows, err := repos.ProductRepos(ctx, s.pool, productID)
	if err != nil {
		return models.GitHubSettings{}, err
	}
	for _, r := range rows {
		if r.LostAccessAt == nil {
			s.syncRepo(ctx, r)
		}
	}
	return s.Settings(ctx, ownerID, productID)
}

// syncRepo reads one repository's stats and stores them. A failure is stored
// on the row, not returned, so one bad repository doesn't stop the others.
func (s *GitHubService) syncRepo(ctx context.Context, r repos.ProductRepoRow) {
	err := s.collect(ctx, r)
	if err == nil {
		return
	}
	msg := "GitHub could not be reached. It will retry."
	if githubapp.IsNotFound(err) {
		msg = "The Product Exit app can no longer see this repository."
	} else {
		// A repository the app lost access to is expected; anything else is not.
		metrics.Fail(ctx, fmt.Errorf("github sync: %w", err))
	}
	slog.WarnContext(ctx, "github sync failed", "repoId", r.RepoID, "err", err)
	if err := repos.SaveRepoSyncError(ctx, s.pool, r.RepoID, msg); err != nil {
		metrics.Fail(ctx, err)
		slog.ErrorContext(ctx, "github sync error not saved", "err", err)
	}
}

func (s *GitHubService) collect(ctx context.Context, r repos.ProductRepoRow) error {
	c := s.gh()
	if c == nil {
		return errors.New("github not configured")
	}
	tok, err := c.InstallationToken(ctx, r.InstallationID)
	if err != nil {
		return err
	}
	repo, err := c.RepoByID(ctx, tok, r.RepoID) // also picks up renames
	if err != nil {
		return err
	}
	name := repo.FullName
	langs, err := c.Languages(ctx, tok, name)
	if err != nil {
		return err
	}
	now := s.now()
	c30, err := c.Commits(ctx, tok, name, now.AddDate(0, 0, -30))
	if err != nil {
		return err
	}
	c90, err := c.Commits(ctx, tok, name, now.AddDate(0, 0, -90))
	if err != nil {
		return err
	}
	last, err := c.LastCommit(ctx, tok, name)
	if err != nil {
		return err
	}
	contributors, err := c.Contributors(ctx, tok, name)
	if err != nil {
		return err
	}
	ci, err := c.HasWorkflows(ctx, tok, name)
	if err != nil {
		return err
	}
	st := repos.RepoStats{FullName: name, Private: repo.Private, Languages: langs, Commits30d: c30, Commits90d: c90,
		Contributors: contributors, RepoCreatedAt: repo.CreatedAt, OpenIssues: repo.OpenIssues, CIConfigured: ci}
	if !last.IsZero() {
		st.LastCommitAt = &last
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := repos.SaveRepoStats(ctx, tx, r.RepoID, st); err != nil {
			return err
		}
		return repos.RefreshGitHubSource(ctx, tx, r.ProductID)
	})
}

// RunSyncer refreshes repository stats daily. It runs in every API instance;
// claiming a repository first keeps two instances off the same one.
func (s *GitHubService) RunSyncer(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	loop := metrics.NewLoop("github_syncer", interval)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			loop.Run(ctx, func(ctx context.Context) {
				safego.Run(ctx, "github syncer", func() {
					s.SyncDue(ctx)
				})
			})
		}
	}
}

// SyncDue syncs repositories whose stats are older than a day.
func (s *GitHubService) SyncDue(ctx context.Context) {
	if !s.Configured() {
		return
	}
	due, err := repos.ClaimDueRepos(ctx, s.pool, statsMaxAge, 25)
	if err != nil {
		metrics.Fail(ctx, err)
		slog.ErrorContext(ctx, "github sync claim failed", "err", err)
		return
	}
	for _, r := range due {
		safego.Run(ctx, "github repo sync", func() { s.syncRepo(ctx, r) })
	}
}

// HandleWebhook applies a GitHub App webhook. Only installation removals and
// repository removals matter. A repository removed while a handover is waiting
// on it stays linked (marked lost) so the buyer's transfer check can use it.
func (s *GitHubService) HandleWebhook(ctx context.Context, body []byte, signature, event string) error {
	secret := ""
	if s.settings != nil {
		secret = s.settings.Get("GITHUB_WEBHOOK_SECRET")
	}
	if secret == "" {
		if !s.opts.AllowUnsignedWebhooks {
			return apierr.Unauthorized("Webhook secret is not configured.")
		}
	} else if !githubapp.ValidSignature(secret, signature, body) {
		return apierr.Unauthorized("Invalid GitHub signature.")
	}
	if event != "installation" && event != "installation_repositories" {
		return nil
	}
	ev, err := githubapp.ParseWebhook(body)
	if err != nil {
		return apierr.BadRequest("Invalid GitHub event.")
	}
	if ev.Installation.ID == 0 {
		return nil
	}
	switch {
	case event == "installation" && ev.Action == "deleted":
		return s.installationGone(ctx, ev.Installation.ID)
	case event == "installation_repositories" && ev.Action == "removed":
		ids := make([]int64, 0, len(ev.RepositoriesRemoved))
		for _, r := range ev.RepositoriesRemoved {
			ids = append(ids, r.ID)
		}
		return s.reposRemoved(ctx, ev.Installation.ID, ids)
	}
	return nil
}

func (s *GitHubService) installationGone(ctx context.Context, id int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT repo_id FROM product_repos WHERE installation_id = $1`, id)
		if err != nil {
			return err
		}
		var ids []int64
		for rows.Next() {
			var rid int64
			if err := rows.Scan(&rid); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, rid)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if err := s.dropOrKeep(ctx, tx, id, ids); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM github_installations WHERE id = $1 AND NOT EXISTS (SELECT 1 FROM product_repos WHERE installation_id = $1)`, id)
		return err
	})
}

func (s *GitHubService) reposRemoved(ctx context.Context, installationID int64, ids []int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return s.dropOrKeep(ctx, tx, installationID, ids) })
}

// dropOrKeep unlinks repositories the app lost, except those a handover is
// still waiting on, which are marked lost and kept.
func (s *GitHubService) dropOrKeep(ctx context.Context, tx pgx.Tx, installationID int64, repoIDs []int64) error {
	if len(repoIDs) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT repo_id, product_id FROM product_repos WHERE installation_id = $1 AND repo_id = ANY($2)`, installationID, repoIDs)
	if err != nil {
		return err
	}
	type pr struct {
		repo    int64
		product uuid.UUID
	}
	var found []pr
	for rows.Next() {
		var x pr
		if err := rows.Scan(&x.repo, &x.product); err != nil {
			rows.Close()
			return err
		}
		found = append(found, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var keep, drop []int64
	affected := map[uuid.UUID]bool{}
	for _, x := range found {
		open, err := repos.ProductHasOpenRepoHandover(ctx, tx, x.product)
		if err != nil {
			return err
		}
		if open {
			keep = append(keep, x.repo)
		} else {
			drop = append(drop, x.repo)
			affected[x.product] = true
		}
	}
	if len(keep) > 0 {
		if _, err := repos.MarkReposLost(ctx, tx, installationID, keep); err != nil {
			return err
		}
	}
	if len(drop) > 0 {
		if _, err := repos.UnlinkRepos(ctx, tx, installationID, drop); err != nil {
			return err
		}
	}
	for p := range affected {
		if err := repos.RefreshGitHubSource(ctx, tx, p); err != nil {
			return err
		}
	}
	return nil
}

// --- verified repository transfer ---

type transferCheck struct {
	repo   repos.ProductRepoRow
	method string // owner | admin
}

// CheckTransfer confirms the repositories of a deal's product now belong to
// the buyer (they own them, or have admin rights), then confirms the handover
// item. The buyer must have proved their GitHub account first.
func (s *GitHubService) CheckTransfer(ctx context.Context, buyerID, dealID, itemID uuid.UUID) (models.Deal, error) {
	c, err := s.require()
	if err != nil {
		return models.Deal{}, err
	}
	if err := requireVerifiedEmail(ctx, s.pool, buyerID); err != nil {
		return models.Deal{}, err
	}
	deal, err := s.deals.Get(ctx, buyerID, dealID)
	if err != nil {
		return models.Deal{}, err
	}
	if deal.ViewerRole != "buyer" {
		return models.Deal{}, apierr.Forbidden("Only the buyer can check the transfer.")
	}
	var item *models.HandoverItem
	for i := range deal.Items {
		if deal.Items[i].ID == itemID {
			item = &deal.Items[i]
		}
	}
	if item == nil {
		return models.Deal{}, errItemNotFound
	}
	if item.Kind != "github_repo" {
		return models.Deal{}, apierr.Validation("Only a GitHub repository item can be checked this way.")
	}
	if deal.Status == models.DealDisputed {
		return models.Deal{}, errDealPaused
	}
	if deal.Status != models.DealHandover {
		return models.Deal{}, apierr.Conflict("Items can be checked during the handover.")
	}
	if item.ConfirmedAt != nil {
		return models.Deal{}, apierr.Conflict("You already confirmed this item.")
	}
	ident, _, err := repos.GitHubIdentity(ctx, s.pool, buyerID)
	if errors.Is(err, repos.ErrNotFound) {
		return models.Deal{}, apierr.New(http.StatusConflict, "GITHUB_NOT_LINKED", "Link your GitHub account first, so we know whose repository to look for.")
	}
	if err != nil {
		return models.Deal{}, err
	}
	productID, err := repos.DealProductID(ctx, s.pool, dealID)
	if err != nil {
		return models.Deal{}, err
	}
	rows, err := repos.ProductRepos(ctx, s.pool, productID)
	if err != nil {
		return models.Deal{}, err
	}
	if len(rows) == 0 {
		return models.Deal{}, apierr.Validation("No GitHub repository is linked to this listing, so there is nothing to check. Confirm the item by hand.")
	}
	var passed []transferCheck
	var waiting []string
	for _, r := range rows {
		method, err := s.repoBelongsTo(ctx, c, r, ident.Login)
		if err != nil {
			return models.Deal{}, githubFailure(ctx, err, "GitHub couldn't be reached. Try again shortly.")
		}
		if method == "" {
			waiting = append(waiting, r.FullName)
			continue
		}
		passed = append(passed, transferCheck{r, method})
	}
	if len(waiting) > 0 {
		return models.Deal{}, apierr.Conflict("Not yet: " + strings.Join(waiting, ", ") +
			" isn't owned by @" + ident.Login + " and you don't have admin rights on it. If it is private, ask the seller to transfer it or add you as an admin, then check again.")
	}

	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		d, err := repos.LockDeal(ctx, tx, dealID)
		if err != nil {
			return err
		}
		if d.Status != models.DealHandover {
			return apierr.Conflict("Items can be checked during the handover.")
		}
		it, err := repos.LockHandoverItem(ctx, tx, dealID, itemID)
		if err != nil {
			return err
		}
		if it.ConfirmedAt != nil {
			return apierr.Conflict("You already confirmed this item.")
		}
		if it.SentAt == nil {
			if err := repos.SetItemSent(ctx, tx, itemID, true, "Verified through GitHub"); err != nil {
				return err
			}
		}
		names := make([]string, 0, len(passed))
		for _, p := range passed {
			names = append(names, p.repo.FullName+" ("+p.method+")")
		}
		return s.deals.confirmItem(ctx, tx, buyerID, dealID, d, it, models.EventRepoTransferVerified,
			map[string]any{"login": ident.Login, "repos": names})
	})
	if err != nil {
		return models.Deal{}, err
	}
	s.afterTransfer(ctx, c, passed)
	return s.deals.Get(ctx, buyerID, dealID)
}

// repoBelongsTo says how login relates to the repository: "owner", "admin",
// or "" when neither can be shown yet.
func (s *GitHubService) repoBelongsTo(ctx context.Context, c *githubapp.Client, r repos.ProductRepoRow, login string) (string, error) {
	tok := ""
	if r.LostAccessAt == nil {
		t, err := c.InstallationToken(ctx, r.InstallationID)
		switch {
		case err == nil:
			tok = t
		case githubapp.IsNotFound(err):
		default:
			return "", err
		}
	}
	if tok != "" {
		repo, err := c.RepoByID(ctx, tok, r.RepoID)
		switch {
		case err == nil:
			if strings.EqualFold(repo.Owner.Login, login) {
				return "owner", nil
			}
			perm, err := c.CollaboratorPermission(ctx, tok, repo.FullName, login)
			if err != nil {
				return "", err
			}
			if perm == "admin" {
				return "admin", nil
			}
			return "", nil
		case githubapp.IsNotFound(err):
			// The app lost the repository, probably because it moved. Look from outside.
		default:
			return "", err
		}
	}
	repo, err := c.RepoByID(ctx, "", r.RepoID)
	if githubapp.IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if strings.EqualFold(repo.Owner.Login, login) {
		return "owner", nil
	}
	return "", nil
}

// afterTransfer unlinks the repositories that moved and uninstalls the app
// from the seller's account once nothing else uses it. Failures only log: the
// buyer's item is already confirmed.
func (s *GitHubService) afterTransfer(ctx context.Context, c *githubapp.Client, passed []transferCheck) {
	for _, p := range passed {
		var installations []int64
		err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			if _, err := repos.UnlinkProductRepo(ctx, tx, p.repo.ProductID, p.repo.RepoID); err != nil {
				return err
			}
			if err := repos.RefreshGitHubSource(ctx, tx, p.repo.ProductID); err != nil {
				return err
			}
			var left int
			if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM product_repos WHERE installation_id = $1`, p.repo.InstallationID).Scan(&left); err != nil {
				return err
			}
			if left == 0 {
				installations = append(installations, p.repo.InstallationID)
				_, err := tx.Exec(ctx, `DELETE FROM github_installations WHERE id = $1`, p.repo.InstallationID)
				return err
			}
			return nil
		})
		if err != nil {
			slog.ErrorContext(ctx, "github cleanup after transfer failed", "repoId", p.repo.RepoID, "err", err)
			continue
		}
		for _, id := range installations {
			if err := c.DeleteInstallation(ctx, id); err != nil && !githubapp.IsNotFound(err) {
				slog.WarnContext(ctx, "github uninstall after transfer failed", "installation", strconv.FormatInt(id, 10), "err", err)
			}
		}
	}
}

func githubFailure(ctx context.Context, err error, msg string) error {
	var a *githubapp.APIError
	if errors.As(err, &a) {
		slog.ErrorContext(ctx, "github request failed", "status", a.Status, "body", a.Body)
	} else {
		slog.ErrorContext(ctx, "github request failed", "err", err)
	}
	return apierr.New(http.StatusBadGateway, "BAD_GATEWAY", msg)
}
