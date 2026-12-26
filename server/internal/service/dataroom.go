package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/filetype"
	"github.com/productexit/productexit/server/internal/gate"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/pdfstamp"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/storage"
)

var (
	errRoomNotFound = apierr.NotFound("Data room not found.")
	errFileNotFound = apierr.NotFound("File not found.")
	errViewOnly     = apierr.New(http.StatusForbidden, "VIEW_ONLY", "This folder is view only. Downloading is turned off.")
)

// DataRoomService is the seller's diligence room and the buyer's view of it.
type DataRoomService struct {
	pool  *pgxpool.Pool
	blobs storage.Store
}

// NewDataRoomService creates a DataRoomService. blobs stores the file bytes.
func NewDataRoomService(pool *pgxpool.Pool, blobs storage.Store) *DataRoomService {
	return &DataRoomService{pool: pool, blobs: blobs}
}

// access is what one viewer may open.
type access struct {
	userID      uuid.UUID
	ownerID     uuid.UUID
	ndaMode     string
	ndaUnlocked bool
	ddBuyer     bool
	grants      map[uuid.UUID]struct{}
	studio      bool
	// until is set for a former owner: they see what was in the room when they
	// sold the product, and nothing added since.
	until *time.Time
}

// shows reports whether something added to the room at t is part of what this viewer may see.
func (a access) shows(t time.Time) bool { return a.until == nil || !t.After(*a.until) }

// showsFile is shows for a file. What the seller never shared before a sale is
// for them alone, not for the new owner or anyone they let in.
func (a access) showsFile(f repos.DataRoomFileRow) bool {
	return a.shows(f.CreatedAt) && (a.until != nil || !f.FormerOwnerOnly)
}

func (a access) sees(folderID uuid.UUID, level string) bool {
	if a.studio && a.userID == a.ownerID {
		return true
	}
	if a.userID == a.ownerID {
		return level != models.AccessSellerOnly
	}
	if _, ok := a.grants[folderID]; ok {
		return true
	}
	switch level {
	case models.AccessNDA:
		return a.ndaMode != models.NDANone && a.ndaMode != "" && a.ndaUnlocked
	case models.AccessLOI:
		return a.ddBuyer
	default:
		return false
	}
}

// Studio returns the owner's room, including drafts, old versions and activity.
func (s *DataRoomService) Studio(ctx context.Context, ownerID, productID uuid.UUID) (models.DataRoom, error) {
	owner, mode, err := repos.ProductNDAMode(ctx, s.pool, productID)
	if errors.Is(err, repos.ErrNotFound) || (err == nil && owner != ownerID) {
		return models.DataRoom{}, errRoomNotFound
	}
	if err != nil {
		return models.DataRoom{}, err
	}
	if err := repos.EnsureDataRoomFolders(ctx, s.pool, productID); err != nil {
		return models.DataRoom{}, err
	}
	room, err := s.assemble(ctx, productID, access{
		userID: ownerID, ownerID: owner, ndaMode: mode, studio: true,
	}, uuid.Nil, false)
	if err != nil {
		return models.DataRoom{}, err
	}
	cands, err := repos.DataRoomCandidates(ctx, s.pool, productID, ownerID)
	if err != nil {
		return models.DataRoom{}, err
	}
	for _, c := range cands {
		room.Candidates = append(room.Candidates, models.DataRoomPerson{UserID: c.UserID, DisplayName: c.DisplayName, Reason: c.Reason})
	}
	room.Activity, err = s.activity(ctx, productID)
	if err != nil {
		return models.DataRoom{}, err
	}
	room.Hint = dataRoomHint(room.Folders)
	return room, nil
}

// Listing returns the room a buyer may see on a listing. Strangers get 404.
func (s *DataRoomService) Listing(ctx context.Context, userID, listingID uuid.UUID) (models.DataRoom, error) {
	productID, owner, status, mode, err := repos.ListingProduct(ctx, s.pool, listingID)
	if errors.Is(err, repos.ErrNotFound) || (err == nil && models.ListingHidden(status)) {
		return models.DataRoom{}, errRoomNotFound
	}
	if err != nil {
		return models.DataRoom{}, err
	}
	a, err := s.viewer(ctx, s.pool, productID, userID, owner, mode, false)
	if err != nil {
		return models.DataRoom{}, err
	}
	return s.assemble(ctx, productID, a, userID, true)
}

// Deal returns the room for a party of the deal. Non-parties get 404.
// The disclosing party is the deal's seller, including after the product
// belongs to the buyer.
func (s *DataRoomService) Deal(ctx context.Context, userID, dealID uuid.UUID) (models.DataRoom, error) {
	productID, owner, buyer, status, mode, err := repos.DealProduct(ctx, s.pool, dealID, userID)
	if errors.Is(err, repos.ErrNotFound) {
		return models.DataRoom{}, errRoomNotFound
	}
	if err != nil {
		return models.DataRoom{}, err
	}
	a, err := s.viewer(ctx, s.pool, productID, userID, owner, mode, false)
	if err != nil {
		return models.DataRoom{}, err
	}
	// This deal, not some other one, decides whether the buyer is in diligence.
	a.ddBuyer = status == models.DealDueDiligence && userID == buyer
	// In the deal room the seller sees the folders they have shared, and this buyer's questions.
	// A party always gets the room, even when every folder is still private.
	asker := userID
	if userID == owner {
		asker = buyer
	}
	room, err := s.assemble(ctx, productID, a, asker, false)
	if err != nil {
		return models.DataRoom{}, err
	}
	room.CanAsk = status == models.DealDueDiligence && userID == buyer
	return room, nil
}

func (s *DataRoomService) viewer(ctx context.Context, db repos.DBTX, productID, userID, owner uuid.UUID, mode string, studio bool) (access, error) {
	a := access{userID: userID, ownerID: owner, ndaMode: mode, studio: studio, grants: map[uuid.UUID]struct{}{}}
	// Studio follows products.owner_id (the buyer, after a sale). Everywhere
	// else the seller remains the disclosing party of what they disclosed.
	if !studio {
		owners, err := repos.DataRoomOwners(ctx, db, productID)
		if err != nil {
			return a, err
		}
		switch userID {
		case owners.Owner:
			a.ownerID = userID
			return a, nil
		case owners.Former:
			a.ownerID, a.until = userID, owners.SoldAt
			return a, nil
		}
	}
	if userID == owner {
		return a, nil
	}
	unlocked, err := repos.BuyerNDAUnlocked(ctx, db, productID, userID)
	if err != nil {
		return a, err
	}
	a.ndaUnlocked = unlocked
	_, dd, err := repos.DueDiligenceDeal(ctx, db, productID, userID)
	if err != nil {
		return a, err
	}
	a.ddBuyer = dd
	// An assisted reviewer the seller let in reads the room as the buyer does (epic 23.2).
	reviewing, err := repos.ReviewerForProduct(ctx, db, productID, userID)
	if err != nil {
		return a, err
	}
	if reviewing {
		a.ndaUnlocked, a.ddBuyer = true, true
	}
	grants, err := repos.DataRoomGrants(ctx, db, productID)
	if err != nil {
		return a, err
	}
	for _, g := range grants {
		if g.UserID == userID {
			a.grants[g.FolderID] = struct{}{}
		}
	}
	return a, nil
}

func (s *DataRoomService) assemble(ctx context.Context, productID uuid.UUID, a access, questionsFor uuid.UUID, hideWhenEmpty bool) (models.DataRoom, error) {
	folders, err := repos.DataRoomFolders(ctx, s.pool, productID)
	if err != nil {
		return models.DataRoom{}, err
	}
	files, err := repos.DataRoomFiles(ctx, s.pool, productID)
	if err != nil {
		return models.DataRoom{}, err
	}
	grants, err := repos.DataRoomGrants(ctx, s.pool, productID)
	if err != nil {
		return models.DataRoom{}, err
	}
	var seen time.Time
	hadVisit := false
	if !a.studio && a.userID != a.ownerID {
		seen, hadVisit, err = repos.LastDataRoomVisit(ctx, s.pool, productID, a.userID)
		if err != nil {
			return models.DataRoom{}, err
		}
	}
	versions := versionChains(files)
	byFolder := map[uuid.UUID][]repos.DataRoomFileRow{}
	for _, f := range files {
		if f.ReplacedBy != nil || !a.showsFile(f) {
			continue
		}
		byFolder[f.FolderID] = append(byFolder[f.FolderID], f)
	}
	grantsByFolder := map[uuid.UUID][]models.DataRoomGrant{}
	if a.studio {
		for _, g := range grants {
			grantsByFolder[g.FolderID] = append(grantsByFolder[g.FolderID], models.DataRoomGrant{
				UserID: g.UserID, DisplayName: g.DisplayName, CreatedAt: g.CreatedAt,
			})
		}
	}

	room := models.DataRoom{ProductID: productID, NDAMode: a.ndaMode, Folders: []models.DataRoomFolder{}, Questions: []models.DDQuestion{}}
	visible := 0
	for _, f := range folders {
		if !a.sees(f.ID, f.Access) || !a.shows(f.CreatedAt) {
			continue
		}
		visible++
		out := models.DataRoomFolder{
			ID: f.ID, Name: f.Name, Position: f.Position, Access: f.Access, ViewOnly: f.ViewOnly,
			Files: []models.DataRoomFile{}, Grants: grantsByFolder[f.ID],
		}
		for _, file := range byFolder[f.ID] {
			item := toFile(file, hadVisit && file.CreatedAt.After(seen))
			if a.studio {
				for _, old := range versions[file.ID] {
					if !a.showsFile(old) {
						continue
					}
					item.Versions = append(item.Versions, toFile(old, false))
				}
			}
			out.Files = append(out.Files, item)
		}
		room.Folders = append(room.Folders, out)
	}
	if hideWhenEmpty && visible == 0 && !a.ddBuyer && a.userID != a.ownerID {
		return models.DataRoom{}, errRoomNotFound
	}

	asker, asked := questionsFor, uuid.Nil
	if a.studio {
		asker, asked = uuid.Nil, a.ownerID
	}
	qs, err := repos.DDQuestions(ctx, s.pool, productID, asker, asked)
	if err != nil {
		return models.DataRoom{}, err
	}
	ids := make([]uuid.UUID, len(qs))
	for i, q := range qs {
		ids[i] = q.ID
	}
	attached, err := repos.QuestionFiles(ctx, s.pool, ids)
	if err != nil {
		return models.DataRoom{}, err
	}
	for _, q := range qs {
		files := attached[q.ID]
		if files == nil {
			files = []models.DDQuestionFile{}
		}
		room.Questions = append(room.Questions, models.DDQuestion{
			ID: q.ID, DealID: q.DealID, AskedBy: q.AskedBy, AskerName: q.AskerName,
			FolderID: q.FolderID, FolderName: q.FolderName, Question: q.Question, Answer: q.Answer,
			AnsweredAt: q.AnsweredAt, Status: q.Status, CreatedAt: q.CreatedAt, Files: files,
		})
	}
	room.CanAsk = a.ddBuyer && a.userID != a.ownerID
	opened := !a.studio && a.userID != a.ownerID && (visible > 0 || len(room.Questions) > 0 || a.ddBuyer)
	if opened {
		if err := repos.TouchDataRoomVisit(ctx, s.pool, productID, a.userID); err != nil {
			return models.DataRoom{}, err
		}
	}
	return room, nil
}

func toFile(f repos.DataRoomFileRow, isNew bool) models.DataRoomFile {
	return models.DataRoomFile{
		ID: f.ID, Name: f.Name, Mime: f.Mime, Size: f.Size, SHA256: hex.EncodeToString(f.SHA256),
		UploadedBy: f.UploadedBy, CreatedAt: f.CreatedAt, New: isNew,
	}
}

// versionChains groups replaced files under the current file that replaced them, newest first.
func versionChains(files []repos.DataRoomFileRow) map[uuid.UUID][]repos.DataRoomFileRow {
	byID := make(map[uuid.UUID]repos.DataRoomFileRow, len(files))
	for _, f := range files {
		byID[f.ID] = f
	}
	out := map[uuid.UUID][]repos.DataRoomFileRow{}
	for _, f := range files {
		if f.ReplacedBy == nil {
			continue
		}
		head := f
		seen := map[uuid.UUID]bool{}
		for head.ReplacedBy != nil && !seen[head.ID] {
			seen[head.ID] = true
			next, ok := byID[*head.ReplacedBy]
			if !ok {
				break
			}
			head = next
		}
		if head.ReplacedBy != nil {
			continue
		}
		out[head.ID] = append(out[head.ID], f)
	}
	for id, vs := range out {
		slices.SortFunc(vs, func(a, b repos.DataRoomFileRow) int { return b.CreatedAt.Compare(a.CreatedAt) })
		out[id] = vs
	}
	return out
}

func dataRoomHint(folders []models.DataRoomFolder) string {
	byName := map[string]int{}
	for _, f := range folders {
		byName[f.Name] = len(f.Files)
	}
	var missing []string
	for _, name := range []string{"Financials", "Metrics"} {
		n, ok := byName[name]
		if !ok || n == 0 {
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 {
		return ""
	}
	return "Add at least one file to " + joinAnd(missing) + ". Buyers look there first. This does not block listing."
}

func joinAnd(parts []string) string {
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	default:
		return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
	}
}

// FolderInput creates a folder.
type FolderInput struct {
	Name     string `json:"name"`
	Access   string `json:"access"`
	ViewOnly bool   `json:"viewOnly"`
}

// AddFolder adds a folder. Access defaults to seller-only.
func (s *DataRoomService) AddFolder(ctx context.Context, ownerID, productID uuid.UUID, in FolderInput) (models.DataRoom, error) {
	if err := s.mutate(ctx, ownerID); err != nil {
		return models.DataRoom{}, err
	}
	name, access, err := cleanFolder(in.Name, in.Access, true)
	if err != nil {
		return models.DataRoom{}, err
	}
	if err := requireCleanText(name); err != nil {
		return models.DataRoom{}, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := s.lockOwner(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		if err := s.checkAccessAllowed(ctx, tx, productID, access); err != nil {
			return err
		}
		n, err := folderCount(ctx, tx, productID)
		if err != nil {
			return err
		}
		if n >= models.MaxDataRoomFolders {
			return apierr.Validation("A data room holds up to 30 folders.")
		}
		_, err = repos.InsertDataRoomFolder(ctx, tx, productID, name, access, in.ViewOnly)
		if errors.Is(err, repos.ErrConflict) {
			return apierr.Validation("A folder with that name already exists.")
		}
		return err
	})
	if err != nil {
		return models.DataRoom{}, err
	}
	return s.Studio(ctx, ownerID, productID)
}

// FolderPatch updates a folder. Nil fields stay as they are.
type FolderPatch struct {
	Name     *string `json:"name"`
	Access   *string `json:"access"`
	ViewOnly *bool   `json:"viewOnly"`
}

// UpdateFolder renames a folder or changes who can see it.
func (s *DataRoomService) UpdateFolder(ctx context.Context, ownerID, productID, folderID uuid.UUID, in FolderPatch) (models.DataRoom, error) {
	if err := s.mutate(ctx, ownerID); err != nil {
		return models.DataRoom{}, err
	}
	if in.Name == nil && in.Access == nil && in.ViewOnly == nil {
		return models.DataRoom{}, apierr.Validation("Nothing to change.")
	}
	var name, access *string
	if in.Name != nil {
		n, _, err := cleanFolder(*in.Name, models.AccessSellerOnly, false)
		if err != nil {
			return models.DataRoom{}, err
		}
		name = &n
	}
	if in.Access != nil {
		a := strings.TrimSpace(*in.Access)
		if !models.Valid(a, models.DataRoomAccessLevels) {
			return models.DataRoom{}, apierr.Validation("Choose who can see this folder.")
		}
		access = &a
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := s.lockOwner(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		folder, err := folderOwned(ctx, tx, productID, folderID)
		if err != nil {
			return err
		}
		if err := requireCleanText(changedText(folder.Name, name)); err != nil {
			return err
		}
		if access != nil {
			if err := s.checkAccessAllowed(ctx, tx, productID, *access); err != nil {
				return err
			}
		}
		err = repos.UpdateDataRoomFolder(ctx, tx, folderID, name, access, in.ViewOnly)
		if errors.Is(err, repos.ErrConflict) {
			return apierr.Validation("A folder with that name already exists.")
		}
		return err
	})
	if err != nil {
		return models.DataRoom{}, err
	}
	return s.Studio(ctx, ownerID, productID)
}

// DeleteFolder removes a folder and the files in it.
func (s *DataRoomService) DeleteFolder(ctx context.Context, ownerID, productID, folderID uuid.UUID) (models.DataRoom, error) {
	if err := s.mutate(ctx, ownerID); err != nil {
		return models.DataRoom{}, err
	}
	var keys []string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := s.lockOwner(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		if _, err := folderOwned(ctx, tx, productID, folderID); err != nil {
			return err
		}
		if kept, err := repos.FolderHasFormerOwnerFiles(ctx, tx, folderID); err != nil {
			return err
		} else if kept {
			return apierr.Conflict("The seller has their own files in this folder from before the sale, so it can't be deleted.")
		}
		var err error
		keys, err = repos.FolderStorageKeys(ctx, tx, folderID)
		if err != nil {
			return err
		}
		return repos.DeleteDataRoomFolder(ctx, tx, folderID)
	})
	if err != nil {
		return models.DataRoom{}, err
	}
	s.discard(ctx, keys)
	return s.Studio(ctx, ownerID, productID)
}

// ReorderFolders sets the display order. ids must be every folder exactly once.
func (s *DataRoomService) ReorderFolders(ctx context.Context, ownerID, productID uuid.UUID, ids []uuid.UUID) (models.DataRoom, error) {
	if err := s.mutate(ctx, ownerID); err != nil {
		return models.DataRoom{}, err
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := s.lockOwner(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		have, err := repos.DataRoomFolders(ctx, tx, productID)
		if err != nil {
			return err
		}
		if len(have) != len(ids) || !sameIDs(folderIDs(have), ids) {
			return apierr.Validation("The order must list each folder exactly once.")
		}
		return repos.SetFolderPositions(ctx, tx, productID, ids)
	})
	if err != nil {
		return models.DataRoom{}, err
	}
	return s.Studio(ctx, ownerID, productID)
}

// UploadFile stores a new file in a folder.
func (s *DataRoomService) UploadFile(ctx context.Context, ownerID, productID, folderID uuid.UUID, filename string, data []byte) (models.DataRoom, error) {
	if err := s.mutate(ctx, ownerID); err != nil {
		return models.DataRoom{}, err
	}
	if err := s.storeFile(ctx, ownerID, productID, folderID, filename, data); err != nil {
		return models.DataRoom{}, err
	}
	return s.Studio(ctx, ownerID, productID)
}

// storeFile is UploadFile without the check on the person asking, for documents
// the platform files for the owner (fileLegal). ownerID must come from the
// deal or product, never from a request.
func (s *DataRoomService) storeFile(ctx context.Context, ownerID, productID, folderID uuid.UUID, filename string, data []byte) error {
	// Before reading or storing anything. The transaction checks again.
	if err := s.owns(ctx, ownerID, productID); err != nil {
		return err
	}
	mime, err := sniffed(data)
	if err != nil {
		return err
	}
	id := uuid.New()
	key := objectKey(productID, id)
	if err := s.put(ctx, key, data, mime); err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := s.lockOwner(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		if _, err := folderOwned(ctx, tx, productID, folderID); err != nil {
			return err
		}
		n, err := repos.CountCurrentFiles(ctx, tx, productID)
		if err != nil {
			return err
		}
		if n >= models.MaxDataRoomFiles {
			return apierr.Validation("A data room holds up to 200 files. Remove one to add another.")
		}
		return repos.InsertDataRoomFile(ctx, tx, newFile(id, productID, folderID, cleanFileName(filename, mime), mime, data, key, ownerID))
	})
	if err != nil {
		s.discard(ctx, []string{key})
	}
	return err
}

// owns refuses anyone but the product's seller, holding no lock afterwards.
func (s *DataRoomService) owns(ctx context.Context, ownerID, productID uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := s.lockOwner(ctx, tx, ownerID, productID)
		return err
	})
}

// ReplaceFile uploads a new version and keeps the old one for the seller.
func (s *DataRoomService) ReplaceFile(ctx context.Context, ownerID, productID, fileID uuid.UUID, filename string, data []byte) (models.DataRoom, error) {
	if err := s.mutate(ctx, ownerID); err != nil {
		return models.DataRoom{}, err
	}
	if err := s.owns(ctx, ownerID, productID); err != nil {
		return models.DataRoom{}, err
	}
	mime, err := sniffed(data)
	if err != nil {
		return models.DataRoom{}, err
	}
	id := uuid.New()
	key := objectKey(productID, id)
	if err := s.put(ctx, key, data, mime); err != nil {
		return models.DataRoom{}, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := s.lockOwner(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		old, err := repos.DataRoomFileByID(ctx, tx, fileID)
		if errors.Is(err, repos.ErrNotFound) || (err == nil && old.FormerOwnerOnly) {
			return errFileNotFound
		}
		if err != nil {
			return err
		}
		if _, err := folderOwned(ctx, tx, productID, old.FolderID); err != nil {
			return err
		}
		if old.ReplacedBy != nil {
			return apierr.Validation("Replace the current file, not an older version.")
		}
		if err := repos.InsertDataRoomFile(ctx, tx, newFile(id, productID, old.FolderID, cleanFileName(filename, mime), mime, data, key, ownerID)); err != nil {
			return err
		}
		return repos.MarkFileReplaced(ctx, tx, fileID, id)
	})
	if err != nil {
		s.discard(ctx, []string{key})
		return models.DataRoom{}, err
	}
	return s.Studio(ctx, ownerID, productID)
}

// DeleteFile removes one version. Deleting the current file restores the previous one.
func (s *DataRoomService) DeleteFile(ctx context.Context, ownerID, productID, fileID uuid.UUID) (models.DataRoom, error) {
	if err := s.mutate(ctx, ownerID); err != nil {
		return models.DataRoom{}, err
	}
	var key string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := s.lockOwner(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		f, err := repos.DataRoomFileByID(ctx, tx, fileID)
		if errors.Is(err, repos.ErrNotFound) || (err == nil && f.FormerOwnerOnly) {
			return errFileNotFound
		}
		if err != nil {
			return err
		}
		if _, err := folderOwned(ctx, tx, productID, f.FolderID); err != nil {
			return err
		}
		key = f.StorageKey
		return repos.DeleteDataRoomFile(ctx, tx, fileID)
	})
	if err != nil {
		return models.DataRoom{}, err
	}
	s.discard(ctx, []string{key})
	return s.Studio(ctx, ownerID, productID)
}

// Grant lets one buyer into a folder whatever its access level is.
func (s *DataRoomService) Grant(ctx context.Context, ownerID, productID, folderID, buyerID uuid.UUID) (models.DataRoom, error) {
	if err := s.mutate(ctx, ownerID); err != nil {
		return models.DataRoom{}, err
	}
	if buyerID == ownerID {
		return models.DataRoom{}, apierr.Validation("You already see your own data room.")
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := s.lockOwner(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		if _, err := folderOwned(ctx, tx, productID, folderID); err != nil {
			return err
		}
		if _, err := repos.UserExists(ctx, tx, buyerID); errors.Is(err, repos.ErrNotFound) {
			return apierr.Validation("Choose a buyer.")
		} else if err != nil {
			return err
		}
		return repos.GrantFolderAccess(ctx, tx, folderID, buyerID, ownerID)
	})
	if err != nil {
		return models.DataRoom{}, err
	}
	return s.Studio(ctx, ownerID, productID)
}

// Revoke removes a manual grant.
func (s *DataRoomService) Revoke(ctx context.Context, ownerID, productID, folderID, buyerID uuid.UUID) (models.DataRoom, error) {
	if err := s.mutate(ctx, ownerID); err != nil {
		return models.DataRoom{}, err
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := s.lockOwner(ctx, tx, ownerID, productID); err != nil {
			return err
		}
		if _, err := folderOwned(ctx, tx, productID, folderID); err != nil {
			return err
		}
		err := repos.RevokeFolderAccess(ctx, tx, folderID, buyerID)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.NotFound("That buyer doesn't have access.")
		}
		return err
	})
	if err != nil {
		return models.DataRoom{}, err
	}
	return s.Studio(ctx, ownerID, productID)
}

// OpenFile serves a file the caller may see. download refuses a view-only folder.
// PDFs are stamped with the buyer's name. The seller's own opens are not logged or stamped.
func (s *DataRoomService) OpenFile(ctx context.Context, userID, fileID uuid.UUID, download bool) (body []byte, name, mime string, err error) {
	f, err := repos.DataRoomFileByID(ctx, s.pool, fileID)
	if errors.Is(err, repos.ErrNotFound) {
		return nil, "", "", errFileNotFound
	}
	if err != nil {
		return nil, "", "", err
	}
	folder, productID, owner, mode, err := s.fileFolder(ctx, f.FolderID)
	if err != nil {
		return nil, "", "", err
	}
	a, err := s.viewer(ctx, s.pool, productID, userID, owner, mode, false)
	if err != nil {
		return nil, "", "", err
	}
	// The current owner and the seller they bought from both open files as the
	// disclosing party: no watermark, and the open is not logged as a buyer's.
	ownerView := a.userID == a.ownerID
	if !a.showsFile(f) {
		return nil, "", "", errFileNotFound
	}
	if !ownerView {
		// A listing taken off the market closes its room, except to a buyer in
		// a deal on it and the reviewer helping them.
		if !a.ddBuyer {
			open, err := repos.DataRoomOpenTo(ctx, s.pool, productID, userID)
			if err != nil {
				return nil, "", "", err
			}
			if !open {
				return nil, "", "", errFileNotFound
			}
		}
		attached, err := repos.FileAttachedToUser(ctx, s.pool, fileID, userID)
		if err != nil {
			return nil, "", "", err
		}
		if f.ReplacedBy != nil || (!a.sees(folder.ID, folder.Access) && !attached) {
			return nil, "", "", errFileNotFound
		}
		if download && folder.ViewOnly {
			return nil, "", "", errViewOnly
		}
	}
	body, err = s.blobs.Get(ctx, f.StorageKey)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, "", "", errFileNotFound
	}
	if err != nil {
		return nil, "", "", storageErr(err)
	}
	if !ownerView && f.Mime == filetype.PDF {
		buyer, err := repos.UserExists(ctx, s.pool, userID)
		if err != nil {
			return nil, "", "", err
		}
		line := "Confidential · " + buyer + " · " + time.Now().UTC().Format("2 Jan 2006")
		stamped, err := pdfstamp.Confidential(ctx, body, line)
		if gate.Busy(err) {
			return nil, "", "", err
		}
		if err != nil {
			return nil, "", "", apierr.New(http.StatusUnprocessableEntity, "UNREADABLE_PDF", "This PDF couldn't be prepared. Ask the seller to upload it again.")
		}
		body = stamped
	}
	if !ownerView {
		action := models.DataRoomView
		if download {
			action = models.DataRoomDownload
		}
		if err := repos.InsertDataRoomEvent(ctx, s.pool, fileID, userID, action); err != nil {
			return nil, "", "", err
		}
	}
	return body, f.Name, f.Mime, nil
}

// AskOnListing adds a question from the listing page. A hidden listing is a 404.
func (s *DataRoomService) AskOnListing(ctx context.Context, userID, listingID uuid.UUID, folderID *uuid.UUID, question string) (models.DataRoom, error) {
	productID, _, status, _, err := repos.ListingProduct(ctx, s.pool, listingID)
	if errors.Is(err, repos.ErrNotFound) || (err == nil && models.ListingHidden(status)) {
		return models.DataRoom{}, errRoomNotFound
	}
	if err != nil {
		return models.DataRoom{}, err
	}
	return s.Ask(ctx, userID, productID, folderID, question)
}

// AskOnDeal adds a question in a deal room the caller belongs to.
func (s *DataRoomService) AskOnDeal(ctx context.Context, userID, dealID uuid.UUID, folderID *uuid.UUID, question string) (models.DataRoom, error) {
	productID, _, _, _, _, err := repos.DealProduct(ctx, s.pool, dealID, userID)
	if errors.Is(err, repos.ErrNotFound) {
		return models.DataRoom{}, errRoomNotFound
	}
	if err != nil {
		return models.DataRoom{}, err
	}
	if _, err := s.ask(ctx, userID, productID, folderID, question, true); err != nil {
		return models.DataRoom{}, err
	}
	return s.Deal(ctx, userID, dealID)
}

// Ask adds a due-diligence question from outside the deal room. Only the buyer
// of an active due-diligence deal can ask.
func (s *DataRoomService) Ask(ctx context.Context, userID, productID uuid.UUID, folderID *uuid.UUID, question string) (models.DataRoom, error) {
	return s.ask(ctx, userID, productID, folderID, question, false)
}

// ask adds the question. A block between the two people stops one asked on the
// listing, but not one asked in the deal room: open deals go on.
func (s *DataRoomService) ask(ctx context.Context, userID, productID uuid.UUID, folderID *uuid.UUID, question string, inDeal bool) (models.DataRoom, error) {
	if err := s.mutate(ctx, userID); err != nil {
		return models.DataRoom{}, err
	}
	question = strings.TrimSpace(question)
	if err := checkLen("Question", question, 1, models.MaxQuestionChars); err != nil {
		return models.DataRoom{}, err
	}
	if err := requireCleanText(question); err != nil {
		return models.DataRoom{}, err
	}
	var dealID uuid.UUID
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		owner, mode, err := repos.ProductNDAMode(ctx, tx, productID)
		if errors.Is(err, repos.ErrNotFound) {
			return errRoomNotFound
		}
		if err != nil {
			return err
		}
		id, ok, err := repos.DueDiligenceDeal(ctx, tx, productID, userID)
		if err != nil {
			return err
		}
		if !ok || userID == owner {
			return apierr.Validation("You can ask due-diligence questions once a letter of intent is signed and diligence is underway.")
		}
		dealID = id
		if !inDeal {
			if err := requireNotBlocked(ctx, tx, userID, owner); err != nil {
				return err
			}
		}
		if folderID != nil {
			folder, err := folderOwned(ctx, tx, productID, *folderID)
			if err != nil {
				return err
			}
			a, err := s.viewer(ctx, tx, productID, userID, owner, mode, false)
			if err != nil {
				return err
			}
			if !a.sees(folder.ID, folder.Access) {
				return errRoomNotFound
			}
		}
		qid, err := repos.InsertQuestion(ctx, tx, productID, &dealID, userID, folderID, question)
		if err != nil {
			return err
		}
		return s.notifyQuestion(ctx, tx, productID, owner, qid, emailtpl.DDQuestionAsked, "New diligence question", question, false)
	})
	if err != nil {
		return models.DataRoom{}, err
	}
	return s.ListingByProduct(ctx, userID, productID)
}

// ListingByProduct is the buyer room addressed by product, used after the buyer writes.
func (s *DataRoomService) ListingByProduct(ctx context.Context, userID, productID uuid.UUID) (models.DataRoom, error) {
	owner, mode, err := repos.ProductNDAMode(ctx, s.pool, productID)
	if errors.Is(err, repos.ErrNotFound) {
		return models.DataRoom{}, errRoomNotFound
	}
	if err != nil {
		return models.DataRoom{}, err
	}
	a, err := s.viewer(ctx, s.pool, productID, userID, owner, mode, false)
	if err != nil {
		return models.DataRoom{}, err
	}
	return s.assemble(ctx, productID, a, userID, false)
}

// Answer saves the seller's reply and the data-room files they attached.
func (s *DataRoomService) Answer(ctx context.Context, ownerID, questionID uuid.UUID, answer string, fileIDs []uuid.UUID) (models.DataRoom, error) {
	if err := s.mutate(ctx, ownerID); err != nil {
		return models.DataRoom{}, err
	}
	answer = strings.TrimSpace(answer)
	if err := checkLen("Answer", answer, 1, models.MaxAnswerChars); err != nil {
		return models.DataRoom{}, err
	}
	fileIDs = uniqueIDs(fileIDs)
	if len(fileIDs) > models.MaxAnswerFiles {
		return models.DataRoom{}, apierr.Validation("Attach up to 10 files.")
	}
	var productID uuid.UUID
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q, err := repos.DDQuestionByID(ctx, tx, questionID)
		if errors.Is(err, repos.ErrNotFound) {
			return errRoomNotFound
		}
		if err != nil {
			return err
		}
		productID = q.ProductID
		owner, _, err := repos.ProductNDAMode(ctx, tx, q.ProductID)
		if err != nil {
			return err
		}
		// After a sale the new owner has no say in what the seller was asked.
		if owner != ownerID || q.SellerID != ownerID {
			return errRoomNotFound
		}
		if q.Status == models.QuestionClosed {
			return apierr.Conflict("This question is closed.")
		}
		if err := requireCanAnswer(ctx, tx, q, owner); err != nil {
			return err
		}
		if err := requireCleanText(changedText(q.Answer, &answer)); err != nil {
			return err
		}
		if len(fileIDs) > 0 {
			files, err := repos.DataRoomFiles(ctx, tx, q.ProductID)
			if err != nil {
				return err
			}
			have := map[uuid.UUID]bool{}
			for _, f := range files {
				have[f.ID] = !f.FormerOwnerOnly
			}
			for _, id := range fileIDs {
				if !have[id] {
					return apierr.Validation("Attach files from this data room.")
				}
			}
		}
		if err := repos.AnswerQuestion(ctx, tx, questionID, answer, fileIDs); err != nil {
			return err
		}
		return s.notifyQuestion(ctx, tx, q.ProductID, q.AskedBy, questionID, emailtpl.DDQuestionAnswered, "Diligence question answered", answer, true)
	})
	if err != nil {
		return models.DataRoom{}, err
	}
	return s.Studio(ctx, ownerID, productID)
}

// requireCanAnswer applies a block between the seller and whoever asked: always
// for a question that belongs to no deal, otherwise by the state of its deal.
func requireCanAnswer(ctx context.Context, tx pgx.Tx, q repos.DDQuestionRow, owner uuid.UUID) error {
	if q.DealID == nil {
		return requireNotBlocked(ctx, tx, owner, q.AskedBy)
	}
	deal, err := repos.GetDeal(ctx, tx, *q.DealID)
	if err != nil {
		return err
	}
	return requireNotBlockedInDeal(ctx, tx, deal.Status, owner, q.AskedBy)
}

// CloseQuestion closes a question. The asking buyer or the seller may close it.
func (s *DataRoomService) CloseQuestion(ctx context.Context, userID, questionID uuid.UUID) (uuid.UUID, error) {
	if err := s.mutate(ctx, userID); err != nil {
		return uuid.Nil, err
	}
	var productID uuid.UUID
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q, err := repos.DDQuestionByID(ctx, tx, questionID)
		if errors.Is(err, repos.ErrNotFound) {
			return errRoomNotFound
		}
		if err != nil {
			return err
		}
		productID = q.ProductID
		owner := q.SellerID
		if userID != owner && userID != q.AskedBy {
			return errRoomNotFound
		}
		if q.Status == models.QuestionClosed {
			return nil
		}
		if err := repos.CloseQuestion(ctx, tx, questionID); err != nil {
			return err
		}
		other := owner
		if userID == owner {
			other = q.AskedBy
		}
		return s.notifyQuestion(ctx, tx, q.ProductID, other, questionID, emailtpl.DDQuestionClosed, "Diligence question closed", q.Question, userID == owner)
	})
	return productID, err
}

func (s *DataRoomService) notifyQuestion(ctx context.Context, tx pgx.Tx, productID, to, questionID uuid.UUID, key, title, text string, toBuyer bool) error {
	listingID, err := repos.ProductListingID(ctx, tx, productID)
	if err != nil {
		return err
	}
	name := "your listing"
	if listingID != uuid.Nil {
		name, err = shownName(ctx, tx, listingID, to)
		if err != nil {
			return err
		}
	}
	path := "/studio/listings/" + productID.String() + "?tab=data"
	if toBuyer {
		path = questionPath(ctx, tx, questionID, listingID)
	}
	dedupe := questionID.String()
	if key != emailtpl.DDQuestionAsked {
		dedupe += ":" + key + eventSuffix()
	}
	return enqueue(ctx, tx, notice{
		userID: to, key: key, dedupe: dedupe, path: path,
		title: title, body: clipText(text, 180),
		data: map[string]string{"Listing": name, "Text": clipText(text, 500)},
	})
}

// questionPath is where the buyer reads the reply: the deal room, or the listing.
func questionPath(ctx context.Context, tx pgx.Tx, questionID, listingID uuid.UUID) string {
	q, err := repos.DDQuestionByID(ctx, tx, questionID)
	if err == nil && q.DealID != nil {
		return "/deals/" + q.DealID.String()
	}
	if listingID != uuid.Nil {
		return "/listings/" + listingID.String()
	}
	return "/deals"
}

func clipText(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n < 2 {
		return string(r[:n])
	}
	return string(r[:n-1]) + "…"
}

func (s *DataRoomService) activity(ctx context.Context, productID uuid.UUID) ([]models.DataRoomActivity, error) {
	stats, err := repos.DataRoomActivity(ctx, s.pool, productID)
	if err != nil {
		return nil, err
	}
	visits, err := repos.DataRoomVisits(ctx, s.pool, productID)
	if err != nil {
		return nil, err
	}
	order := []uuid.UUID{}
	byUser := map[uuid.UUID]*models.DataRoomActivity{}
	ensure := func(id uuid.UUID, name string) *models.DataRoomActivity {
		if p, ok := byUser[id]; ok {
			return p
		}
		p := &models.DataRoomActivity{UserID: id, DisplayName: name, Files: []models.DataRoomFileStat{}}
		byUser[id] = p
		order = append(order, id)
		return p
	}
	for _, v := range visits {
		p := ensure(v.UserID, v.DisplayName)
		at := v.At
		p.LastVisit = &at
	}
	for _, st := range stats {
		p := ensure(st.UserID, st.DisplayName)
		p.Downloads += st.Downloads
		if st.Views > 0 {
			p.FilesViewed++
		}
		p.Files = append(p.Files, models.DataRoomFileStat{
			FileID: st.FileID, Name: st.FileName, Views: st.Views, Downloads: st.Downloads, LastAt: st.LastAt,
		})
	}
	out := make([]models.DataRoomActivity, 0, len(order))
	for _, id := range order {
		out = append(out, *byUser[id])
	}
	return out, nil
}

func (s *DataRoomService) fileFolder(ctx context.Context, folderID uuid.UUID) (repos.DataRoomFolderRow, uuid.UUID, uuid.UUID, string, error) {
	var folder repos.DataRoomFolderRow
	var owner uuid.UUID
	var mode string
	err := s.pool.QueryRow(ctx, `
		SELECT f.id, f.product_id, f.name, f.position, f.access_level, f.view_only, p.owner_id, p.nda_mode
		FROM data_room_folders f JOIN products p ON p.id = f.product_id
		WHERE f.id = $1`, folderID).
		Scan(&folder.ID, &folder.ProductID, &folder.Name, &folder.Position, &folder.Access, &folder.ViewOnly, &owner, &mode)
	if errors.Is(err, pgx.ErrNoRows) {
		return folder, uuid.Nil, uuid.Nil, "", errFileNotFound
	}
	return folder, folder.ProductID, owner, mode, err
}

func (s *DataRoomService) lockOwner(ctx context.Context, tx pgx.Tx, ownerID, productID uuid.UUID) (string, error) {
	owner, _, err := repos.LockProductOwner(ctx, tx, productID)
	if errors.Is(err, repos.ErrNotFound) || (err == nil && owner != ownerID) {
		return "", errRoomNotFound
	}
	if err != nil {
		return "", err
	}
	var mode string
	if err := tx.QueryRow(ctx, `SELECT nda_mode FROM products WHERE id = $1`, productID).Scan(&mode); err != nil {
		return "", err
	}
	return mode, repos.EnsureDataRoomFolders(ctx, tx, productID)
}

func (s *DataRoomService) checkAccessAllowed(ctx context.Context, tx pgx.Tx, productID uuid.UUID, accessLevel string) error {
	if accessLevel != models.AccessNDA {
		return nil
	}
	_, mode, err := repos.ProductNDAMode(ctx, tx, productID)
	if err != nil {
		return err
	}
	if mode == models.NDANone || mode == "" {
		return apierr.Validation("Turn on an NDA before a folder can use NDA access. Buyers have nothing to sign otherwise.")
	}
	return nil
}

func (s *DataRoomService) mutate(ctx context.Context, userID uuid.UUID) error {
	return requireVerifiedEmail(ctx, s.pool, userID)
}

func (s *DataRoomService) put(ctx context.Context, key string, data []byte, mime string) error {
	if s.blobs == nil {
		return apierr.Unavailable("File storage isn't configured.")
	}
	return storageErr(s.blobs.Put(ctx, key, data, mime))
}

func (s *DataRoomService) discard(ctx context.Context, keys []string) {
	if s.blobs == nil {
		return
	}
	for _, k := range keys {
		_ = s.blobs.Delete(ctx, k)
	}
}

// DiscardProduct removes a deleted product's objects. Missing objects are ignored.
func (s *DataRoomService) DiscardProduct(ctx context.Context, keys []string) {
	s.discard(ctx, keys)
}

func storageErr(err error) error {
	if err == nil || errors.Is(err, storage.ErrNotFound) {
		return err
	}
	msg := err.Error()
	if strings.Contains(msg, "set S3_") || strings.Contains(msg, "driver must") || strings.Contains(msg, "S3 endpoint") || strings.Contains(msg, "settings are missing") {
		return apierr.Unavailable("File storage isn't configured. An admin can set it in the integrations portal.")
	}
	return err
}

func sniffed(data []byte) (string, error) {
	if len(data) > models.MaxDataRoomBytes {
		return "", apierr.Validation("Files must be 50 MB or smaller.")
	}
	mime, ok := filetype.Sniff(data)
	if !ok {
		return "", apierr.Validation("Use a PDF, image, CSV, Excel, Word, text or zip file.")
	}
	return mime, nil
}

func newFile(id, productID, folderID uuid.UUID, name, mime string, data []byte, key string, by uuid.UUID) repos.NewDataRoomFile {
	sum := sha256.Sum256(data)
	return repos.NewDataRoomFile{
		ID: id, ProductID: productID, FolderID: folderID, Name: name, Mime: mime,
		Size: int64(len(data)), StorageKey: key, SHA256: sum[:], UploadedBy: by,
	}
}

func objectKey(productID, fileID uuid.UUID) string {
	return productID.String() + "/" + fileID.String()
}

func cleanFolder(name, access string, withAccess bool) (string, string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if err := checkLen("Folder name", name, 1, 80); err != nil {
		return "", "", err
	}
	if !withAccess || access == "" {
		access = models.AccessSellerOnly
	}
	if !models.Valid(access, models.DataRoomAccessLevels) {
		return "", "", apierr.Validation("Choose who can see this folder.")
	}
	return name, access, nil
}

func cleanFileName(name, mime string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < 32 || r == 0x7f {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		name = "file"
	}
	if utf8.RuneCountInString(name) > 200 {
		r := []rune(name)
		name = string(r[:200])
	}
	_ = mime
	return name
}

func folderOwned(ctx context.Context, tx pgx.Tx, productID, folderID uuid.UUID) (repos.DataRoomFolderRow, error) {
	folders, err := repos.DataRoomFolders(ctx, tx, productID)
	if err != nil {
		return repos.DataRoomFolderRow{}, err
	}
	for _, f := range folders {
		if f.ID == folderID {
			return f, nil
		}
	}
	return repos.DataRoomFolderRow{}, errRoomNotFound
}

func folderCount(ctx context.Context, tx pgx.Tx, productID uuid.UUID) (int, error) {
	folders, err := repos.DataRoomFolders(ctx, tx, productID)
	return len(folders), err
}

func folderIDs(folders []repos.DataRoomFolderRow) []uuid.UUID {
	out := make([]uuid.UUID, len(folders))
	for i, f := range folders {
		out[i] = f.ID
	}
	return out
}

func sameIDs(a, b []uuid.UUID) bool {
	if len(a) != len(b) {
		return false
	}
	left, right := slices.Clone(a), slices.Clone(b)
	slices.SortFunc(left, func(x, y uuid.UUID) int { return slices.Compare(x[:], y[:]) })
	slices.SortFunc(right, func(x, y uuid.UUID) int { return slices.Compare(x[:], y[:]) })
	return slices.Equal(left, right)
}

func uniqueIDs(ids []uuid.UUID) []uuid.UUID {
	seen := map[uuid.UUID]bool{}
	var out []uuid.UUID
	for _, id := range ids {
		if id == uuid.Nil || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}
