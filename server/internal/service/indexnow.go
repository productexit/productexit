package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/safego"
)

const (
	// indexNowKey proves we own the site: search engines fetch /<key>.txt, a
	// static file in clients/web/public. It is public, not a secret.
	indexNowKey = "f993d66edfd3ebd22413d81da32b39dd"
	// IndexNowEndpoint shares what it is told with every engine taking part.
	IndexNowEndpoint = "https://api.indexnow.org/indexnow"
	// indexNowMaxURLs is the protocol's limit for one request.
	indexNowMaxURLs = 10_000
	// indexNowAgain is the least time between two announcements of one address.
	indexNowAgain = time.Hour
	// indexNowRetry is how long to wait after a refusal.
	indexNowRetry = time.Hour
)

// IndexNowService tells search engines that support IndexNow (Bing, not Google)
// when an address in the sitemap appears, changes or goes. It works from the
// sitemap, so it announces only what is already public and indexable.
type IndexNowService struct {
	pool     *pgxpool.Pool
	logger   *slog.Logger
	seo      *SEOService
	endpoint string // empty turns announcements off
	client   *http.Client
	waitTo   time.Time // set after a refusal
}

// NewIndexNowService creates the service. Pass an endpoint only in production:
// anywhere else the addresses aren't ours to announce.
func NewIndexNowService(pool *pgxpool.Pool, logger *slog.Logger, seo *SEOService, endpoint string) *IndexNowService {
	return &IndexNowService{pool: pool, logger: logger, seo: seo, endpoint: endpoint, client: &http.Client{Timeout: 15 * time.Second}}
}

// RunAnnouncer announces changes until ctx ends. Two instances overlapping
// would only announce the same thing twice.
func (s *IndexNowService) RunAnnouncer(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	loop := metrics.NewLoop("indexnow_announcer", interval)
	for {
		loop.Run(ctx, func(ctx context.Context) {
			safego.Run(ctx, "indexnow announcer", func() {
				if err := s.tick(ctx, time.Now()); err != nil && ctx.Err() == nil {
					metrics.Fail(ctx, err)
					s.logger.ErrorContext(ctx, "indexnow announcer", "err", err)
				}
			})
		})
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *IndexNowService) tick(ctx context.Context, now time.Time) error {
	if s.endpoint == "" || now.Before(s.waitTo) {
		return nil
	}
	sent, err := repos.IndexNowURLs(ctx, s.pool)
	if err != nil {
		return err
	}
	current := map[string]bool{}
	var urls, versions, gone []string
	for _, name := range sitemapNames {
		entries, err := s.seo.sitemapURLs(ctx, name)
		if err != nil {
			return err // an incomplete list would look like removed pages
		}
		for _, e := range entries {
			if current[e.Loc] {
				continue
			}
			current[e.Loc] = true
			version := e.version
			if version == "" {
				version = e.LastMod
			}
			last, known := sent[e.Loc]
			if (known && (last.Version == version || now.Sub(last.SubmittedAt) < indexNowAgain)) || len(urls) == indexNowMaxURLs {
				continue
			}
			urls, versions = append(urls, e.Loc), append(versions, version)
		}
	}
	for loc := range sent {
		if !current[loc] && len(urls)+len(gone) < indexNowMaxURLs {
			gone = append(gone, loc)
		}
	}
	if len(urls)+len(gone) == 0 {
		return nil
	}
	if err := s.submit(ctx, append(append([]string{}, urls...), gone...)); err != nil {
		s.waitTo = now.Add(indexNowRetry)
		return err
	}
	s.logger.InfoContext(ctx, "announced to indexnow", "changed", len(urls), "gone", len(gone))
	return repos.SaveIndexNowURLs(ctx, s.pool, urls, versions, gone)
}

func (s *IndexNowService) submit(ctx context.Context, urls []string) error {
	origin, err := url.Parse(s.seo.opts.Origin)
	if err != nil {
		return err
	}
	body, err := json.Marshal(map[string]any{
		"host": origin.Host, "key": indexNowKey, "keyLocation": s.seo.opts.Origin + "/" + indexNowKey + ".txt", "urlList": urls,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	res, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	// 202 means accepted while the key is still being checked.
	if res.StatusCode == http.StatusOK || res.StatusCode == http.StatusAccepted {
		return nil
	}
	detail, _ := io.ReadAll(io.LimitReader(res.Body, 300))
	return fmt.Errorf("indexnow: status %d: %s", res.StatusCode, strings.TrimSpace(string(detail)))
}
