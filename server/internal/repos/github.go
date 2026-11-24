package repos

import (
	"context"
	"encoding/json"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// ProductRepoRow is a linked repository with its stored stats.
type ProductRepoRow struct {
	ProductID      uuid.UUID
	InstallationID int64
	RepoID         int64
	FullName       string
	Private        bool
	ShowName       bool
	Languages      map[string]int64
	Commits30d     *int
	Commits90d     *int
	LastCommitAt   *time.Time
	Contributors   *int
	RepoCreatedAt  *time.Time
	OpenIssues     *int
	CIConfigured   *bool
	SyncedAt       *time.Time
	SyncError      string
	LostAccessAt   *time.Time
}

// RepoStats is the daily sync's output for one repository.
type RepoStats struct {
	FullName      string
	Private       bool
	Languages     map[string]int64
	Commits30d    int
	Commits90d    int
	LastCommitAt  *time.Time
	Contributors  int
	RepoCreatedAt time.Time
	OpenIssues    int
	CIConfigured  bool
}

const productRepoCols = `product_id, installation_id, repo_id, full_name, private, show_name, languages,
	commits_30d, commits_90d, last_commit_at, contributors, repo_created_at, open_issues, ci_configured,
	stats_synced_at, sync_error, lost_access_at`

func scanProductRepo(row rowScanner) (ProductRepoRow, error) {
	var r ProductRepoRow
	var langs []byte
	if err := row.Scan(&r.ProductID, &r.InstallationID, &r.RepoID, &r.FullName, &r.Private, &r.ShowName, &langs,
		&r.Commits30d, &r.Commits90d, &r.LastCommitAt, &r.Contributors, &r.RepoCreatedAt, &r.OpenIssues,
		&r.CIConfigured, &r.SyncedAt, &r.SyncError, &r.LostAccessAt); err != nil {
		return r, err
	}
	r.Languages = map[string]int64{}
	_ = json.Unmarshal(langs, &r.Languages)
	return r, nil
}

// UpsertGitHubInstallation records an installation for a user. An installation
// already recorded for someone else is a conflict.
func UpsertGitHubInstallation(ctx context.Context, db DBTX, userID uuid.UUID, id int64, login, accountType string) error {
	tag, err := db.Exec(ctx, `
		INSERT INTO github_installations (id, user_id, account_login, account_type) VALUES ($1, $2, $3, $4)
		ON CONFLICT (id) DO UPDATE SET account_login = EXCLUDED.account_login, account_type = EXCLUDED.account_type
		WHERE github_installations.user_id = EXCLUDED.user_id`, id, userID, login, accountType)
	if err != nil {
		return translate(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrConflict
	}
	return nil
}

// GitHubInstallations lists a user's installations.
func GitHubInstallations(ctx context.Context, db DBTX, userID uuid.UUID) ([]models.GitHubInstallation, error) {
	rows, err := db.Query(ctx, `SELECT id, account_login, account_type FROM github_installations WHERE user_id = $1 ORDER BY created_at`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.GitHubInstallation{}
	for rows.Next() {
		var i models.GitHubInstallation
		if err := rows.Scan(&i.ID, &i.AccountLogin, &i.AccountType); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// GitHubInstallationOwner returns the user who owns an installation.
func GitHubInstallationOwner(ctx context.Context, db DBTX, id int64) (uuid.UUID, error) {
	var u uuid.UUID
	err := db.QueryRow(ctx, `SELECT user_id FROM github_installations WHERE id = $1`, id).Scan(&u)
	return u, translate(err)
}

// DeleteGitHubInstallation forgets an installation and unlinks its repositories.
// It returns the products that lost a repository.
func DeleteGitHubInstallation(ctx context.Context, db DBTX, id int64) ([]uuid.UUID, error) {
	rows, err := db.Query(ctx, `SELECT DISTINCT product_id FROM product_repos WHERE installation_id = $1`, id)
	if err != nil {
		return nil, err
	}
	products, err := collectUUIDs(rows)
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(ctx, `DELETE FROM github_installations WHERE id = $1`, id); err != nil {
		return nil, err
	}
	return products, nil
}

func collectUUIDs(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
	Close()
}) ([]uuid.UUID, error) {
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var u uuid.UUID
		if err := rows.Scan(&u); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// LinkProductRepo links a repository. A repository already linked to any
// product is a conflict.
func LinkProductRepo(ctx context.Context, db DBTX, productID uuid.UUID, installationID, repoID int64, fullName string, private bool) error {
	_, err := db.Exec(ctx, `
		INSERT INTO product_repos (product_id, installation_id, repo_id, full_name, private)
		VALUES ($1, $2, $3, $4, $5)`, productID, installationID, repoID, fullName, private)
	return translate(err)
}

// ProductRepos returns a product's linked repositories, oldest first.
func ProductRepos(ctx context.Context, db DBTX, productID uuid.UUID) ([]ProductRepoRow, error) {
	rows, err := db.Query(ctx, `SELECT `+productRepoCols+` FROM product_repos WHERE product_id = $1 ORDER BY id`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ProductRepoRow{}
	for rows.Next() {
		r, err := scanProductRepo(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ProductRepo returns one linked repository.
func ProductRepo(ctx context.Context, db DBTX, productID uuid.UUID, repoID int64) (ProductRepoRow, error) {
	r, err := scanProductRepo(db.QueryRow(ctx,
		`SELECT `+productRepoCols+` FROM product_repos WHERE product_id = $1 AND repo_id = $2`, productID, repoID))
	return r, translate(err)
}

// LinkedRepoIDs returns which of the given repositories belong to any product.
func LinkedRepoIDs(ctx context.Context, db DBTX, repoIDs []int64) (map[int64]bool, error) {
	out := map[int64]bool{}
	if len(repoIDs) == 0 {
		return out, nil
	}
	rows, err := db.Query(ctx, `SELECT repo_id FROM product_repos WHERE repo_id = ANY($1)`, repoIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// UnlinkProductRepo removes a link. It reports whether one existed.
func UnlinkProductRepo(ctx context.Context, db DBTX, productID uuid.UUID, repoID int64) (bool, error) {
	tag, err := db.Exec(ctx, `DELETE FROM product_repos WHERE product_id = $1 AND repo_id = $2`, productID, repoID)
	return tag.RowsAffected() > 0, err
}

// UnlinkRepos removes links by repository id, for the app webhooks. It returns
// the products that lost a repository.
func UnlinkRepos(ctx context.Context, db DBTX, installationID int64, repoIDs []int64) ([]uuid.UUID, error) {
	rows, err := db.Query(ctx, `
		DELETE FROM product_repos WHERE installation_id = $1 AND repo_id = ANY($2) RETURNING product_id`, installationID, repoIDs)
	if err != nil {
		return nil, err
	}
	return collectUUIDs(rows)
}

// SetRepoShowName chooses whether the repository's name is public.
func SetRepoShowName(ctx context.Context, db DBTX, productID uuid.UUID, repoID int64, show bool) error {
	tag, err := db.Exec(ctx, `UPDATE product_repos SET show_name = $3 WHERE product_id = $1 AND repo_id = $2`, productID, repoID, show)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SaveRepoStats stores a sync result.
func SaveRepoStats(ctx context.Context, db DBTX, repoID int64, st RepoStats) error {
	langs, err := json.Marshal(st.Languages)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		UPDATE product_repos SET full_name = $2, private = $3, languages = $4, commits_30d = $5, commits_90d = $6,
		    last_commit_at = $7, contributors = $8, repo_created_at = $9, open_issues = $10, ci_configured = $11,
		    stats_synced_at = now(), sync_error = ''
		WHERE repo_id = $1`,
		repoID, st.FullName, st.Private, langs, st.Commits30d, st.Commits90d, st.LastCommitAt, st.Contributors,
		st.RepoCreatedAt, st.OpenIssues, st.CIConfigured)
	return err
}

// SaveRepoSyncError records why a sync failed and moves the repository to the back of the queue.
func SaveRepoSyncError(ctx context.Context, db DBTX, repoID int64, msg string) error {
	if len(msg) > 300 {
		msg = msg[:300]
	}
	_, err := db.Exec(ctx, `UPDATE product_repos SET sync_error = $2, stats_synced_at = COALESCE(stats_synced_at, now() - interval '23 hours') WHERE repo_id = $1`, repoID, msg)
	return err
}

// ClaimDueRepos returns repositories whose stats are older than maxAge, marking
// them claimed so another instance skips them for a while.
func ClaimDueRepos(ctx context.Context, db DBTX, maxAge time.Duration, limit int) ([]ProductRepoRow, error) {
	rows, err := db.Query(ctx, `
		WITH due AS (
		    SELECT id FROM product_repos
		    WHERE lost_access_at IS NULL AND (stats_synced_at IS NULL OR stats_synced_at < now() - make_interval(secs => $1))
		      AND (sync_claimed_at IS NULL OR sync_claimed_at < now() - interval '10 minutes')
		    ORDER BY stats_synced_at NULLS FIRST LIMIT $2
		    FOR UPDATE SKIP LOCKED)
		UPDATE product_repos r SET sync_claimed_at = now() FROM due WHERE r.id = due.id
		RETURNING `+productRepoCols, maxAge.Seconds(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ProductRepoRow
	for rows.Next() {
		r, err := scanProductRepo(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// RefreshGitHubSource keeps the product's "github" source row and language
// list in step with its linked repositories. With none left, the source is removed.
func RefreshGitHubSource(ctx context.Context, db DBTX, productID uuid.UUID) error {
	repos, err := ProductRepos(ctx, db, productID)
	if err != nil {
		return err
	}
	if len(repos) == 0 {
		_, err := db.Exec(ctx, `DELETE FROM product_sources WHERE product_id = $1 AND kind = 'github'`, productID)
		return err
	}
	commits := 0
	var synced *time.Time
	for _, r := range repos {
		if r.Commits90d != nil {
			commits += *r.Commits90d
		}
		if r.SyncedAt != nil && (synced == nil || r.SyncedAt.After(*synced)) {
			synced = r.SyncedAt
		}
	}
	if _, err := db.Exec(ctx, `
		INSERT INTO product_sources (product_id, kind, external_ref, commit_count, last_synced_at)
		VALUES ($1, 'github', $2, $3, $4)
		ON CONFLICT (product_id, kind) DO UPDATE
		SET external_ref = EXCLUDED.external_ref, commit_count = EXCLUDED.commit_count, last_synced_at = EXCLUDED.last_synced_at`,
		productID, repos[0].FullName, commits, synced); err != nil {
		return err
	}
	langs := AggregateLanguages(repos)
	if len(langs) == 0 {
		return nil
	}
	if _, err := db.Exec(ctx, `DELETE FROM product_languages WHERE product_id = $1`, productID); err != nil {
		return err
	}
	for _, l := range langs {
		if _, err := db.Exec(ctx, `INSERT INTO product_languages (product_id, name, share_bps) VALUES ($1, $2, $3)`,
			productID, l.Name, l.ShareBps); err != nil {
			return err
		}
	}
	return nil
}

// AggregateLanguages merges the repositories' bytes into shares in basis
// points. Shares sum to 10000, biggest first, at most 12 languages.
func AggregateLanguages(repos []ProductRepoRow) []models.Language {
	total := map[string]int64{}
	var sum int64
	for _, r := range repos {
		for name, n := range r.Languages {
			if n > 0 && len(name) <= 40 {
				total[name] += n
				sum += n
			}
		}
	}
	if sum == 0 {
		return nil
	}
	out := make([]models.Language, 0, len(total))
	for name, n := range total {
		if bps := int(n * 10000 / sum); bps > 0 {
			out = append(out, models.Language{Name: name, ShareBps: bps})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ShareBps != out[j].ShareBps {
			return out[i].ShareBps > out[j].ShareBps
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > 12 {
		out = out[:12]
	}
	return out
}

// bytesPerLine is the rough size of a line of code, for the line estimate.
const bytesPerLine = 40

// ListingCode builds the public Code card from synced repositories, or nil
// when none has been synced yet.
func ListingCode(ctx context.Context, db DBTX, productID uuid.UUID, now time.Time) (*models.ListingCode, error) {
	repos, err := ProductRepos(ctx, db, productID)
	if err != nil {
		return nil, err
	}
	c := &models.ListingCode{Verified: true, Languages: []models.Language{}, RepoNames: []string{}}
	var oldest *time.Time
	var bytes int64
	synced := 0
	for _, r := range repos {
		if r.SyncedAt == nil {
			continue
		}
		synced++
		if r.Commits30d != nil {
			c.Commits30d += *r.Commits30d
		}
		if r.Commits90d != nil {
			c.Commits90d += *r.Commits90d
		}
		if r.LastCommitAt != nil && (c.LastCommitAt == nil || r.LastCommitAt.After(*c.LastCommitAt)) {
			c.LastCommitAt = r.LastCommitAt
		}
		// Contributors can overlap between repositories, so take the largest.
		if r.Contributors != nil && *r.Contributors > c.Contributors {
			c.Contributors = *r.Contributors
		}
		if r.OpenIssues != nil {
			c.OpenIssues += *r.OpenIssues
		}
		if r.CIConfigured != nil && *r.CIConfigured {
			c.CIConfigured = true
		}
		if r.RepoCreatedAt != nil && (oldest == nil || r.RepoCreatedAt.Before(*oldest)) {
			oldest = r.RepoCreatedAt
		}
		if c.SyncedAt == nil || r.SyncedAt.After(*c.SyncedAt) {
			c.SyncedAt = r.SyncedAt
		}
		for _, n := range r.Languages {
			bytes += n
		}
		if r.ShowName {
			c.RepoNames = append(c.RepoNames, r.FullName)
		}
	}
	if synced == 0 {
		return nil, nil
	}
	c.Languages = AggregateLanguages(repos)
	if c.Languages == nil {
		c.Languages = []models.Language{}
	}
	c.ApproxLines = bytes / bytesPerLine
	if oldest != nil {
		c.RepoAgeMonths = int(now.Sub(*oldest).Hours() / 24 / 30.44)
	}
	return c, nil
}

// GitHubIdentity returns the GitHub account a user linked.
func GitHubIdentity(ctx context.Context, db DBTX, userID uuid.UUID) (models.GitHubIdentity, int64, error) {
	var g models.GitHubIdentity
	var ghID int64
	err := db.QueryRow(ctx, `SELECT login, linked_at, github_user_id FROM github_identities WHERE user_id = $1`, userID).
		Scan(&g.Login, &g.LinkedAt, &ghID)
	return g, ghID, translate(err)
}

// SaveGitHubIdentity links a GitHub account to a user. An account already
// linked to another user is a conflict.
func SaveGitHubIdentity(ctx context.Context, db DBTX, userID uuid.UUID, ghID int64, login string) error {
	_, err := db.Exec(ctx, `
		INSERT INTO github_identities (user_id, github_user_id, login) VALUES ($1, $2, $3)
		ON CONFLICT (user_id) DO UPDATE SET github_user_id = EXCLUDED.github_user_id, login = EXCLUDED.login, linked_at = now()`,
		userID, ghID, login)
	return translate(err)
}

// DeleteGitHubIdentity unlinks a user's GitHub account.
func DeleteGitHubIdentity(ctx context.Context, db DBTX, userID uuid.UUID) error {
	_, err := db.Exec(ctx, `DELETE FROM github_identities WHERE user_id = $1`, userID)
	return err
}

// MarkReposLost flags repositories the installation can no longer see, keeping
// the link for a pending transfer check. It returns the products affected.
func MarkReposLost(ctx context.Context, db DBTX, installationID int64, repoIDs []int64) ([]uuid.UUID, error) {
	rows, err := db.Query(ctx, `
		UPDATE product_repos SET lost_access_at = COALESCE(lost_access_at, now())
		WHERE installation_id = $1 AND repo_id = ANY($2) RETURNING product_id`, installationID, repoIDs)
	if err != nil {
		return nil, err
	}
	return collectUUIDs(rows)
}

// ProductHasOpenRepoHandover reports whether a deal for the product is in the
// handover with a GitHub repository item the buyer hasn't confirmed.
func ProductHasOpenRepoHandover(ctx context.Context, db DBTX, productID uuid.UUID) (bool, error) {
	var n int
	err := db.QueryRow(ctx, `
		SELECT count(*)::int FROM handover_items i
		JOIN deals d ON d.id = i.deal_id JOIN listings l ON l.id = d.listing_id
		WHERE l.product_id = $1 AND i.kind = 'github_repo' AND i.buyer_confirmed_at IS NULL
		  AND d.status IN ('handover_in_progress', 'inspection', 'disputed')`, productID).Scan(&n)
	return n > 0, err
}

// DealProductID returns the product a deal is about.
func DealProductID(ctx context.Context, db DBTX, dealID uuid.UUID) (uuid.UUID, error) {
	var p uuid.UUID
	err := db.QueryRow(ctx, `SELECT l.product_id FROM deals d JOIN listings l ON l.id = d.listing_id WHERE d.id = $1`, dealID).Scan(&p)
	return p, translate(err)
}
