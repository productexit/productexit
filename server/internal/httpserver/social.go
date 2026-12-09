package httpserver

import (
	"net/http"

	"github.com/google/uuid"
)

// adminSocialPosts is /admin/social: the auto-post setting, each network's
// state and recent posts. Staff can read it.
func (h *handlers) adminSocialPosts(w http.ResponseWriter, r *http.Request, _ uuid.UUID) error {
	view, err := h.deps.Social.AdminView(r.Context(), r.URL.Query().Get("status"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, view)
	return nil
}

func (h *handlers) adminRetrySocialPost(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	postID, err := uuidParam(r, "postId")
	if err != nil {
		return err
	}
	if err := h.deps.Social.Retry(r.Context(), actorID, postID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) adminDeleteSocialPost(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	postID, err := uuidParam(r, "postId")
	if err != nil {
		return err
	}
	if err := h.deps.Social.Delete(r.Context(), actorID, postID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
