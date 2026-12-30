package repos

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ---- sale types and disclosure ----------------------------------------------

// SetSaleTypes stores the sale types a listing accepts.
func SetSaleTypes(ctx context.Context, db DBTX, listingID uuid.UUID, types []string) error {
	_, err := db.Exec(ctx, `UPDATE listings SET sale_types_accepted = $2, updated_at = now() WHERE id = $1`, listingID, types)
	return err
}

// UpsertDisclosure stores the seller's jurisdiction and liabilities statement.
func UpsertDisclosure(ctx context.Context, db DBTX, dealID, by uuid.UUID, jurisdiction string) error {
	_, err := db.Exec(ctx, `
		INSERT INTO deal_disclosures (deal_id, jurisdiction, no_undisclosed_liabilities, confirmed_by)
		VALUES ($1, $2, true, $3)
		ON CONFLICT (deal_id) DO UPDATE SET jurisdiction = EXCLUDED.jurisdiction,
		    no_undisclosed_liabilities = true, confirmed_by = EXCLUDED.confirmed_by, confirmed_at = now()`,
		dealID, jurisdiction, by)
	return err
}

// GetDisclosure returns the disclosure, if one was made.
func GetDisclosure(ctx context.Context, db DBTX, dealID uuid.UUID) (jurisdiction string, confirmedAt time.Time, found bool, err error) {
	err = db.QueryRow(ctx, `SELECT jurisdiction, confirmed_at FROM deal_disclosures WHERE deal_id = $1`, dealID).
		Scan(&jurisdiction, &confirmedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", time.Time{}, false, nil
	}
	return jurisdiction, confirmedAt, err == nil, err
}

// ---- seller note --------------------------------------------------------------

// SellerNoteRow is a proposed or accepted seller note.
type SellerNoteRow struct {
	PrincipalCents  int64
	RateBps         int
	TermMonths      int
	Frequency       string
	Status          string
	AcceptedName    string
	AcceptedAt      *time.Time
	BuyerSignedName string
	BuyerSignedAt   *time.Time
}

// ProposeSellerNote stores the buyer's proposal. It returns false when an
// accepted note already exists, since that can't be changed.
func ProposeSellerNote(ctx context.Context, db DBTX, dealID, proposedBy uuid.UUID, n SellerNoteRow) (bool, error) {
	tag, err := db.Exec(ctx, `
		INSERT INTO seller_notes (deal_id, principal_cents, rate_bps, term_months, frequency, status, proposed_by)
		VALUES ($1, $2, $3, $4, $5, 'proposed', $6)
		ON CONFLICT (deal_id) DO UPDATE SET principal_cents = EXCLUDED.principal_cents, rate_bps = EXCLUDED.rate_bps,
		    term_months = EXCLUDED.term_months, frequency = EXCLUDED.frequency, status = 'proposed',
		    proposed_by = EXCLUDED.proposed_by, accepted_by = NULL, accepted_name = '', accepted_at = NULL, created_at = now()
		  WHERE seller_notes.status = 'proposed'`,
		dealID, n.PrincipalCents, n.RateBps, n.TermMonths, n.Frequency, proposedBy)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// GetSellerNote returns the note for a deal.
func GetSellerNote(ctx context.Context, db DBTX, dealID uuid.UUID) (SellerNoteRow, bool, error) {
	var n SellerNoteRow
	err := db.QueryRow(ctx, `SELECT principal_cents, rate_bps, term_months, frequency, status, accepted_name, accepted_at,
		buyer_signed_name, buyer_signed_at
		FROM seller_notes WHERE deal_id = $1`, dealID).
		Scan(&n.PrincipalCents, &n.RateBps, &n.TermMonths, &n.Frequency, &n.Status, &n.AcceptedName, &n.AcceptedAt,
			&n.BuyerSignedName, &n.BuyerSignedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return SellerNoteRow{}, false, nil
	}
	return n, err == nil, err
}

// AcceptSellerNote marks the proposal accepted by the seller and moves the
// upfront part to escrow. It returns false when there is no proposal to accept.
func AcceptSellerNote(ctx context.Context, db DBTX, dealID, acceptedBy uuid.UUID, name string) (bool, error) {
	tag, err := db.Exec(ctx, `
		UPDATE seller_notes SET status = 'accepted', accepted_by = $2, accepted_name = $3, accepted_at = now()
		 WHERE deal_id = $1 AND status = 'proposed'`, dealID, acceptedBy, name)
	if err != nil || tag.RowsAffected() != 1 {
		return false, err
	}
	return true, nil
}

// CountersignSellerNote records the buyer's signature on an accepted note. It
// returns false when the note isn't accepted yet or is already countersigned.
func CountersignSellerNote(ctx context.Context, db DBTX, dealID uuid.UUID, name string) (bool, error) {
	tag, err := db.Exec(ctx, `
		UPDATE seller_notes SET buyer_signed_name = $2, buyer_signed_at = now()
		 WHERE deal_id = $1 AND status = 'accepted' AND buyer_signed_at IS NULL`, dealID, name)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// SetUpfront sets the part of the price paid through escrow and marks the deal as a seller-note deal.
func SetUpfront(ctx context.Context, db DBTX, dealID uuid.UUID, upfrontCents int64) error {
	_, err := db.Exec(ctx,
		`UPDATE deals SET upfront_cents = $2, payment_structure = 'seller_note', updated_at = now() WHERE id = $1`,
		dealID, upfrontCents)
	return err
}

// InstallmentRow is one scheduled payment.
type InstallmentRow struct {
	ID                uuid.UUID
	DealID            uuid.UUID
	Seq               int
	DueOn             time.Time
	PrincipalCents    int64
	InterestCents     int64
	BuyerConfirmedAt  *time.Time
	SellerConfirmedAt *time.Time
	PaidAt            *time.Time
	RemindedAt        *time.Time
}

// InsertInstallments writes the schedule.
func InsertInstallments(ctx context.Context, db DBTX, dealID uuid.UUID, rows []InstallmentRow) error {
	for _, r := range rows {
		if _, err := db.Exec(ctx, `
			INSERT INTO deal_installments (deal_id, seq, due_on, principal_cents, interest_cents)
			VALUES ($1, $2, $3, $4, $5)`, dealID, r.Seq, r.DueOn, r.PrincipalCents, r.InterestCents); err != nil {
			return err
		}
	}
	return nil
}

const installmentCols = `id, deal_id, seq, due_on, principal_cents, interest_cents, buyer_confirmed_at, seller_confirmed_at, paid_at, reminded_at`

func scanInstallment(row interface{ Scan(...any) error }) (InstallmentRow, error) {
	var r InstallmentRow
	err := row.Scan(&r.ID, &r.DealID, &r.Seq, &r.DueOn, &r.PrincipalCents, &r.InterestCents,
		&r.BuyerConfirmedAt, &r.SellerConfirmedAt, &r.PaidAt, &r.RemindedAt)
	return r, err
}

// ListInstallments returns a deal's schedule in order.
func ListInstallments(ctx context.Context, db DBTX, dealID uuid.UUID) ([]InstallmentRow, error) {
	rows, err := db.Query(ctx, `SELECT `+installmentCols+` FROM deal_installments WHERE deal_id = $1 ORDER BY seq`, dealID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []InstallmentRow
	for rows.Next() {
		r, err := scanInstallment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ConfirmInstallment records one party's confirmation. Both confirmations make it paid.
func ConfirmInstallment(ctx context.Context, db DBTX, id, dealID uuid.UUID, asBuyer bool) (bool, error) {
	col := "seller_confirmed_at"
	if asBuyer {
		col = "buyer_confirmed_at"
	}
	tag, err := db.Exec(ctx, `UPDATE deal_installments SET `+col+` = COALESCE(`+col+`, now()) WHERE id = $1 AND deal_id = $2`, id, dealID)
	if err != nil || tag.RowsAffected() != 1 {
		return false, err
	}
	_, err = db.Exec(ctx, `UPDATE deal_installments SET paid_at = COALESCE(paid_at, now())
		WHERE id = $1 AND buyer_confirmed_at IS NOT NULL AND seller_confirmed_at IS NOT NULL`, id)
	return true, err
}

// DueInstallmentReminders lists unpaid payments due on or before a date that
// haven't been reminded, on completed deals only: nothing is owed before the
// sale closes or after it falls through. The caller marks each one reminded.
func DueInstallmentReminders(ctx context.Context, db DBTX, onOrBefore time.Time) ([]InstallmentRow, error) {
	rows, err := db.Query(ctx, `SELECT `+installmentCols+` FROM deal_installments
		WHERE paid_at IS NULL AND reminded_at IS NULL AND due_on <= $1
		  AND EXISTS (SELECT 1 FROM deals d WHERE d.id = deal_id AND d.status = 'completed')
		ORDER BY due_on LIMIT 200`, onOrBefore)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []InstallmentRow
	for rows.Next() {
		r, err := scanInstallment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// MarkInstallmentReminded stamps a reminder as sent. False if another instance did it first.
func MarkInstallmentReminded(ctx context.Context, db DBTX, id uuid.UUID) (bool, error) {
	tag, err := db.Exec(ctx, `UPDATE deal_installments SET reminded_at = now() WHERE id = $1 AND reminded_at IS NULL`, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// ---- earnout --------------------------------------------------------------------

// EarnoutRow is a proposed or accepted earnout.
type EarnoutRow struct {
	Kind           string
	PercentBps     *int
	TargetMRRCents *int64
	AmountCents    *int64
	Months         int
	IntervalMonths int
	Status         string
	AcceptedName   string
	AcceptedAt     *time.Time
}

// ProposeEarnout stores the buyer's proposal. False when an accepted earnout exists.
func ProposeEarnout(ctx context.Context, db DBTX, dealID, proposedBy uuid.UUID, e EarnoutRow) (bool, error) {
	tag, err := db.Exec(ctx, `
		INSERT INTO earnouts (deal_id, kind, percent_bps, target_mrr_cents, amount_cents, months, interval_months, status, proposed_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 'proposed', $8)
		ON CONFLICT (deal_id) DO UPDATE SET kind = EXCLUDED.kind, percent_bps = EXCLUDED.percent_bps,
		    target_mrr_cents = EXCLUDED.target_mrr_cents, amount_cents = EXCLUDED.amount_cents,
		    months = EXCLUDED.months, interval_months = EXCLUDED.interval_months, status = 'proposed',
		    proposed_by = EXCLUDED.proposed_by, accepted_name = '', accepted_at = NULL, created_at = now()
		  WHERE earnouts.status = 'proposed'`,
		dealID, e.Kind, e.PercentBps, e.TargetMRRCents, e.AmountCents, e.Months, e.IntervalMonths, proposedBy)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// GetEarnout returns the deal's earnout, if one was proposed.
func GetEarnout(ctx context.Context, db DBTX, dealID uuid.UUID) (EarnoutRow, bool, error) {
	var e EarnoutRow
	err := db.QueryRow(ctx, `SELECT kind, percent_bps, target_mrr_cents, amount_cents, months, interval_months, status, accepted_name, accepted_at
		FROM earnouts WHERE deal_id = $1`, dealID).
		Scan(&e.Kind, &e.PercentBps, &e.TargetMRRCents, &e.AmountCents, &e.Months, &e.IntervalMonths, &e.Status, &e.AcceptedName, &e.AcceptedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return EarnoutRow{}, false, nil
	}
	return e, err == nil, err
}

// AcceptEarnout marks the seller's acceptance. False when there is no proposal.
func AcceptEarnout(ctx context.Context, db DBTX, dealID uuid.UUID, name string) (bool, error) {
	tag, err := db.Exec(ctx, `UPDATE earnouts SET status = 'accepted', accepted_name = $2, accepted_at = now()
		WHERE deal_id = $1 AND status = 'proposed'`, dealID, name)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// CreateEarnoutSchedule makes the measurement dates from the completion date.
// It runs when a deal completes, so measurements start at close.
func CreateEarnoutSchedule(ctx context.Context, db DBTX, dealID uuid.UUID, completed time.Time) error {
	_, err := db.Exec(ctx, `
		INSERT INTO earnout_measurements (deal_id, seq, measure_on)
		SELECT e.deal_id, g, ($2::date + make_interval(months => g * e.interval_months))::date
		  FROM earnouts e, generate_series(1, e.months / e.interval_months) g
		 WHERE e.deal_id = $1 AND e.status = 'accepted'
		ON CONFLICT (deal_id, seq) DO NOTHING`, dealID, completed)
	return err
}

// MeasurementRow is one earnout measurement date.
type MeasurementRow struct {
	ID                   uuid.UUID
	DealID               uuid.UUID
	Seq                  int
	MeasureOn            time.Time
	Status               string
	MRRCents             *int64
	TrailingRevenueCents *int64
	Achieved             *bool
	PaymentCents         *int64
	BuyerConfirmedAt     *time.Time
	SellerConfirmedAt    *time.Time
	PaidAt               *time.Time
}

const measurementCols = `id, deal_id, seq, measure_on, status, mrr_cents, trailing_revenue_cents, achieved, payment_cents,
	buyer_confirmed_at, seller_confirmed_at, paid_at`

func scanMeasurement(row interface{ Scan(...any) error }) (MeasurementRow, error) {
	var m MeasurementRow
	err := row.Scan(&m.ID, &m.DealID, &m.Seq, &m.MeasureOn, &m.Status, &m.MRRCents, &m.TrailingRevenueCents, &m.Achieved,
		&m.PaymentCents, &m.BuyerConfirmedAt, &m.SellerConfirmedAt, &m.PaidAt)
	return m, err
}

// ListMeasurements returns a deal's earnout measurements in order.
func ListMeasurements(ctx context.Context, db DBTX, dealID uuid.UUID) ([]MeasurementRow, error) {
	rows, err := db.Query(ctx, `SELECT `+measurementCols+` FROM earnout_measurements WHERE deal_id = $1 ORDER BY seq`, dealID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MeasurementRow
	for rows.Next() {
		m, err := scanMeasurement(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// DueMeasurements lists measurements whose date has come and that haven't been measured.
func DueMeasurements(ctx context.Context, db DBTX, onOrBefore time.Time) ([]MeasurementRow, error) {
	rows, err := db.Query(ctx, `SELECT `+measurementCols+` FROM earnout_measurements
		WHERE status = 'due' AND measure_on <= $1 ORDER BY measure_on LIMIT 100`, onOrBefore)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MeasurementRow
	for rows.Next() {
		m, err := scanMeasurement(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SetMeasurementResult stores what a measurement found. Guarded so one
// measurement is recorded once even when two instances run the job.
func SetMeasurementResult(ctx context.Context, db DBTX, id uuid.UUID, mrr, trailing int64, achieved bool, payment int64) (bool, error) {
	tag, err := db.Exec(ctx, `
		UPDATE earnout_measurements SET status = 'measured', mrr_cents = $2, trailing_revenue_cents = $3,
		       achieved = $4, payment_cents = $5, measured_at = now()
		 WHERE id = $1 AND status = 'due'`, id, mrr, trailing, achieved, payment)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// ConfirmMeasurement records one party's confirmation of the payment. Both make it paid.
func ConfirmMeasurement(ctx context.Context, db DBTX, id, dealID uuid.UUID, asBuyer bool) (bool, error) {
	col := "seller_confirmed_at"
	if asBuyer {
		col = "buyer_confirmed_at"
	}
	tag, err := db.Exec(ctx, `
		UPDATE earnout_measurements SET `+col+` = COALESCE(`+col+`, now())
		 WHERE id = $1 AND deal_id = $2 AND status = 'measured'`, id, dealID)
	if err != nil || tag.RowsAffected() != 1 {
		return false, err
	}
	_, err = db.Exec(ctx, `
		UPDATE earnout_measurements SET paid_at = COALESCE(paid_at, now())
		 WHERE id = $1 AND buyer_confirmed_at IS NOT NULL AND seller_confirmed_at IS NOT NULL`, id)
	return true, err
}

// ---- transition plan and support sessions -----------------------------------

// TransitionPlanRow is the seller's proposed support.
type TransitionPlanRow struct {
	HoursPerWeek  float64
	DurationWeeks int
	Channels      []string
	Tasks         []string
}

// SaveTransitionPlan stores or replaces the plan.
func SaveTransitionPlan(ctx context.Context, db DBTX, dealID, by uuid.UUID, p TransitionPlanRow) error {
	_, err := db.Exec(ctx, `
		INSERT INTO transition_plans (deal_id, hours_per_week, duration_weeks, channels, tasks, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (deal_id) DO UPDATE SET hours_per_week = EXCLUDED.hours_per_week, duration_weeks = EXCLUDED.duration_weeks,
		    channels = EXCLUDED.channels, tasks = EXCLUDED.tasks, updated_by = EXCLUDED.updated_by, updated_at = now()`,
		dealID, p.HoursPerWeek, p.DurationWeeks, p.Channels, p.Tasks, by)
	return err
}

// GetTransitionPlan returns the plan, if one was saved.
func GetTransitionPlan(ctx context.Context, db DBTX, dealID uuid.UUID) (TransitionPlanRow, bool, error) {
	var p TransitionPlanRow
	err := db.QueryRow(ctx, `SELECT hours_per_week::float8, duration_weeks, channels, tasks FROM transition_plans WHERE deal_id = $1`, dealID).
		Scan(&p.HoursPerWeek, &p.DurationWeeks, &p.Channels, &p.Tasks)
	if errors.Is(err, pgx.ErrNoRows) {
		return TransitionPlanRow{}, false, nil
	}
	return p, err == nil, err
}

// SupportSessionRow is one logged session.
type SupportSessionRow struct {
	ID               uuid.UUID
	Hours            float64
	SessionOn        time.Time
	Notes            string
	BuyerConfirmedAt *time.Time
}

// InsertSupportSession logs a session the seller provided.
func InsertSupportSession(ctx context.Context, db DBTX, dealID, by uuid.UUID, hours float64, on time.Time, notes string) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `INSERT INTO support_sessions (deal_id, logged_by, hours, session_on, notes)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`, dealID, by, hours, on, notes).Scan(&id)
	return id, err
}

// ListSupportSessions returns the deal's sessions, oldest first.
func ListSupportSessions(ctx context.Context, db DBTX, dealID uuid.UUID) ([]SupportSessionRow, error) {
	rows, err := db.Query(ctx, `SELECT id, hours::float8, session_on, notes, buyer_confirmed_at FROM support_sessions
		WHERE deal_id = $1 ORDER BY session_on, created_at`, dealID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SupportSessionRow
	for rows.Next() {
		var s SupportSessionRow
		if err := rows.Scan(&s.ID, &s.Hours, &s.SessionOn, &s.Notes, &s.BuyerConfirmedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// ConfirmSupportSession is the buyer confirming a session happened.
func ConfirmSupportSession(ctx context.Context, db DBTX, id, dealID uuid.UUID) (bool, error) {
	tag, err := db.Exec(ctx, `UPDATE support_sessions SET buyer_confirmed_at = COALESCE(buyer_confirmed_at, now())
		WHERE id = $1 AND deal_id = $2`, id, dealID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// FeeReceivableCents is the part of a deal's success fee invoiced to the seller
// after closing, 0 for none. Only seller notes agreed before Escrow.com
// collected the whole fee have one.
func FeeReceivableCents(ctx context.Context, db DBTX, dealID uuid.UUID) (int64, error) {
	var cents int64
	err := db.QueryRow(ctx, `SELECT COALESCE(sum(amount_cents), 0)::bigint FROM deal_fee_receivables WHERE deal_id = $1`, dealID).Scan(&cents)
	return cents, err
}

// FeeReceivableRow is a fee on a seller note that is still to be invoiced.
type FeeReceivableRow struct {
	DealID      uuid.UUID
	SellerID    uuid.UUID
	AmountCents int64
	Currency    string
}

// DueFeeReceivables returns fees still to invoice on deals that have completed.
func DueFeeReceivables(ctx context.Context, db DBTX, limit int) ([]FeeReceivableRow, error) {
	rows, err := db.Query(ctx, `
		SELECT r.deal_id, r.seller_id, r.amount_cents, r.currency
		  FROM deal_fee_receivables r JOIN deals d ON d.id = r.deal_id
		 WHERE r.status = 'due' AND r.amount_cents > 0 AND d.status = 'completed'
		 ORDER BY d.completed_at NULLS LAST
		 LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FeeReceivableRow
	for rows.Next() {
		var f FeeReceivableRow
		if err := rows.Scan(&f.DealID, &f.SellerID, &f.AmountCents, &f.Currency); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// MarkFeeBilled records the Stripe invoice that carries a deal's fee.
func MarkFeeBilled(ctx context.Context, db DBTX, dealID uuid.UUID, invoiceID string) (bool, error) {
	tag, err := db.Exec(ctx, `UPDATE deal_fee_receivables
		SET status = 'billed', stripe_invoice_id = $2, billed_at = now()
		WHERE deal_id = $1 AND status = 'due'`, dealID, invoiceID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// MarkFeePaidByInvoice marks a fee paid when its Stripe invoice is paid. It
// matches nothing for other invoices, so it is safe to call for every one. It
// returns the fee, or 0 when nothing changed.
func MarkFeePaidByInvoice(ctx context.Context, db DBTX, invoiceID string) (cents int64, currency string, err error) {
	err = db.QueryRow(ctx, `UPDATE deal_fee_receivables
		SET status = 'paid', paid_at = now()
		WHERE stripe_invoice_id = $1 AND status = 'billed'
		RETURNING amount_cents, currency`, invoiceID).Scan(&cents, &currency)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", nil
	}
	return cents, currency, err
}

// DealLegalContext is what the generated Legal documents need.
type DealLegalContext struct {
	ProductID  uuid.UUID
	SellerID   uuid.UUID
	Reference  string
	SellerName string
	BuyerName  string
	Currency   string
	PriceCents int64
}

// DealLegalFor loads the names and price for a deal's documents.
func DealLegalFor(ctx context.Context, db DBTX, dealID uuid.UUID) (DealLegalContext, error) {
	var c DealLegalContext
	var number int64
	err := db.QueryRow(ctx, `
		SELECT l.product_id, d.seller_id, d.number, s.display_name, b.display_name, d.currency, d.amount_cents
		  FROM deals d JOIN listings l ON l.id = d.listing_id
		  JOIN users s ON s.id = d.seller_id JOIN users b ON b.id = d.buyer_id
		 WHERE d.id = $1`, dealID).
		Scan(&c.ProductID, &c.SellerID, &number, &c.SellerName, &c.BuyerName, &c.Currency, &c.PriceCents)
	c.Reference = DealReference(number)
	c.Currency = strings.TrimSpace(c.Currency)
	return c, translate(err)
}
