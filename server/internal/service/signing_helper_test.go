package service

import (
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/repos"
)

// esigned is a signature with consent to the current wording. It names no
// document; the shown* helpers add the version the API returns to that signer.
func esigned(name string) Signing {
	return Signing{SignedName: name, ElectronicRecordsConsent: true, ConsentVersion: ESignConsentVersion}
}

// shownLOI is a signature on the draft letter as the user sees it now.
func shownLOI(t *testing.T, pool *pgxpool.Pool, userID, dealID uuid.UUID, s Signing) Signing {
	t.Helper()
	d, err := NewDealService(pool).Get(t.Context(), userID, dealID)
	if err != nil || d.LOI == nil {
		t.Fatalf("reading the letter: %v", err)
	}
	s.DocumentHash = d.LOI.DocumentHash
	return s
}

// shownAmendment is a signature on the open exclusivity amendment.
func shownAmendment(t *testing.T, pool *pgxpool.Pool, userID, dealID uuid.UUID, s Signing) Signing {
	t.Helper()
	d, err := NewDealService(pool).Get(t.Context(), userID, dealID)
	if err != nil || d.OpenAmendment == nil {
		t.Fatalf("reading the amendment: %v", err)
	}
	s.DocumentHash = d.OpenAmendment.DocumentHash
	return s
}

// shownAgreement is a signature on a deal agreement's current text. It reads
// the row itself because opening the deal room can repair an empty one.
func shownAgreement(t *testing.T, pool *pgxpool.Pool, dealID uuid.UUID, kind string, s Signing) Signing {
	t.Helper()
	agreements, err := repos.Agreements(t.Context(), pool, dealID)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range agreements {
		if a.Kind == kind {
			s.DocumentHash = documentHash(a.Body)
		}
	}
	return s
}

// shownNote is a signature on the deal's seller note.
func shownNote(t *testing.T, pool *pgxpool.Pool, userID, dealID uuid.UUID, s Signing) Signing {
	t.Helper()
	view, err := NewDealStructuresService(pool, nil).Structures(t.Context(), userID, dealID)
	if err != nil || view.SellerNote == nil {
		t.Fatalf("reading the seller note: %v", err)
	}
	s.DocumentHash = view.SellerNote.DocumentHash
	return s
}

// shownEarnout is a signature on the deal's earnout.
func shownEarnout(t *testing.T, pool *pgxpool.Pool, userID, dealID uuid.UUID, s Signing) Signing {
	t.Helper()
	view, err := NewDealStructuresService(pool, nil).Structures(t.Context(), userID, dealID)
	if err != nil || view.Earnout == nil {
		t.Fatalf("reading the earnout: %v", err)
	}
	s.DocumentHash = view.Earnout.DocumentHash
	return s
}

// shownNDA is a signature on a listing's NDA as ndas shows it.
func shownNDA(t *testing.T, ndas *NDAService, listingID uuid.UUID, s Signing) Signing {
	t.Helper()
	a, err := ndas.Agreement(t.Context(), listingID)
	if err != nil {
		t.Fatalf("reading the NDA: %v", err)
	}
	s.DocumentHash = a.DocumentHash
	return s
}
