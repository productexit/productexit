package repos

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// GetEmailDesign returns the stored design as JSON, or ErrNotFound when emails
// use the built-in one.
func GetEmailDesign(ctx context.Context, db DBTX) (design []byte, updatedAt time.Time, err error) {
	err = db.QueryRow(ctx, `SELECT design, updated_at FROM email_design`).Scan(&design, &updatedAt)
	return design, updatedAt, translate(err)
}

// SaveEmailDesign stores the design every email uses.
func SaveEmailDesign(ctx context.Context, db DBTX, actorID uuid.UUID, design []byte) error {
	_, err := db.Exec(ctx, `
		INSERT INTO email_design (design, updated_by) VALUES ($1, $2)
		ON CONFLICT (id) DO UPDATE SET design = $1, updated_by = $2, updated_at = now()`, design, actorID)
	return err
}

// DeleteEmailDesign goes back to the built-in design.
func DeleteEmailDesign(ctx context.Context, db DBTX) error {
	_, err := db.Exec(ctx, `DELETE FROM email_design`)
	return err
}
