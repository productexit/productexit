package repos

import (
	"context"
	"encoding/json"
)

// GetSetting decodes the platform_settings value for key into dst.
// Returns ErrNotFound if the key does not exist.
func GetSetting(ctx context.Context, db DBTX, key string, dst any) error {
	var raw []byte
	if err := db.QueryRow(ctx, `SELECT value FROM platform_settings WHERE key = $1`, key).Scan(&raw); err != nil {
		return translate(err)
	}
	return json.Unmarshal(raw, dst)
}
