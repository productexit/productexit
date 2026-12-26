package repos

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// F-19: the revenue connector after a sale. The seller's sealed token is
// theirs and never passes to the buyer. Once the product changes hands the
// seller's links import only while an earnout measurement still needs them,
// and are then retired (disconnected automatically). The new owner connects
// their own account, which writes from the month of the transfer on.

// sellerHeldSQL is true for a product_sources row (alias a) that was linked
// before the product's last ownership transfer: the former owner's link.
func sellerHeldSQL(a string) string {
	return `EXISTS (SELECT 1 FROM products hp WHERE hp.id = ` + a + `.product_id
		AND hp.former_owner_id IS NOT NULL AND hp.ownership_transferred_at IS NOT NULL
		AND ` + a + `.connected_at < hp.ownership_transferred_at)`
}

// linkedAfterSaleSQL is true for a link the current owner made after buying.
func linkedAfterSaleSQL(a string) string {
	return `EXISTS (SELECT 1 FROM products hp WHERE hp.id = ` + a + `.product_id
		AND hp.former_owner_id IS NOT NULL AND hp.ownership_transferred_at IS NOT NULL
		AND ` + a + `.connected_at >= hp.ownership_transferred_at)`
}

// earnoutPendingSQL is true while an earnout on the sale to the current owner
// still has a measurement to take for the product.
func earnoutPendingSQL(productExpr string) string {
	return `EXISTS (SELECT 1 FROM earnout_measurements em
		JOIN deals ed ON ed.id = em.deal_id
		JOIN listings el ON el.id = ed.listing_id
		JOIN products ep ON ep.id = el.product_id
		WHERE el.product_id = ` + productExpr + ` AND em.status = 'due' AND ed.seller_id = ep.former_owner_id)`
}

// ownerConnectorSQL is true for a product_metrics row (alias m) written by a
// connector the current owner linked after buying the product. Those rows win
// over the seller's for the same month, earnouts included.
func ownerConnectorSQL(m string) string {
	return `EXISTS (SELECT 1 FROM product_sources os JOIN products op ON op.id = os.product_id
		WHERE os.product_id = ` + m + `.product_id AND os.kind = ` + m + `.source
		  AND op.former_owner_id IS NOT NULL AND op.ownership_transferred_at IS NOT NULL
		  AND os.connected_at >= op.ownership_transferred_at
		  AND (os.import_from IS NULL OR ` + m + `.period >= os.import_from))`
}

// afterSaleMetricSQL is true for a product_metrics row (alias m) that belongs to
// the buyer alone: from their own connector, or for a month after the sale.
func afterSaleMetricSQL(m string) string {
	return `(` + ownerConnectorSQL(m) + ` OR EXISTS (SELECT 1 FROM products ap WHERE ap.id = ` + m + `.product_id
		AND ap.former_owner_id IS NOT NULL AND ` + m + `.period > date_trunc('month', ap.ownership_transferred_at)::date))`
}

// RetirableSource is a seller's link that no earnout needs any more.
type RetirableSource struct {
	SourceRow
	SellerID    uuid.UUID
	OwnerID     uuid.UUID
	ProductName string
}

// SellerSourcesToRetire lists live seller links on sold products with no
// earnout measurement left to take.
func SellerSourcesToRetire(ctx context.Context, db DBTX, limit int) ([]RetirableSource, error) {
	rows, err := db.Query(ctx, `
		SELECT s.id, s.product_id, s.kind, s.external_ref, COALESCE(s.access_token_enc, ''), s.last_synced_at,
		       s.disconnected_at, s.import_from, p.former_owner_id, p.owner_id, p.name
		  FROM product_sources s JOIN products p ON p.id = s.product_id
		 WHERE s.kind IN ('stripe', 'paddle', 'lemon_squeezy', 'dodo_payments') AND s.disconnected_at IS NULL
		   AND `+sellerHeldSQL("s")+` AND NOT `+earnoutPendingSQL("s.product_id")+`
		 ORDER BY s.id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RetirableSource
	for rows.Next() {
		var r RetirableSource
		if err := rows.Scan(&r.ID, &r.ProductID, &r.Kind, &r.ExternalRef, &r.TokenEnc, &r.LastSyncedAt,
			&r.DisconnectedAt, &r.ImportFrom, &r.SellerID, &r.OwnerID, &r.ProductName); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// RetireSellerSource disconnects a seller's link after a sale, like a normal
// disconnect (token wiped, history stamped), and marks it retired. It locks
// and re-checks the row, so two instances retire it once; false means it was
// already gone or an earnout needs it again.
func RetireSellerSource(ctx context.Context, db DBTX, sourceID int64) (bool, error) {
	var productID uuid.UUID
	var kind string
	err := db.QueryRow(ctx, `
		SELECT s.product_id, s.kind FROM product_sources s
		 WHERE s.id = $1 AND s.disconnected_at IS NULL
		   AND `+sellerHeldSQL("s")+` AND NOT `+earnoutPendingSQL("s.product_id")+`
		 FOR UPDATE OF s`, sourceID).Scan(&productID, &kind)
	if errors.Is(translate(err), ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := DisconnectRevenueSource(ctx, db, productID, kind); err != nil {
		return false, err
	}
	if _, err := db.Exec(ctx, `UPDATE product_sources SET retired_at = now() WHERE id = $1`, sourceID); err != nil {
		return false, err
	}
	return true, RefreshMetricSummary(ctx, db, productID)
}

// RevenueHandoverFor is the new owner's revenue handover state, or nil for a
// product that never changed hands.
func RevenueHandoverFor(ctx context.Context, db DBTX, productID uuid.UUID) (*models.RevenueHandover, error) {
	var at *time.Time
	err := db.QueryRow(ctx, `SELECT ownership_transferred_at FROM products WHERE id = $1 AND former_owner_id IS NOT NULL`, productID).Scan(&at)
	if errors.Is(translate(err), ErrNotFound) || (err == nil && at == nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	h := &models.RevenueHandover{TransferredAt: *at, SellerFeedKinds: []string{},
		ImportFrom: time.Date(at.UTC().Year(), at.UTC().Month(), 1, 0, 0, 0, 0, time.UTC)}
	rows, err := db.Query(ctx, `
		SELECT s.kind FROM product_sources s
		 WHERE s.product_id = $1 AND s.kind IN ('stripe', 'paddle', 'lemon_squeezy', 'dodo_payments') AND s.disconnected_at IS NULL
		   AND s.access_token_enc IS NOT NULL AND `+sellerHeldSQL("s")+`
		 ORDER BY array_position(ARRAY['stripe', 'paddle', 'lemon_squeezy', 'dodo_payments'], s.kind)`, productID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			rows.Close()
			return nil, err
		}
		h.SellerFeedKinds = append(h.SellerFeedKinds, k)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var hasOwn bool
	err = db.QueryRow(ctx, `
		SELECT (SELECT max(em.measure_on) FROM earnout_measurements em
		          JOIN deals ed ON ed.id = em.deal_id JOIN listings el ON el.id = ed.listing_id
		          JOIN products ep ON ep.id = el.product_id
		         WHERE el.product_id = $1 AND em.status = 'due' AND ed.seller_id = ep.former_owner_id),
		       EXISTS (SELECT 1 FROM product_sources s WHERE s.product_id = $1
		                  AND s.kind IN ('stripe', 'paddle', 'lemon_squeezy', 'dodo_payments') AND s.disconnected_at IS NULL
		                  AND NOT `+sellerHeldSQL("s")+`)`, productID).Scan(&h.EarnoutLastMeasureOn, &hasOwn)
	if err != nil {
		return nil, err
	}
	h.ConnectPrompt = !hasOwn
	return h, nil
}

// SourceSellerHeld reports whether the product's link of this kind was made
// by the seller before the product changed hands. False when there is none.
func SourceSellerHeld(ctx context.Context, db DBTX, productID uuid.UUID, kind string) (bool, error) {
	var held bool
	err := db.QueryRow(ctx, `SELECT `+sellerHeldSQL("s")+` FROM product_sources s WHERE s.product_id = $1 AND s.kind = $2`,
		productID, kind).Scan(&held)
	if errors.Is(translate(err), ErrNotFound) {
		return false, nil
	}
	return held, err
}
