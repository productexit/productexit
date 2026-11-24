package repos

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/valuation"
)

// InsertValuationLead stores a calculator lead with its inputs and result.
func InsertValuationLead(ctx context.Context, db DBTX, email string, in valuation.Inputs, res valuation.Result, consent bool) error {
	inJSON, err := json.Marshal(in)
	if err != nil {
		return err
	}
	resJSON, err := json.Marshal(res)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		INSERT INTO valuation_leads (email, inputs, result, consent_marketing) VALUES ($1, $2, $3, $4)`,
		email, inJSON, resJSON, consent)
	return err
}

// ValuationLeads pages through leads, newest first, with the total.
func ValuationLeads(ctx context.Context, db DBTX, limit, offset int) ([]models.ValuationLead, int, error) {
	var total int
	if err := db.QueryRow(ctx, `SELECT count(*)::int FROM valuation_leads`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := db.Query(ctx, `
		SELECT id, email, inputs, result, consent_marketing, created_at, converted_user_id
		FROM valuation_leads ORDER BY created_at DESC, id LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []models.ValuationLead{}
	for rows.Next() {
		var l models.ValuationLead
		var in, res json.RawMessage
		if err := rows.Scan(&l.ID, &l.Email, &in, &res, &l.ConsentMarketing, &l.CreatedAt, &l.ConvertedUserID); err != nil {
			return nil, 0, err
		}
		l.Inputs, l.Result = in, res
		out = append(out, l)
	}
	return out, total, rows.Err()
}

// LinkValuationLeads marks leads with this email as converted to the new user.
func LinkValuationLeads(ctx context.Context, db DBTX, userID uuid.UUID, email string) error {
	_, err := db.Exec(ctx, `
		UPDATE valuation_leads SET converted_user_id = $1 WHERE lower(email) = lower($2) AND converted_user_id IS NULL`,
		userID, email)
	return err
}

// ProductValuationFacts returns what the model needs besides metrics.
func ProductValuationFacts(ctx context.Context, db DBTX, productID uuid.UUID) (category string, ageMonths int, err error) {
	err = db.QueryRow(ctx, `
		SELECT category, (EXTRACT(YEAR FROM age(current_date, started_on)) * 12 + EXTRACT(MONTH FROM age(current_date, started_on)))::int
		FROM products WHERE id = $1`, productID).Scan(&category, &ageMonths)
	return category, ageMonths, translate(err)
}
