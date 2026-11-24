package repos

import (
	"context"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// ProductImages lists a product's gallery in display order.
func ProductImages(ctx context.Context, db DBTX, productID uuid.UUID) ([]models.ProductImage, error) {
	rows, err := db.Query(ctx, `
		SELECT id, file, position, created_at FROM product_images
		WHERE product_id = $1 ORDER BY position, created_at, id`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.ProductImage{}
	for rows.Next() {
		var i models.ProductImage
		if err := rows.Scan(&i.ID, &i.File, &i.Position, &i.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// MediaFor returns the gallery and featured video the pages show.
func MediaFor(ctx context.Context, db DBTX, productID uuid.UUID) ([]models.MediaImage, string, error) {
	imgs, err := ProductImages(ctx, db, productID)
	if err != nil {
		return nil, "", err
	}
	out := make([]models.MediaImage, 0, len(imgs))
	for _, i := range imgs {
		out = append(out, models.MediaImage{ID: i.ID, URL: models.ImageURL(i.ID)})
	}
	var video string
	err = db.QueryRow(ctx, `SELECT video_url FROM products WHERE id = $1`, productID).Scan(&video)
	return out, video, translate(err)
}

// InsertProductImage appends an image to the end of the gallery.
func InsertProductImage(ctx context.Context, db DBTX, productID, id uuid.UUID, file string) error {
	_, err := db.Exec(ctx, `
		INSERT INTO product_images (id, product_id, file, position)
		VALUES ($1, $2, $3, COALESCE((SELECT max(position) + 1 FROM product_images WHERE product_id = $2), 0))`,
		id, productID, file)
	if err == nil {
		_, err = db.Exec(ctx, `UPDATE products SET updated_at = now() WHERE id = $1`, productID)
	}
	return err
}

// DeleteProductImage removes one image and returns its file name.
func DeleteProductImage(ctx context.Context, db DBTX, productID, id uuid.UUID) (string, error) {
	var file string
	err := db.QueryRow(ctx, `DELETE FROM product_images WHERE id = $1 AND product_id = $2 RETURNING file`, id, productID).Scan(&file)
	if err != nil {
		return "", translate(err)
	}
	_, err = db.Exec(ctx, `UPDATE products SET updated_at = now() WHERE id = $1`, productID)
	return file, err
}

// SetImagePositions writes the display order: ids[0] first.
func SetImagePositions(ctx context.Context, db DBTX, productID uuid.UUID, ids []uuid.UUID) error {
	for pos, id := range ids {
		if _, err := db.Exec(ctx, `UPDATE product_images SET position = $3 WHERE id = $1 AND product_id = $2`, id, productID, pos); err != nil {
			return err
		}
	}
	_, err := db.Exec(ctx, `UPDATE products SET updated_at = now() WHERE id = $1`, productID)
	return err
}

// SetProductVideo stores (or, when empty, clears) the featured video link.
func SetProductVideo(ctx context.Context, db DBTX, productID uuid.UUID, link string) error {
	_, err := db.Exec(ctx, `UPDATE products SET video_url = $2, updated_at = now() WHERE id = $1`, productID, link)
	return err
}

// ProductImageFile returns the stored file for a gallery image.
func ProductImageFile(ctx context.Context, db DBTX, id uuid.UUID) (string, error) {
	var file string
	err := db.QueryRow(ctx, `SELECT file FROM product_images WHERE id = $1`, id).Scan(&file)
	return file, translate(err)
}
