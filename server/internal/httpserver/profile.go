package httpserver

import (
	"io"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/service"
)

func (h *handlers) profileService() (*service.ProfileService, error) {
	if h.deps.Profiles == nil {
		return nil, apierr.Unavailable("Profiles are not configured.")
	}
	return h.deps.Profiles, nil
}

func (h *handlers) updateProfile(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	profiles, err := h.profileService()
	if err != nil {
		return err
	}
	var req struct {
		FirstName string `json:"firstName"`
		LastName  string `json:"lastName"`
		Email     string `json:"email"`
		// CurrentPassword is required only when Email changes.
		CurrentPassword string   `json:"currentPassword"`
		About           string   `json:"about"`
		Expertise       []string `json:"expertise"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := profiles.CheckText(r.Context(), userID, req.FirstName, req.LastName, req.About, req.Expertise); err != nil {
		return err
	}
	// An email change goes through the auth service first: it checks the
	// password, the escrow lock and uniqueness, and sends the confirmation. It
	// refuses an empty address and does nothing for the one they have. Update
	// never writes the address.
	if _, err := h.deps.Auth.ChangeEmail(r.Context(), userID, req.Email, req.CurrentPassword); err != nil {
		return err
	}
	user, err := profiles.Update(r.Context(), userID, req.FirstName, req.LastName, req.About, req.Expertise)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]models.User{"user": user})
	return nil
}

func (h *handlers) uploadAvatar(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	profiles, err := h.profileService()
	if err != nil {
		return err
	}
	const maxAvatar = 2 << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxAvatar+512)
	if err := r.ParseMultipartForm(maxAvatar); err != nil {
		return apierr.Validation("Use a JPEG, PNG, or WebP photo under 2 MB.")
	}
	file, _, err := r.FormFile("photo")
	if err != nil {
		return apierr.Validation("Choose a photo to upload.")
	}
	defer func() { _ = file.Close() }()
	data, err := service.ReadAvatar(file)
	if err != nil {
		return err
	}
	user, err := profiles.SaveAvatar(r.Context(), userID, data)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]models.User{"user": user})
	return nil
}

func (h *handlers) startBackgroundCheck(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	profiles, err := h.profileService()
	if err != nil {
		return err
	}
	var req struct {
		WorkState string `json:"workState"`
		WorkCity  string `json:"workCity"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	user, invitationURL, err := profiles.StartBackgroundCheck(r.Context(), userID, req.WorkState, req.WorkCity)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, struct {
		User          models.User `json:"user"`
		InvitationURL string      `json:"invitationUrl"`
	}{User: user, InvitationURL: invitationURL})
	return nil
}

func (h *handlers) backgroundCheckOffer(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	profiles, err := h.profileService()
	if err != nil {
		return err
	}
	offer, err := profiles.BackgroundCheckOffer(r.Context(), userID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, offer)
	return nil
}

func (h *handlers) publicProfile(w http.ResponseWriter, r *http.Request) {
	profiles, err := h.profileService()
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	id, err := uuidParam(r, "userId")
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	profile, err := profiles.Public(r.Context(), id)
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]models.PublicProfile{"profile": profile})
}

func (h *handlers) profileReviews(w http.ResponseWriter, r *http.Request) {
	profiles, err := h.profileService()
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	id, err := uuidParam(r, "userId")
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	limit := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if limit, err = strconv.Atoi(raw); err != nil || limit < 1 {
			apierr.Write(w, r, apierr.Validation("limit must be a positive number."))
			return
		}
	}
	page, err := profiles.Reviews(r.Context(), id, limit, r.URL.Query().Get("cursor"))
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (h *handlers) avatar(w http.ResponseWriter, r *http.Request) {
	profiles, err := h.profileService()
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	id, err := uuidParam(r, "userId")
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	body, contentType, err := profiles.OpenAvatar(r.Context(), id)
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	serveImage(w, r, body, contentType, "public, max-age=86400", "avatar")
}

func (h *handlers) checkrWebhook(w http.ResponseWriter, r *http.Request) {
	profiles, err := h.profileService()
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		apierr.Write(w, r, apierr.BadRequest("Invalid Checkr event."))
		return
	}
	if err := profiles.HandleCheckrWebhook(r.Context(), body, r.Header.Get("X-Checkr-Signature")); err != nil {
		apierr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}
