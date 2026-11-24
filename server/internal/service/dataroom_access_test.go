package service

import (
	"testing"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

func TestAccessSees(t *testing.T) {
	folder := uuid.New()
	owner := uuid.New()
	buyer := uuid.New()

	studio := access{userID: owner, ownerID: owner, studio: true, ndaMode: models.NDANone}
	if !studio.sees(folder, models.AccessSellerOnly) {
		t.Fatal("the studio view shows private folders")
	}

	preview := access{userID: owner, ownerID: owner, ndaMode: models.NDABuiltin}
	if preview.sees(folder, models.AccessSellerOnly) {
		t.Fatal("the owner's shared preview hides seller-only folders")
	}
	if !preview.sees(folder, models.AccessNDA) || !preview.sees(folder, models.AccessLOI) {
		t.Fatal("the owner previews shared folders")
	}

	locked := access{userID: buyer, ownerID: owner, ndaMode: models.NDANone, grants: map[uuid.UUID]struct{}{}}
	if locked.sees(folder, models.AccessNDA) {
		t.Fatal("an NDA folder is hidden when the listing has no NDA")
	}
	if locked.sees(folder, models.AccessLOI) || locked.sees(folder, models.AccessSellerOnly) {
		t.Fatal("a stranger sees nothing")
	}

	signed := access{userID: buyer, ownerID: owner, ndaMode: models.NDABuiltin, ndaUnlocked: true, grants: map[uuid.UUID]struct{}{}}
	if !signed.sees(folder, models.AccessNDA) {
		t.Fatal("an approved signer sees NDA folders")
	}
	if signed.sees(folder, models.AccessLOI) {
		t.Fatal("NDA access does not open a diligence folder")
	}

	diligence := access{userID: buyer, ownerID: owner, ndaMode: models.NDABuiltin, ddBuyer: true, grants: map[uuid.UUID]struct{}{}}
	if !diligence.sees(folder, models.AccessLOI) {
		t.Fatal("the diligence buyer sees LOI folders")
	}

	granted := access{userID: buyer, ownerID: owner, ndaMode: models.NDANone, grants: map[uuid.UUID]struct{}{folder: {}}}
	if !granted.sees(folder, models.AccessSellerOnly) {
		t.Fatal("a manual grant opens a private folder")
	}
	if granted.sees(uuid.New(), models.AccessSellerOnly) {
		t.Fatal("a grant is for one folder")
	}
}
