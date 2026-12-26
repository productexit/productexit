package repos

import (
	"context"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// ProductOwnership is who holds a product now, and who held it before a sale.
type ProductOwnership struct {
	OwnerID       uuid.UUID
	FormerOwnerID uuid.UUID // Nil until a completed sale transfers the product.
}

// ProductOwner is who holds a product now.
func ProductOwner(ctx context.Context, db DBTX, productID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `SELECT owner_id FROM products WHERE id = $1`, productID).Scan(&id)
	return id, translate(err)
}

// ProductFormerOwner is the seller a completed sale transferred the product
// away from. Nil until then.
func ProductFormerOwner(ctx context.Context, db DBTX, productID uuid.UUID) (uuid.UUID, error) {
	var id *uuid.UUID
	err := db.QueryRow(ctx, `SELECT former_owner_id FROM products WHERE id = $1`, productID).Scan(&id)
	if err != nil {
		return uuid.Nil, translate(err)
	}
	if id == nil {
		return uuid.Nil, nil
	}
	return *id, nil
}

// LockProductOwnership locks the product and returns both owners.
func LockProductOwnership(ctx context.Context, db DBTX, productID uuid.UUID) (ProductOwnership, error) {
	var own ProductOwnership
	var former *uuid.UUID
	err := db.QueryRow(ctx, `SELECT owner_id, former_owner_id FROM products WHERE id = $1 FOR UPDATE`, productID).
		Scan(&own.OwnerID, &former)
	if former != nil {
		own.FormerOwnerID = *former
	}
	return own, translate(err)
}

// TransferProductOwnership moves a product to the buyer when a sale completes.
// It is a no-op when the product no longer belongs to the deal's seller, so
// replaying markReleased does not transfer twice or write a second audit row.
// Linked repositories are detached. The seller's GitHub installation and
// revenue tokens stay where they are: the buyer reconnects code, and the
// seller's revenue links are retired once no earnout needs them (F-19).
func TransferProductOwnership(ctx context.Context, db DBTX, d models.Deal) error {
	var productID, owner uuid.UUID
	err := db.QueryRow(ctx, `
		SELECT p.id, p.owner_id
		  FROM listings l JOIN products p ON p.id = l.product_id
		 WHERE l.id = $1
		 FOR UPDATE OF p`, d.ListingID).Scan(&productID, &owner)
	if err != nil {
		return translate(err)
	}
	if owner != d.SellerID {
		return nil
	}
	tag, err := db.Exec(ctx, `
		UPDATE products SET owner_id = $2, former_owner_id = $3, ownership_transferred_at = now(), updated_at = now()
		 WHERE id = $1 AND owner_id = $3`, productID, d.BuyerID, d.SellerID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	if _, err := db.Exec(ctx, `DELETE FROM product_repos WHERE product_id = $1`, productID); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `DELETE FROM product_languages WHERE product_id = $1`, productID); err != nil {
		return err
	}
	if err := RefreshGitHubSource(ctx, db, productID); err != nil {
		return err
	}
	if err := KeepUnsharedFiles(ctx, db, productID, d.BuyerID); err != nil {
		return err
	}
	// A waiting channel review has nothing left to decide, and it is not the buyer's.
	if _, err := WithdrawChannelReview(ctx, db, productID); err != nil {
		return err
	}
	return AddSystemAudit(ctx, db, "deal.ownership_transferred", "deal", d.ID, map[string]any{
		"productId": productID, "from": d.SellerID, "to": d.BuyerID,
	})
}
