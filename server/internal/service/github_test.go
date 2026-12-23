package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// fakeGitHub answers the few GitHub endpoints the integration uses. The
// repository's owner is mutable so a test can "transfer" it.
type fakeGitHub struct {
	mu          sync.Mutex
	installID   int64
	repoID      int64
	owner       string
	login       string // the GitHub user the OAuth code belongs to
	userID      int64
	hidden      bool // the installation can no longer see the repo
	uninstalled []int64
	admins      map[string]bool
	tokenStatus int  // non-zero: minting an installation token answers this
	tooLarge    bool // the contributor list is too large for the API
}

func (f *fakeGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := r.URL.Path
	repoJSON := fmt.Sprintf(`{"id":%d,"full_name":"%s/app","private":true,"created_at":"2024-01-01T00:00:00Z","open_issues_count":4,"owner":{"login":"%s","type":"User"}}`, f.repoID, f.owner, f.owner)
	switch {
	case p == "/login/oauth/access_token":
		_, _ = w.Write([]byte(`{"access_token":"user-token"}`))
	case p == "/user":
		_, _ = fmt.Fprintf(w, `{"id":%d,"login":"%s"}`, f.userID, f.login)
	case p == "/user/installations":
		_, _ = fmt.Fprintf(w, `{"installations":[{"id":%d}]}`, f.installID)
	case p == fmt.Sprintf("/app/installations/%d", f.installID) && r.Method == http.MethodGet:
		_, _ = w.Write([]byte(`{"id":` + fmt.Sprint(f.installID) + `,"account":{"login":"seller-co","type":"Organization"}}`))
	case p == fmt.Sprintf("/app/installations/%d", f.installID) && r.Method == http.MethodDelete:
		f.uninstalled = append(f.uninstalled, f.installID)
		w.WriteHeader(http.StatusNoContent)
	case strings.HasSuffix(p, "/access_tokens"):
		if f.tokenStatus != 0 {
			w.WriteHeader(f.tokenStatus)
			return
		}
		if f.hidden {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"token":"inst","expires_at":"` + time.Now().Add(time.Hour).UTC().Format(time.RFC3339) + `"}`))
	case p == "/installation/repositories":
		_, _ = fmt.Fprintf(w, `{"repositories":[%s]}`, repoJSON)
	case p == fmt.Sprintf("/repositories/%d", f.repoID):
		if f.hidden && r.Header.Get("Authorization") != "" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(repoJSON))
	case strings.HasSuffix(p, "/languages"):
		_, _ = w.Write([]byte(`{"Go":60000,"TypeScript":38000,"Shell":2000}`))
	case strings.HasSuffix(p, "/commits"):
		if r.URL.Query().Get("since") == "" {
			_, _ = w.Write([]byte(`[{"commit":{"committer":{"date":"2026-11-20T08:00:00Z"}}}]`))
			return
		}
		w.Header().Set("Link", `<http://x/commits?per_page=1&page=88>; rel="last"`)
		_, _ = w.Write([]byte(`[{}]`))
	case strings.HasSuffix(p, "/contributors"):
		if f.tooLarge {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"The history or contributor list is too large to list contributors for this repository via the API.","status":"403"}`))
			return
		}
		_, _ = w.Write([]byte(`[{},{},{}]`))
	case strings.HasSuffix(p, "/.github/workflows"):
		_, _ = w.Write([]byte(`[{"name":"ci.yml"}]`))
	case strings.Contains(p, "/collaborators/"):
		who := p[strings.LastIndex(strings.TrimSuffix(p, "/permission"), "/")+1 : len(p)-len("/permission")]
		perm := "read"
		if f.admins[who] {
			perm = "admin"
		}
		_, _ = fmt.Fprintf(w, `{"permission":"%s"}`, perm)
	default:
		http.NotFound(w, r)
	}
}

func testGitHubService(t *testing.T, f *fakeGitHub, secret string) (*GitHubService, *DealService) {
	t.Helper()
	pool := newTestPool(t)
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pemKey := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
	deals := NewDealService(pool)
	svc := NewGitHubService(pool, deals, mapSettings{
		"GITHUB_APP_ID": "1", "GITHUB_APP_SLUG": "productexit-test", "GITHUB_APP_PRIVATE_KEY": pemKey,
		"GITHUB_CLIENT_ID": "cid", "GITHUB_CLIENT_SECRET": "csecret", "GITHUB_WEBHOOK_SECRET": secret,
		"GITHUB_API_BASE": srv.URL, "GITHUB_WEB_BASE": srv.URL,
	}, GitHubOptions{Secret: "test-secret", Origin: "https://example.test"})
	return svc, deals
}

func githubTestIDs() (installID, repoID, userID int64) {
	base := time.Now().UnixNano() / 1000
	return base, base + 1, base + 2
}

func TestGitHubLinkSyncAndTransfer(t *testing.T) {
	ctx := context.Background()
	inst, repo, ghUser := githubTestIDs()
	f := &fakeGitHub{installID: inst, repoID: repo, owner: "seller-co", login: "buyer-gh", userID: ghUser, admins: map[string]bool{}}
	svc, deals := testGitHubService(t, f, "whsec")
	pool := svc.pool

	seller, buyer, stranger := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer"), newUser(t, pool, "Stranger")
	cleanupUsers(t, pool, seller, buyer, stranger)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM github_installations WHERE id = $1`, inst)
		_, _ = pool.Exec(ctx, `DELETE FROM github_identities WHERE user_id = ANY($1)`, []uuid.UUID{seller, buyer, stranger})
	})
	dealID := dealAwaitingFunding(t, pool, seller, buyer, 4_500_000, "USD")
	exec(t, pool, `UPDATE deals SET status = 'handover_in_progress' WHERE id = $1`, dealID)
	productID, err := repos.DealProductID(ctx, pool, dealID)
	if err != nil {
		t.Fatal(err)
	}
	// A listing under offer can't be edited, so link while it is still published.
	exec(t, pool, `UPDATE listings SET status = 'published' WHERE product_id = $1`, productID)

	// Install: the state is signed for the seller and the installation must belong
	// to the GitHub user the code proves.
	u, err := svc.InstallURL(ctx, seller, productID)
	if err != nil || !strings.Contains(u, "/apps/productexit-test/installations/new?state=") {
		t.Fatalf("install url = %q, %v", u, err)
	}
	state := u[strings.Index(u, "state=")+len("state="):]
	if _, err := svc.InstallURL(ctx, stranger, productID); err == nil {
		t.Fatal("a stranger got an install URL for someone else's product")
	}
	if _, err := svc.Callback(ctx, stranger, "code", state, inst); err == nil {
		t.Fatal("state for another user accepted")
	}
	if _, err := svc.Callback(ctx, seller, "code", state+"x", inst); err == nil {
		t.Fatal("tampered state accepted")
	}
	if _, err := svc.Callback(ctx, seller, "code", state, inst+999); err == nil {
		t.Fatal("an installation GitHub doesn't list for the user was accepted")
	}
	res, err := svc.Callback(ctx, seller, "code", state, inst)
	if err != nil || res.Purpose != "install" || res.ProductID == nil || *res.ProductID != productID {
		t.Fatalf("callback = %+v, %v", res, err)
	}

	// Link and sync.
	if _, err := svc.LinkRepo(ctx, stranger, productID, inst, repo); err == nil {
		t.Fatal("a stranger linked a repository")
	}
	st, err := svc.LinkRepo(ctx, seller, productID, inst, repo)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Repos) != 1 || st.Repos[0].Commits90d == nil || *st.Repos[0].Commits90d != 88 || st.Repos[0].SyncedAt == nil {
		t.Fatalf("repos = %+v", st.Repos)
	}
	if got := st.SuggestedTechStack; len(got) != 2 || got[0] != "Go" || got[1] != "TypeScript" {
		t.Fatalf("suggested stack = %v", got)
	}
	// One repository belongs to one product.
	other, err := NewStudioService(pool).CreateProduct(ctx, seller, CreateProductInput{
		Name: "Second", Category: "developer_tools", BillingModel: "subscription", Stage: "building"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.LinkRepo(ctx, seller, other.ID, inst, repo)
	wantCode(t, err, "CONFLICT")

	code, err := repos.ListingCode(ctx, pool, productID, time.Now())
	if err != nil || code == nil {
		t.Fatalf("code card = %v, %v", code, err)
	}
	if !code.Verified || code.Commits90d != 88 || code.Contributors != 3 || !code.CIConfigured || code.ApproxLines != 2500 ||
		code.OpenIssues != 4 || code.RepoAgeMonths < 20 || len(code.Languages) != 3 || code.Languages[0].Name != "Go" {
		t.Fatalf("code card = %+v", code)
	}
	if len(code.RepoNames) != 0 {
		t.Fatalf("repo name shown without consent: %v", code.RepoNames)
	}
	if _, err := svc.SetShowName(ctx, seller, productID, repo, true); err != nil {
		t.Fatal(err)
	}
	if code, _ = repos.ListingCode(ctx, pool, productID, time.Now()); len(code.RepoNames) != 1 {
		t.Fatalf("repo names = %v", code.RepoNames)
	}
	// The existing tech section reads the same data, and NDA masking drops the card.
	var commitCount *int
	if err := pool.QueryRow(ctx, `SELECT commit_count FROM product_sources WHERE product_id = $1 AND kind = 'github'`, productID).Scan(&commitCount); err != nil || commitCount == nil || *commitCount != 88 {
		t.Fatalf("github source commit_count = %v, %v", commitCount, err)
	}
	var nLangs int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM product_languages WHERE product_id = $1`, productID).Scan(&nLangs); err != nil || nLangs != 3 {
		t.Fatalf("product_languages = %d, %v", nLangs, err)
	}

	// The daily syncer picks up stale rows.
	exec(t, pool, `UPDATE product_repos SET stats_synced_at = now() - interval '2 days' WHERE repo_id = $1`, repo)
	svc.SyncDue(ctx)
	if row, _ := repos.ProductRepo(ctx, pool, productID, repo); row.SyncedAt == nil || time.Since(*row.SyncedAt) > time.Minute {
		t.Fatalf("stale repo was not re-synced: %+v", row.SyncedAt)
	}

	// Handover: the buyer must link GitHub, and the repo must be theirs.
	exec(t, pool, `UPDATE listings SET status = 'under_offer' WHERE product_id = $1`, productID)
	var itemID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM handover_items WHERE deal_id = $1`, dealID).Scan(&itemID); err != nil {
		t.Fatal(err)
	}
	_, err = svc.CheckTransfer(ctx, seller, dealID, itemID)
	wantCode(t, err, "FORBIDDEN")
	_, err = svc.CheckTransfer(ctx, stranger, dealID, itemID)
	wantCode(t, err, "NOT_FOUND")
	_, err = svc.CheckTransfer(ctx, buyer, dealID, itemID)
	wantCode(t, err, "GITHUB_NOT_LINKED")

	linkURL, err := svc.LinkURL(buyer)
	if err != nil || !strings.Contains(linkURL, "/login/oauth/authorize?") {
		t.Fatalf("link url = %q, %v", linkURL, err)
	}
	linkState := ""
	for _, kv := range strings.Split(linkURL[strings.Index(linkURL, "?")+1:], "&") {
		if v, ok := strings.CutPrefix(kv, "state="); ok {
			linkState = v
		}
	}
	linkState = unescape(t, linkState)
	if _, err := svc.Callback(ctx, buyer, "code", linkState, 0); err != nil {
		t.Fatal(err)
	}
	if id, _ := svc.Identity(ctx, buyer); id == nil || id.Login != "buyer-gh" {
		t.Fatalf("identity = %+v", id)
	}

	_, err = svc.CheckTransfer(ctx, buyer, dealID, itemID)
	wantCode(t, err, "CONFLICT") // still owned by the seller
	f.mu.Lock()
	f.owner = "buyer-gh"
	f.mu.Unlock()
	d, err := svc.CheckTransfer(ctx, buyer, dealID, itemID)
	if err != nil {
		t.Fatal(err)
	}
	if d.Items[0].ConfirmedAt == nil || d.Items[0].SentAt == nil || d.Status != models.DealInspection {
		t.Fatalf("item not auto-confirmed: status %s, item %+v", d.Status, d.Items[0])
	}
	var events int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM deal_events WHERE deal_id = $1 AND kind = 'repo_transfer_verified'`, dealID).Scan(&events); err != nil || events != 1 {
		t.Fatalf("repo_transfer_verified events = %d, %v", events, err)
	}
	if rows, _ := repos.ProductRepos(ctx, pool, productID); len(rows) != 0 {
		t.Fatalf("repo still linked after transfer: %d", len(rows))
	}
	f.mu.Lock()
	gone := len(f.uninstalled)
	f.mu.Unlock()
	if gone != 1 {
		t.Fatalf("seller installation uninstalled %d times, want 1", gone)
	}
	_ = deals
}

func unescape(t *testing.T, s string) string {
	t.Helper()
	out := strings.NewReplacer("%2E", ".", "%2e", ".").Replace(s)
	return out
}

func TestGitHubTransferByAdminAndLostAccess(t *testing.T) {
	ctx := context.Background()
	inst, repo, ghUser := githubTestIDs()
	f := &fakeGitHub{installID: inst, repoID: repo, owner: "seller-co", login: "buyer-gh", userID: ghUser, admins: map[string]bool{}}
	svc, _ := testGitHubService(t, f, "whsec")
	pool := svc.pool
	seller, buyer := newUser(t, pool, "Seller"), newUser(t, pool, "Buyer")
	cleanupUsers(t, pool, seller, buyer)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM github_installations WHERE id = $1`, inst)
		_, _ = pool.Exec(ctx, `DELETE FROM github_identities WHERE user_id = $1`, buyer)
	})
	dealID := dealAwaitingFunding(t, pool, seller, buyer, 4_500_000, "USD")
	exec(t, pool, `UPDATE deals SET status = 'handover_in_progress' WHERE id = $1`, dealID)
	productID, _ := repos.DealProductID(ctx, pool, dealID)
	exec(t, pool, `INSERT INTO github_installations (id, user_id, account_login) VALUES ($1, $2, 'seller-co')`, inst, seller)
	if err := repos.LinkProductRepo(ctx, pool, productID, inst, repo, "seller-co/app", true); err != nil {
		t.Fatal(err)
	}
	if err := repos.SaveGitHubIdentity(ctx, pool, buyer, ghUser, "buyer-gh"); err != nil {
		t.Fatal(err)
	}
	var itemID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM handover_items WHERE deal_id = $1`, dealID).Scan(&itemID); err != nil {
		t.Fatal(err)
	}

	// Webhooks need a valid signature.
	body := []byte(fmt.Sprintf(`{"action":"removed","installation":{"id":%d},"repositories_removed":[{"id":%d}]}`, inst, repo))
	if err := svc.HandleWebhook(ctx, body, "sha256=00", "installation_repositories"); err == nil {
		t.Fatal("bad signature accepted")
	}
	mac := hmac.New(sha256.New, []byte("whsec"))
	mac.Write(body)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if err := svc.HandleWebhook(ctx, body, sig, "installation_repositories"); err != nil {
		t.Fatal(err)
	}
	// A handover is waiting on the repository, so the link stays but is marked lost.
	row, err := repos.ProductRepo(ctx, pool, productID, repo)
	if err != nil || row.LostAccessAt == nil {
		t.Fatalf("row = %+v, %v", row, err)
	}

	// The installation can't see the repo and it isn't the buyer's yet.
	f.mu.Lock()
	f.hidden = true
	f.mu.Unlock()
	_, err = svc.CheckTransfer(ctx, buyer, dealID, itemID)
	wantCode(t, err, "CONFLICT")
	// Moved to the buyer: visible from outside as theirs.
	f.mu.Lock()
	f.owner = "BUYER-gh"
	f.mu.Unlock()
	if _, err := svc.CheckTransfer(ctx, buyer, dealID, itemID); err != nil {
		t.Fatal(err)
	}

	// With no handover waiting, removing a repository unlinks it.
	exec(t, pool, `INSERT INTO github_installations (id, user_id, account_login) VALUES ($1, $2, 'seller-co') ON CONFLICT DO NOTHING`, inst, seller)
	if err := repos.LinkProductRepo(ctx, pool, productID, inst, repo, "x/y", true); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `UPDATE deals SET status = 'completed' WHERE id = $1`, dealID)
	if err := svc.HandleWebhook(ctx, body, sig, "installation_repositories"); err != nil {
		t.Fatal(err)
	}
	if rows, _ := repos.ProductRepos(ctx, pool, productID); len(rows) != 0 {
		t.Fatalf("rows after removal = %d", len(rows))
	}

	// An admin on a repo that is still owned by someone else also counts.
	f.mu.Lock()
	f.hidden, f.owner = false, "someone-else"
	f.admins["buyer-gh"] = true
	f.mu.Unlock()
	row2 := repos.ProductRepoRow{RepoID: repo, InstallationID: inst}
	if m, err := svc.repoBelongsTo(ctx, svc.gh(), row2, "buyer-gh"); err != nil || m != "admin" {
		t.Fatalf("admin access = %q, %v", m, err)
	}
	if m, _ := svc.repoBelongsTo(ctx, svc.gh(), row2, "nobody"); m != "" {
		t.Fatalf("stranger access = %q", m)
	}
}

func TestGitHubUnconfigured(t *testing.T) {
	svc := NewGitHubService(nil, nil, mapSettings{}, GitHubOptions{})
	if svc.Configured() {
		t.Fatal("configured without credentials")
	}
	_, err := svc.InstallURL(context.Background(), uuid.New(), uuid.New())
	wantCode(t, err, "UNAVAILABLE")
	err = svc.HandleWebhook(context.Background(), []byte(`{}`), "", "ping")
	wantCode(t, err, "UNAUTHORIZED")
}
