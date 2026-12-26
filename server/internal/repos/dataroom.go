package repos

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// StandardFolderNames is the diligence set, in display order.
var StandardFolderNames = models.StandardFolders

// EnsureDataRoomFolders inserts the standard folders when a product has none.
func EnsureDataRoomFolders(ctx context.Context, db DBTX, productID uuid.UUID) error {
	var n int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM data_room_folders WHERE product_id = $1`, productID).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	for i, name := range StandardFolderNames {
		if _, err := db.Exec(ctx, `
			INSERT INTO data_room_folders (product_id, name, position, access_level)
			VALUES ($1, $2, $3, 'seller_only')
			ON CONFLICT (product_id, lower(name)) DO NOTHING`, productID, name, i); err != nil {
			return err
		}
	}
	return nil
}

// DataRoomFolderRow is a stored folder.
type DataRoomFolderRow struct {
	ID        uuid.UUID
	ProductID uuid.UUID
	Name      string
	Position  int
	Access    string
	ViewOnly  bool
	CreatedAt time.Time
}

// DataRoomFileRow is a stored file, including ones a newer upload replaced.
type DataRoomFileRow struct {
	ID         uuid.UUID
	FolderID   uuid.UUID
	Name       string
	Mime       string
	Size       int64
	StorageKey string
	SHA256     []byte
	UploadedBy uuid.UUID
	CreatedAt  time.Time
	ReplacedBy *uuid.UUID
	// FormerOwnerOnly marks what a seller had never shared when they sold.
	FormerOwnerOnly bool
}

// DataRoomFolders lists a product's folders in display order.
func DataRoomFolders(ctx context.Context, db DBTX, productID uuid.UUID) ([]DataRoomFolderRow, error) {
	rows, err := db.Query(ctx, `
		SELECT id, product_id, name, position, access_level, view_only, created_at
		FROM data_room_folders WHERE product_id = $1 ORDER BY position, created_at`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DataRoomFolderRow
	for rows.Next() {
		var f DataRoomFolderRow
		if err := rows.Scan(&f.ID, &f.ProductID, &f.Name, &f.Position, &f.Access, &f.ViewOnly, &f.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// DataRoomFiles lists every version of a product's files, oldest first.
func DataRoomFiles(ctx context.Context, db DBTX, productID uuid.UUID) ([]DataRoomFileRow, error) {
	rows, err := db.Query(ctx, `
		SELECT id, folder_id, name, mime, size_bytes, storage_key, sha256, uploaded_by, created_at, replaced_by, former_owner_only
		FROM data_room_files WHERE product_id = $1 ORDER BY created_at`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DataRoomFileRow
	for rows.Next() {
		var f DataRoomFileRow
		if err := rows.Scan(&f.ID, &f.FolderID, &f.Name, &f.Mime, &f.Size, &f.StorageKey, &f.SHA256, &f.UploadedBy, &f.CreatedAt, &f.ReplacedBy, &f.FormerOwnerOnly); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// DataRoomFileByID loads one file. ErrNotFound when it does not exist.
func DataRoomFileByID(ctx context.Context, db DBTX, fileID uuid.UUID) (DataRoomFileRow, error) {
	var f DataRoomFileRow
	err := db.QueryRow(ctx, `
		SELECT id, folder_id, name, mime, size_bytes, storage_key, sha256, uploaded_by, created_at, replaced_by, former_owner_only
		FROM data_room_files WHERE id = $1`, fileID).
		Scan(&f.ID, &f.FolderID, &f.Name, &f.Mime, &f.Size, &f.StorageKey, &f.SHA256, &f.UploadedBy, &f.CreatedAt, &f.ReplacedBy, &f.FormerOwnerOnly)
	return f, translate(err)
}

// InsertDataRoomFolder adds a folder at the end.
func InsertDataRoomFolder(ctx context.Context, db DBTX, productID uuid.UUID, name, access string, viewOnly bool) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `
		INSERT INTO data_room_folders (product_id, name, position, access_level, view_only)
		VALUES ($1, $2, COALESCE((SELECT max(position) + 1 FROM data_room_folders WHERE product_id = $1), 0), $3, $4)
		RETURNING id`, productID, name, access, viewOnly).Scan(&id)
	return id, translate(err)
}

// UpdateDataRoomFolder changes the fields the caller set. nil leaves a field alone.
func UpdateDataRoomFolder(ctx context.Context, db DBTX, folderID uuid.UUID, name, access *string, viewOnly *bool) error {
	_, err := db.Exec(ctx, `
		UPDATE data_room_folders SET
		    name = COALESCE($2, name),
		    access_level = COALESCE($3, access_level),
		    view_only = COALESCE($4, view_only)
		WHERE id = $1`, folderID, name, access, viewOnly)
	return translate(err)
}

// DeleteDataRoomFolder removes a folder and, through the cascade, its files.
func DeleteDataRoomFolder(ctx context.Context, db DBTX, folderID uuid.UUID) error {
	_, err := db.Exec(ctx, `DELETE FROM data_room_folders WHERE id = $1`, folderID)
	return err
}

// SetFolderPositions writes the display order. ids are already checked.
func SetFolderPositions(ctx context.Context, db DBTX, productID uuid.UUID, ids []uuid.UUID) error {
	for i, id := range ids {
		if _, err := db.Exec(ctx, `UPDATE data_room_folders SET position = $3 WHERE id = $1 AND product_id = $2`, id, productID, i); err != nil {
			return err
		}
	}
	return nil
}

// NewDataRoomFile is an upload to insert.
type NewDataRoomFile struct {
	ID         uuid.UUID
	ProductID  uuid.UUID
	FolderID   uuid.UUID
	Name       string
	Mime       string
	Size       int64
	StorageKey string
	SHA256     []byte
	UploadedBy uuid.UUID
}

// InsertDataRoomFile stores the index row. The bytes are already in object storage.
func InsertDataRoomFile(ctx context.Context, db DBTX, f NewDataRoomFile) error {
	_, err := db.Exec(ctx, `
		INSERT INTO data_room_files (id, product_id, folder_id, name, mime, size_bytes, storage_key, sha256, uploaded_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		f.ID, f.ProductID, f.FolderID, f.Name, f.Mime, f.Size, f.StorageKey, f.SHA256, f.UploadedBy)
	return translate(err)
}

// MarkFileReplaced points the old version at the file that took its place.
func MarkFileReplaced(ctx context.Context, db DBTX, oldID, newID uuid.UUID) error {
	tag, err := db.Exec(ctx, `UPDATE data_room_files SET replaced_by = $2 WHERE id = $1 AND replaced_by IS NULL`, oldID, newID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteDataRoomFile removes one version.
func DeleteDataRoomFile(ctx context.Context, db DBTX, fileID uuid.UUID) error {
	tag, err := db.Exec(ctx, `DELETE FROM data_room_files WHERE id = $1`, fileID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DataRoomStorageKeys lists object keys for a product, so a delete can remove the bytes.
func DataRoomStorageKeys(ctx context.Context, db DBTX, productID uuid.UUID) ([]string, error) {
	rows, err := db.Query(ctx, `SELECT storage_key FROM data_room_files WHERE product_id = $1`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// FolderStorageKeys lists object keys in one folder.
func FolderStorageKeys(ctx context.Context, db DBTX, folderID uuid.UUID) ([]string, error) {
	rows, err := db.Query(ctx, `SELECT storage_key FROM data_room_files WHERE folder_id = $1`, folderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// CountCurrentFiles counts files that have not been replaced.
func CountCurrentFiles(ctx context.Context, db DBTX, productID uuid.UUID) (int, error) {
	var n int
	err := db.QueryRow(ctx, `SELECT count(*) FROM data_room_files WHERE product_id = $1 AND replaced_by IS NULL AND NOT former_owner_only`, productID).Scan(&n)
	return n, err
}

// GrantFolderAccess lets one buyer into a folder.
func GrantFolderAccess(ctx context.Context, db DBTX, folderID, userID, grantedBy uuid.UUID) error {
	_, err := db.Exec(ctx, `
		INSERT INTO data_room_grants (folder_id, user_id, granted_by) VALUES ($1, $2, $3)
		ON CONFLICT (folder_id, user_id) DO UPDATE SET granted_by = EXCLUDED.granted_by, created_at = now()
		  WHERE data_room_grants.granted_by <> EXCLUDED.granted_by`, folderID, userID, grantedBy)
	return err
}

// RevokeFolderAccess removes a manual grant.
func RevokeFolderAccess(ctx context.Context, db DBTX, folderID, userID uuid.UUID) error {
	tag, err := db.Exec(ctx, `DELETE FROM data_room_grants WHERE folder_id = $1 AND user_id = $2`, folderID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DataRoomGrantRow is a stored grant.
type DataRoomGrantRow struct {
	FolderID    uuid.UUID
	UserID      uuid.UUID
	DisplayName string
	CreatedAt   time.Time
}

// DataRoomGrants lists the grants the product's current owner made. The ones a
// seller made end with the sale.
func DataRoomGrants(ctx context.Context, db DBTX, productID uuid.UUID) ([]DataRoomGrantRow, error) {
	rows, err := db.Query(ctx, `
		SELECT g.folder_id, g.user_id, u.display_name, g.created_at
		FROM data_room_grants g
		JOIN data_room_folders f ON f.id = g.folder_id
		JOIN products p ON p.id = f.product_id AND p.owner_id = g.granted_by
		JOIN users u ON u.id = g.user_id
		WHERE f.product_id = $1
		ORDER BY u.display_name`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DataRoomGrantRow
	for rows.Next() {
		var g DataRoomGrantRow
		if err := rows.Scan(&g.FolderID, &g.UserID, &g.DisplayName, &g.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// KeepUnsharedFiles marks the files a buyer couldn't open while the seller had
// the room, so that owning the product doesn't open them. Call it as the
// product changes hands.
func KeepUnsharedFiles(ctx context.Context, db DBTX, productID, buyerID uuid.UUID) error {
	_, err := db.Exec(ctx, `
		UPDATE data_room_files f SET former_owner_only = true
		  FROM data_room_folders fo
		 WHERE f.product_id = $1 AND fo.id = f.folder_id
		   AND (f.replaced_by IS NOT NULL OR ((fo.access_level = 'seller_only' OR (fo.access_level = 'loi' AND NOT EXISTS (
		            SELECT 1 FROM deals d JOIN listings l ON l.id = d.listing_id
		             WHERE l.product_id = f.product_id AND d.buyer_id = $2 AND d.dd_ends_at IS NOT NULL)))
		        AND NOT EXISTS (SELECT 1 FROM data_room_grants g WHERE g.folder_id = fo.id AND g.user_id = $2)))
		   AND NOT EXISTS (SELECT 1 FROM dd_question_files qf JOIN dd_questions q ON q.id = qf.question_id
		                    WHERE qf.file_id = f.id AND q.asked_by = $2)`, productID, buyerID)
	return err
}

// FolderHasFormerOwnerFiles reports whether a folder holds files only the
// former owner can open.
func FolderHasFormerOwnerFiles(ctx context.Context, db DBTX, folderID uuid.UUID) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM data_room_files WHERE folder_id = $1 AND former_owner_only)`, folderID).Scan(&ok)
	return ok, err
}

// UserHasGrant reports whether the user was granted this folder.
func UserHasGrant(ctx context.Context, db DBTX, folderID, userID uuid.UUID) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM data_room_grants WHERE folder_id = $1 AND user_id = $2)`, folderID, userID).Scan(&ok)
	return ok, err
}

// ProductNDAMode returns the owner and NDA mode of a product.
func ProductNDAMode(ctx context.Context, db DBTX, productID uuid.UUID) (owner uuid.UUID, mode string, err error) {
	err = db.QueryRow(ctx, `SELECT owner_id, nda_mode FROM products WHERE id = $1`, productID).Scan(&owner, &mode)
	return owner, mode, translate(err)
}

// BuyerNDAUnlocked reports whether the product's current owner approved the user's
// NDA, or has a
// live deal on the product. The owner is not included; callers check that themselves.
func BuyerNDAUnlocked(ctx context.Context, db DBTX, productID, userID uuid.UUID) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `
		SELECT EXISTS (
		    SELECT 1 FROM nda_signatures s
		    JOIN products p ON p.id = s.product_id
		    JOIN listings l ON l.id = s.listing_id
		    WHERE s.product_id = $1 AND s.signer_id = $2 AND s.status = 'approved' AND `+listedBySQL+` = p.owner_id
		) OR EXISTS (
		    SELECT 1 FROM deals d
		    JOIN listings l ON l.id = d.listing_id
		    JOIN products p ON p.id = l.product_id
		    WHERE l.product_id = $1 AND d.buyer_id = $2 AND d.seller_id = p.owner_id
		      AND d.status NOT IN ('cancelled', 'refunded')
		)`, productID, userID).Scan(&ok)
	return ok, err
}

// DueDiligenceDeal returns the buyer's active due-diligence deal on the product, if any.
func DueDiligenceDeal(ctx context.Context, db DBTX, productID, buyerID uuid.UUID) (uuid.UUID, bool, error) {
	var id uuid.UUID
	err := translate(db.QueryRow(ctx, `
		SELECT d.id FROM deals d
		JOIN listings l ON l.id = d.listing_id
		WHERE l.product_id = $1 AND d.buyer_id = $2 AND d.status = 'due_diligence'
		ORDER BY d.created_at DESC LIMIT 1`, productID, buyerID).Scan(&id))
	if errors.Is(err, ErrNotFound) {
		return uuid.Nil, false, nil
	}
	return id, err == nil, err
}

// UserExists reports whether a user id is real. The display name is included for grants.
func UserExists(ctx context.Context, db DBTX, userID uuid.UUID) (string, error) {
	var name string
	err := db.QueryRow(ctx, `SELECT display_name FROM users WHERE id = $1`, userID).Scan(&name)
	return name, translate(err)
}

// DataRoomCandidate is someone connected to the product.
type DataRoomCandidate struct {
	UserID      uuid.UUID
	DisplayName string
	Reason      string
}

// DataRoomCandidates lists buyers the owner already knows from their own listings: NDA signers, bidders' offers, deal parties.
func DataRoomCandidates(ctx context.Context, db DBTX, productID, ownerID uuid.UUID) ([]DataRoomCandidate, error) {
	rows, err := db.Query(ctx, `
		SELECT u.id, u.display_name, x.reason FROM (
		    SELECT s.signer_id AS user_id, 'Signed the NDA' AS reason, 2 AS rank
		    FROM nda_signatures s JOIN listings l ON l.id = s.listing_id JOIN products p ON p.id = l.product_id
		    WHERE s.product_id = $1 AND s.status = 'approved' AND `+listedBySQL+` = $2
		    UNION ALL
		    SELECT o.buyer_id, 'Made an offer', 3
		    FROM offers o JOIN listings l ON l.id = o.listing_id JOIN products p ON p.id = l.product_id
		    WHERE l.product_id = $1 AND `+listedBySQL+` = $2
		    UNION ALL
		    SELECT d.buyer_id, 'In a deal', 1
		    FROM deals d JOIN listings l ON l.id = d.listing_id
		    WHERE l.product_id = $1 AND d.seller_id = $2 AND d.status NOT IN ('cancelled', 'refunded')
		) x
		JOIN users u ON u.id = x.user_id
		WHERE u.id <> $2
		ORDER BY x.rank, u.display_name`, productID, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DataRoomCandidate
	seen := map[uuid.UUID]bool{}
	for rows.Next() {
		var c DataRoomCandidate
		if err := rows.Scan(&c.UserID, &c.DisplayName, &c.Reason); err != nil {
			return nil, err
		}
		if seen[c.UserID] {
			continue
		}
		seen[c.UserID] = true
		out = append(out, c)
	}
	return out, rows.Err()
}

// LastDataRoomVisit is when the user last opened the room. ok is false on the first visit.
func LastDataRoomVisit(ctx context.Context, db DBTX, productID, userID uuid.UUID) (time.Time, bool, error) {
	var at time.Time
	err := translate(db.QueryRow(ctx, `SELECT last_seen_at FROM data_room_visits WHERE product_id = $1 AND user_id = $2`, productID, userID).Scan(&at))
	if errors.Is(err, ErrNotFound) {
		return time.Time{}, false, nil
	}
	return at, err == nil, err
}

// TouchDataRoomVisit records that the user opened the room now.
func TouchDataRoomVisit(ctx context.Context, db DBTX, productID, userID uuid.UUID) error {
	_, err := db.Exec(ctx, `
		INSERT INTO data_room_visits (user_id, product_id, last_seen_at) VALUES ($1, $2, now())
		ON CONFLICT (user_id, product_id) DO UPDATE SET last_seen_at = now()`, userID, productID)
	return err
}

// InsertDataRoomEvent records a view or a download.
func InsertDataRoomEvent(ctx context.Context, db DBTX, fileID, userID uuid.UUID, action string) error {
	_, err := db.Exec(ctx, `INSERT INTO data_room_events (file_id, user_id, action) VALUES ($1, $2, $3)`, fileID, userID, action)
	return err
}

// FileAttachedToUser reports whether the file is on a question this user asked or owns.
func FileAttachedToUser(ctx context.Context, db DBTX, fileID, userID uuid.UUID) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `
		SELECT EXISTS (
		    SELECT 1 FROM dd_question_files qf
		    JOIN dd_questions q ON q.id = qf.question_id
		    JOIN products p ON p.id = q.product_id
		    WHERE qf.file_id = $1 AND (q.asked_by = $2 OR p.owner_id = $2)
		)`, fileID, userID).Scan(&ok)
	return ok, err
}

// ActivityStat is one file's views and downloads by one user.
type ActivityStat struct {
	UserID      uuid.UUID
	DisplayName string
	FileID      uuid.UUID
	FileName    string
	Views       int
	Downloads   int
	LastAt      time.Time
}

// DataRoomActivity aggregates views and downloads per buyer per file, since the
// product's current owner took it over.
func DataRoomActivity(ctx context.Context, db DBTX, productID uuid.UUID) ([]ActivityStat, error) {
	rows, err := db.Query(ctx, `
		SELECT e.user_id, u.display_name, e.file_id, f.name,
		       count(*) FILTER (WHERE e.action = 'view') AS views,
		       count(*) FILTER (WHERE e.action = 'download') AS downloads,
		       max(e.created_at)
		FROM data_room_events e
		JOIN data_room_files f ON f.id = e.file_id
		JOIN users u ON u.id = e.user_id
		JOIN products p ON p.id = f.product_id
		WHERE f.product_id = $1 AND e.created_at >= COALESCE(p.ownership_transferred_at, '-infinity')
		GROUP BY e.user_id, u.display_name, e.file_id, f.name
		ORDER BY u.display_name, max(e.created_at) DESC`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ActivityStat
	for rows.Next() {
		var s ActivityStat
		if err := rows.Scan(&s.UserID, &s.DisplayName, &s.FileID, &s.FileName, &s.Views, &s.Downloads, &s.LastAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// DataRoomVisit is one person's last open of the room.
type DataRoomVisit struct {
	UserID      uuid.UUID
	DisplayName string
	At          time.Time
}

// DataRoomVisits lists each visitor's last open of the room under its current owner.
func DataRoomVisits(ctx context.Context, db DBTX, productID uuid.UUID) ([]DataRoomVisit, error) {
	rows, err := db.Query(ctx, `
		SELECT v.user_id, u.display_name, v.last_seen_at
		FROM data_room_visits v JOIN users u ON u.id = v.user_id JOIN products p ON p.id = v.product_id
		WHERE v.product_id = $1 AND v.last_seen_at >= COALESCE(p.ownership_transferred_at, '-infinity')`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DataRoomVisit
	for rows.Next() {
		var v DataRoomVisit
		if err := rows.Scan(&v.UserID, &v.DisplayName, &v.At); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// DDQuestionRow is a stored question.
type DDQuestionRow struct {
	ID         uuid.UUID
	ProductID  uuid.UUID
	DealID     *uuid.UUID
	AskedBy    uuid.UUID
	SellerID   uuid.UUID // who was asked: the deal's seller, also after the sale
	AskerName  string
	FolderID   *uuid.UUID
	FolderName string
	Question   string
	Answer     string
	AnsweredAt *time.Time
	Status     string
	CreatedAt  time.Time
}

const ddQuestionSelect = `
	SELECT q.id, q.product_id, q.deal_id, q.asked_by, COALESCE(d.seller_id, p.owner_id), u.display_name, q.folder_id, COALESCE(f.name, ''),
	       q.question, q.answer, q.answered_at, q.status, q.created_at
	FROM dd_questions q
	JOIN products p ON p.id = q.product_id
	JOIN users u ON u.id = q.asked_by
	LEFT JOIN deals d ON d.id = q.deal_id
	LEFT JOIN data_room_folders f ON f.id = q.folder_id`

func scanDDQuestion(row scanner) (DDQuestionRow, error) {
	var q DDQuestionRow
	err := row.Scan(&q.ID, &q.ProductID, &q.DealID, &q.AskedBy, &q.SellerID, &q.AskerName, &q.FolderID, &q.FolderName,
		&q.Question, &q.Answer, &q.AnsweredAt, &q.Status, &q.CreatedAt)
	return q, translate(err)
}

// DDQuestions lists a product's questions. asker limits them to one buyer's and
// seller to the ones one owner was asked; uuid.Nil leaves that limit out.
func DDQuestions(ctx context.Context, db DBTX, productID, asker, seller uuid.UUID) ([]DDQuestionRow, error) {
	rows, err := db.Query(ctx, ddQuestionSelect+`
		WHERE q.product_id = $1 AND ($2::uuid IS NULL OR q.asked_by = $2)
		  AND ($3::uuid IS NULL OR COALESCE(d.seller_id, p.owner_id) = $3)
		ORDER BY q.created_at`, productID, nilUUID(asker), nilUUID(seller))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DDQuestionRow
	for rows.Next() {
		q, err := scanDDQuestion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

func nilUUID(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

// DDQuestionByID loads one question.
func DDQuestionByID(ctx context.Context, db DBTX, questionID uuid.UUID) (DDQuestionRow, error) {
	return scanDDQuestion(db.QueryRow(ctx, ddQuestionSelect+` WHERE q.id = $1`, questionID))
}

// QuestionFiles lists files attached to questions.
func QuestionFiles(ctx context.Context, db DBTX, questionIDs []uuid.UUID) (map[uuid.UUID][]models.DDQuestionFile, error) {
	out := map[uuid.UUID][]models.DDQuestionFile{}
	if len(questionIDs) == 0 {
		return out, nil
	}
	rows, err := db.Query(ctx, `
		SELECT qf.question_id, f.id, f.name, f.mime, f.size_bytes
		FROM dd_question_files qf
		JOIN data_room_files f ON f.id = qf.file_id
		WHERE qf.question_id = ANY($1)
		ORDER BY f.name`, questionIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var qid uuid.UUID
		var f models.DDQuestionFile
		if err := rows.Scan(&qid, &f.ID, &f.Name, &f.Mime, &f.Size); err != nil {
			return nil, err
		}
		out[qid] = append(out[qid], f)
	}
	return out, rows.Err()
}

// InsertQuestion adds an open question.
func InsertQuestion(ctx context.Context, db DBTX, productID uuid.UUID, dealID *uuid.UUID, askedBy uuid.UUID, folderID *uuid.UUID, question string) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `
		INSERT INTO dd_questions (product_id, deal_id, asked_by, folder_id, question)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`, productID, dealID, askedBy, folderID, question).Scan(&id)
	return id, err
}

// AnswerQuestion saves the seller's reply and replaces any attached files.
func AnswerQuestion(ctx context.Context, db DBTX, questionID uuid.UUID, answer string, fileIDs []uuid.UUID) error {
	tag, err := db.Exec(ctx, `
		UPDATE dd_questions SET answer = $2, answered_at = now(), status = 'answered' WHERE id = $1 AND status <> 'closed'`,
		questionID, answer)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := db.Exec(ctx, `DELETE FROM dd_question_files WHERE question_id = $1`, questionID); err != nil {
		return err
	}
	for _, fid := range fileIDs {
		if _, err := db.Exec(ctx, `INSERT INTO dd_question_files (question_id, file_id) VALUES ($1, $2)`, questionID, fid); err != nil {
			return err
		}
	}
	return nil
}

// CloseQuestion marks a question closed.
func CloseQuestion(ctx context.Context, db DBTX, questionID uuid.UUID) error {
	tag, err := db.Exec(ctx, `UPDATE dd_questions SET status = 'closed' WHERE id = $1 AND status <> 'closed'`, questionID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListingProduct resolves a listing to its product, status and owner.
func ListingProduct(ctx context.Context, db DBTX, listingID uuid.UUID) (productID, owner uuid.UUID, status, ndaMode string, err error) {
	err = db.QueryRow(ctx, `
		SELECT p.id, p.owner_id, l.status, p.nda_mode
		FROM listings l JOIN products p ON p.id = l.product_id
		WHERE l.id = $1`, listingID).Scan(&productID, &owner, &status, &ndaMode)
	return productID, owner, status, ndaMode, translate(err)
}

// RoomOwners is who a data room belongs to, and who disclosed it before a sale.
type RoomOwners struct {
	Owner  uuid.UUID
	Former uuid.UUID  // uuid.Nil until a completed sale
	SoldAt *time.Time // when the former owner's disclosure ended
}

// DataRoomOwners loads a product's current and former owner.
func DataRoomOwners(ctx context.Context, db DBTX, productID uuid.UUID) (RoomOwners, error) {
	var o RoomOwners
	var former *uuid.UUID
	err := db.QueryRow(ctx, `SELECT owner_id, former_owner_id, ownership_transferred_at FROM products WHERE id = $1`, productID).
		Scan(&o.Owner, &former, &o.SoldAt)
	if former != nil && o.SoldAt != nil {
		o.Former = *former
	}
	return o, translate(err)
}

// DealProduct resolves a deal the user is a party to. owner is the disclosing
// party (deals.seller_id). It stays the original seller after products.owner_id
// moves to the buyer, so a completed deal room does not flip with the sale.
func DealProduct(ctx context.Context, db DBTX, dealID, userID uuid.UUID) (productID, owner, buyer uuid.UUID, status, ndaMode string, err error) {
	err = db.QueryRow(ctx, `
		SELECT p.id, d.seller_id, d.buyer_id, d.status, p.nda_mode
		FROM deals d
		JOIN listings l ON l.id = d.listing_id
		JOIN products p ON p.id = l.product_id
		WHERE d.id = $1 AND (d.buyer_id = $2 OR d.seller_id = $2)`, dealID, userID).
		Scan(&productID, &owner, &buyer, &status, &ndaMode)
	return productID, owner, buyer, status, ndaMode, translate(err)
}

// ProductListingID returns one listing id for notification links, preferring a live one.
func ProductListingID(ctx context.Context, db DBTX, productID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := translate(db.QueryRow(ctx, `
		SELECT id FROM listings WHERE product_id = $1
		ORDER BY CASE status
		    WHEN 'published' THEN 0 WHEN 'under_offer' THEN 1 WHEN 'pending_review' THEN 2
		    WHEN 'sold' THEN 3 WHEN 'ended' THEN 4 ELSE 5 END, created_at DESC
		LIMIT 1`, productID).Scan(&id))
	if errors.Is(err, ErrNotFound) {
		return uuid.Nil, nil
	}
	return id, err
}

// DataRoomOpenTo reports whether a visitor can still reach a product's room:
// one of its listings is visible (not models.ListingHidden), or they are the
// buyer in a deal on it.
func DataRoomOpenTo(ctx context.Context, db DBTX, productID, userID uuid.UUID) (bool, error) {
	statuses := []string{models.ListingPublished, models.ListingUnderOffer, models.ListingEnded, models.ListingSold, models.ListingWithdrawn}
	statuses = slices.DeleteFunc(statuses, models.ListingHidden)
	var open bool
	err := db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM listings WHERE product_id = $1 AND status = ANY($3))
		    OR EXISTS (SELECT 1 FROM deals d JOIN listings l ON l.id = d.listing_id WHERE l.product_id = $1 AND d.buyer_id = $2)`,
		productID, userID, statuses).Scan(&open)
	return open, err
}
