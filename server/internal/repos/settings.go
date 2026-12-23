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

// SetSettingIfMissing stores value under key unless the key already has one.
// It reports whether this call stored it.
func SetSettingIfMissing(ctx context.Context, db DBTX, key string, value any) (bool, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return false, err
	}
	tag, err := db.Exec(ctx, `INSERT INTO platform_settings (key, value) VALUES ($1, $2) ON CONFLICT (key) DO NOTHING`, key, raw)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// SetSetting stores a platform setting, replacing any earlier value.
func SetSetting(ctx context.Context, db DBTX, key string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `INSERT INTO platform_settings (key, value) VALUES ($1, $2)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, key, raw)
	return err
}
