package repos

import (
	"context"
	"time"
)

// IndexNowURL is an address as it was last announced.
type IndexNowURL struct {
	Version     string
	SubmittedAt time.Time
}

// IndexNowURLs returns every announced address by URL.
func IndexNowURLs(ctx context.Context, db DBTX) (map[string]IndexNowURL, error) {
	rows, err := db.Query(ctx, `SELECT url, version, submitted_at FROM indexnow_urls`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]IndexNowURL{}
	for rows.Next() {
		var url string
		var u IndexNowURL
		if err := rows.Scan(&url, &u.Version, &u.SubmittedAt); err != nil {
			return nil, err
		}
		out[url] = u
	}
	return out, rows.Err()
}

// SaveIndexNowURLs records what was just announced: versions by URL, and the
// addresses that are gone.
func SaveIndexNowURLs(ctx context.Context, db DBTX, urls, versions, gone []string) error {
	_, err := db.Exec(ctx, `
		WITH dropped AS (DELETE FROM indexnow_urls WHERE url = ANY($3::text[]))
		INSERT INTO indexnow_urls (url, version)
		SELECT * FROM unnest($1::text[], $2::text[])
		ON CONFLICT (url) DO UPDATE SET version = EXCLUDED.version, submitted_at = now()`, urls, versions, gone)
	return err
}
