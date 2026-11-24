package httpserver

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/service"
)

func (h *handlers) watchListing(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "listingId")
	if err != nil {
		return err
	}
	if err := h.deps.Watch.Watch(r.Context(), userID, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) unwatchListing(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "listingId")
	if err != nil {
		return err
	}
	if err := h.deps.Watch.Unwatch(r.Context(), userID, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) watchlist(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	listings, err := h.deps.Watch.Watchlist(r.Context(), userID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"listings": listings})
	return nil
}

func (h *handlers) savedSearches(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	searches, err := h.deps.Watch.SavedSearches(r.Context(), userID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"searches": searches})
	return nil
}

func (h *handlers) saveSearch(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	var in service.SaveSearchInput
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	s, err := h.deps.Watch.SaveSearch(r.Context(), userID, in)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, map[string]any{"search": s})
	return nil
}

func (h *handlers) updateSearch(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "searchId")
	if err != nil {
		return err
	}
	var in service.UpdateSearchInput
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	s, err := h.deps.Watch.UpdateSearch(r.Context(), userID, id, in)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"search": s})
	return nil
}

func (h *handlers) deleteSearch(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	id, err := uuidParam(r, "searchId")
	if err != nil {
		return err
	}
	if err := h.deps.Watch.DeleteSearch(r.Context(), userID, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
