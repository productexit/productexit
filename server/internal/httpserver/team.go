package httpserver

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/service"
)

// ---- team seats on the Pro buyer membership ------------------------------

// teamRoutes are mounted inside the authenticated group.
func (h *handlers) teamRoutes(r chi.Router) {
	r.Get("/me/team", withUser(h.myTeam))
	r.With(h.limitUser("team_invite_user")).Post("/me/team/invites", withUser(h.inviteToTeam))
	r.Delete("/me/team/invites/{inviteId}", withUser(h.revokeTeamInvite))
	r.Delete("/me/team/members/{memberId}", withUser(h.removeTeamMember))
	r.Post("/me/team/leave", withUser(h.leaveTeam))
	r.With(h.limitUser("team_accept_user")).Post("/team-invites/accept", withUser(h.acceptTeamInvite))
}

func (h *handlers) teamService() (*service.TeamService, error) {
	if h.deps.Teams == nil {
		return nil, apierr.Unavailable("Teams are not configured.")
	}
	return h.deps.Teams, nil
}

func (h *handlers) myTeam(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	svc, err := h.teamService()
	if err != nil {
		return err
	}
	state, err := svc.State(r.Context(), userID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]models.TeamState{"team": state})
	return nil
}

func (h *handlers) inviteToTeam(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	var in struct {
		Email string `json:"email"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	svc, err := h.teamService()
	if err != nil {
		return err
	}
	invite, err := svc.Invite(r.Context(), userID, in.Email)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, map[string]models.TeamInvite{"invite": invite})
	return nil
}

func (h *handlers) revokeTeamInvite(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	inviteID, err := uuidParam(r, "inviteId")
	if err != nil {
		return err
	}
	svc, err := h.teamService()
	if err != nil {
		return err
	}
	if err := svc.RevokeInvite(r.Context(), userID, inviteID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) removeTeamMember(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	memberID, err := uuidParam(r, "memberId")
	if err != nil {
		return err
	}
	svc, err := h.teamService()
	if err != nil {
		return err
	}
	if err := svc.RemoveMember(r.Context(), userID, memberID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) leaveTeam(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	svc, err := h.teamService()
	if err != nil {
		return err
	}
	if err := svc.Leave(r.Context(), userID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) acceptTeamInvite(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	var in struct {
		Token string `json:"token"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	svc, err := h.teamService()
	if err != nil {
		return err
	}
	state, err := svc.Accept(r.Context(), userID, in.Token)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]models.TeamState{"team": state})
	return nil
}
