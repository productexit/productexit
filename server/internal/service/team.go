package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/auth"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/mailer"
	"github.com/productexit/productexit/server/internal/metrics"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/safego"
)

// Team error codes.
const (
	CodeTeamFull          = "TEAM_FULL"
	CodeTeamInviteInvalid = "TEAM_INVITE_INVALID"
	CodeTeamInviteEmail   = "TEAM_INVITE_EMAIL_MISMATCH"
	CodeTeamAlreadyMember = "TEAM_ALREADY_MEMBER"
)

// teamInviteTTL is how long an invitation link works.
const teamInviteTTL = 7 * 24 * time.Hour

const teamPath = "/account/team"

// TeamService manages team seats on the Pro buyer membership. The owner pays;
// members share its benefits (isMember counts a covered seat) and nothing else:
// their offers, NDAs, watchlists and saved searches stay their own, and they
// never see the owner's billing.
type TeamService struct {
	pool   *pgxpool.Pool
	logger *slog.Logger
	mailer *mailer.Mailer
	origin string
	mailWG sync.WaitGroup // in-flight invitation emails (tests wait on it)
}

// NewTeamService creates a TeamService. With a nil mailer invitations are
// stored but not emailed.
func NewTeamService(pool *pgxpool.Pool, logger *slog.Logger, m *mailer.Mailer, publicOrigin string) *TeamService {
	if logger == nil {
		logger = slog.Default()
	}
	return &TeamService{pool: pool, logger: logger, mailer: m, origin: strings.TrimRight(publicOrigin, "/")}
}

func ownsPro(ctx context.Context, db repos.DBTX, userID uuid.UUID) (bool, error) {
	return repos.HasEntitlement(ctx, db, userID, models.BuyerPro, models.SubjectUser, userID)
}

// State is GET /me/team.
func (s *TeamService) State(ctx context.Context, userID uuid.UUID) (models.TeamState, error) {
	out := models.TeamState{Role: models.TeamRoleNone, Members: []models.TeamMember{}, Invites: []models.TeamInvite{}}
	m, err := repos.GetTeamMembership(ctx, s.pool, userID)
	if err == nil {
		owner, err := repos.GetUserByID(ctx, s.pool, m.OwnerID)
		if err != nil {
			return out, err
		}
		joined := m.JoinedAt
		out.Role, out.OwnerName, out.Active, out.JoinedAt = models.TeamRoleMember, owner.DisplayName, m.Active, &joined
		return out, nil
	} else if !errors.Is(err, repos.ErrNotFound) {
		return out, err
	}
	if out.ProActive, err = ownsPro(ctx, s.pool, userID); err != nil {
		return out, err
	}
	if out.Seats, err = repos.TeamSeats(ctx, s.pool, userID); err != nil {
		return out, err
	}
	teamID, err := repos.TeamIDByOwner(ctx, s.pool, userID)
	if errors.Is(err, repos.ErrNotFound) {
		out.Used = 1
		return out, nil
	} else if err != nil {
		return out, err
	}
	if out.Members, err = repos.ListTeamMembers(ctx, s.pool, teamID); err != nil {
		return out, err
	}
	if out.Invites, err = repos.ListTeamInvites(ctx, s.pool, teamID); err != nil {
		return out, err
	}
	out.Used = 1 + len(out.Members) + len(out.Invites)
	if len(out.Members) > 0 || len(out.Invites) > 0 {
		out.Role = models.TeamRoleOwner
	}
	return out, nil
}

// Invite emails a single-use link to join the owner's team. The owner needs
// their own active Pro membership and a free seat; pending invitations hold a
// seat until they are accepted, revoked or expire.
func (s *TeamService) Invite(ctx context.Context, ownerID uuid.UUID, rawEmail string) (models.TeamInvite, error) {
	email, err := NormalizeNewsletterEmail(rawEmail)
	if err != nil {
		return models.TeamInvite{}, err
	}
	if err := requireVerifiedEmail(ctx, s.pool, ownerID); err != nil {
		return models.TeamInvite{}, err
	}
	owner, err := repos.GetUserByID(ctx, s.pool, ownerID)
	if err != nil {
		return models.TeamInvite{}, err
	}
	if strings.EqualFold(owner.Email, email) {
		return models.TeamInvite{}, apierr.Validation("That's your own address. Invite someone else.")
	}
	raw, hash, err := auth.NewRefreshToken()
	if err != nil {
		return models.TeamInvite{}, err
	}
	var invite models.TeamInvite
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := repos.GetTeamMembership(ctx, tx, ownerID); err == nil {
			return apierr.Conflict("You're on someone else's team. Leave it before inviting people to your own.")
		} else if !errors.Is(err, repos.ErrNotFound) {
			return err
		}
		if ok, err := ownsPro(ctx, tx, ownerID); err != nil {
			return err
		} else if !ok {
			return membershipRequired("Team seats come with a Pro buyer membership.")
		}
		teamID, err := repos.EnsureTeam(ctx, tx, ownerID)
		if err != nil {
			return err
		}
		if onTeam, err := repos.TeamHasMemberEmail(ctx, tx, teamID, email); err != nil {
			return err
		} else if onTeam {
			return apierr.New(http.StatusConflict, CodeTeamAlreadyMember, "That person is already on your team.")
		}
		// A new link to the same address replaces the old one, so it doesn't take a second seat.
		if err := repos.RevokeTeamInvitesTo(ctx, tx, teamID, email); err != nil {
			return err
		}
		seats, err := repos.TeamSeats(ctx, tx, ownerID)
		if err != nil {
			return err
		}
		members, invites, err := repos.TeamSeatsUsed(ctx, tx, teamID)
		if err != nil {
			return err
		}
		if 1+members+invites >= seats {
			return apierr.New(http.StatusConflict, CodeTeamFull, "Every seat on your team is taken. Add seats or remove someone first.")
		}
		expires := time.Now().Add(teamInviteTTL)
		id, err := repos.CreateTeamInvite(ctx, tx, teamID, ownerID, email, hash, expires)
		if err != nil {
			return err
		}
		invite = models.TeamInvite{ID: id, Email: email, CreatedAt: time.Now(), ExpiresAt: expires}
		return repos.AddAudit(ctx, tx, ownerID, "team.invite_sent", "buyer_team", teamID, map[string]any{"inviteId": id})
	})
	if err != nil {
		return models.TeamInvite{}, err
	}
	s.sendInvitation(ctx, email, owner.DisplayName, s.origin+"/team/join?token="+url.QueryEscape(raw))
	return invite, nil
}

// sendInvitation emails the link in the background. It holds a secret, so it
// is sent directly rather than through the outbox.
func (s *TeamService) sendInvitation(ctx context.Context, email, inviter, link string) {
	if s.mailer == nil {
		return
	}
	ctx = context.WithoutCancel(ctx)
	s.mailWG.Add(1)
	safego.Go(ctx, "team invitation email", func() {
		defer s.mailWG.Done()
		if skip, err := skipSuppressed(ctx, s.pool, email, emailtpl.TeamInvitation); err != nil {
			metrics.Fail(ctx, fmt.Errorf("team invitation email: %w", err))
			s.logger.ErrorContext(ctx, "team invitation email failed", "err", err)
			return
		} else if skip {
			logSkippedSuppressed(ctx, emailtpl.TeamInvitation, uuid.Nil)
			return
		}
		subject, body, err := renderEmail(ctx, s.pool, emailtpl.TeamInvitation, map[string]string{
			"Inviter": inviter, "URL": link, "Days": strconv.Itoa(int(teamInviteTTL / (24 * time.Hour))),
		})
		if err == nil {
			err = s.mailer.Send(ctx, email, subject, body)
		}
		if err != nil {
			metrics.Fail(ctx, fmt.Errorf("team invitation email: %w", err))
			s.logger.ErrorContext(ctx, "team invitation email failed", "err", err)
		}
	})
}

// RevokeInvite cancels an open invitation; its link stops working.
func (s *TeamService) RevokeInvite(ctx context.Context, ownerID, inviteID uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		teamID, err := repos.TeamIDByOwner(ctx, tx, ownerID)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.NotFound("Invitation not found.")
		} else if err != nil {
			return err
		}
		ok, err := repos.RevokeTeamInvite(ctx, tx, teamID, inviteID)
		if err != nil {
			return err
		}
		if !ok {
			return apierr.NotFound("Invitation not found.")
		}
		return repos.AddAudit(ctx, tx, ownerID, "team.invite_revoked", "buyer_team", teamID, map[string]any{"inviteId": inviteID})
	})
}

// Accept spends an invitation link and puts the signed-in user on the team.
// Their account must have a confirmed email equal to the invited address; a
// mismatch leaves the link unused.
func (s *TeamService) Accept(ctx context.Context, userID uuid.UUID, token string) (models.TeamState, error) {
	invalid := apierr.New(http.StatusBadRequest, CodeTeamInviteInvalid, "This invitation is invalid, already used or expired. Ask for a new one.")
	if token == "" {
		return models.TeamState{}, invalid
	}
	if err := requireVerifiedEmail(ctx, s.pool, userID); err != nil {
		return models.TeamState{}, err
	}
	user, err := repos.GetUserByID(ctx, s.pool, userID)
	if err != nil {
		return models.TeamState{}, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		inv, err := repos.LockTeamInviteByHash(ctx, tx, auth.HashRefreshToken(token))
		if errors.Is(err, repos.ErrNotFound) {
			return invalid
		} else if err != nil {
			return err
		}
		if !inv.Open {
			return invalid
		}
		if !strings.EqualFold(strings.TrimSpace(user.Email), inv.Email) {
			return apierr.New(http.StatusForbidden, CodeTeamInviteEmail,
				"This invitation was sent to a different email address. Sign in with that address to accept it.")
		}
		ownerID, err := repos.LockTeam(ctx, tx, inv.TeamID)
		if err != nil {
			return err
		}
		if ownerID == userID {
			return apierr.Conflict("You manage this team.")
		}
		if _, err := repos.GetTeamMembership(ctx, tx, userID); err == nil {
			return apierr.New(http.StatusConflict, CodeTeamAlreadyMember, "You're already on a team. Leave it before joining another.")
		} else if !errors.Is(err, repos.ErrNotFound) {
			return err
		}
		if ownTeam, err := repos.TeamIDByOwner(ctx, tx, userID); err == nil {
			members, invites, err := repos.TeamSeatsUsed(ctx, tx, ownTeam)
			if err != nil {
				return err
			}
			if members+invites > 0 {
				return apierr.Conflict("You manage a team of your own. Remove its members and invitations before joining another.")
			}
		} else if !errors.Is(err, repos.ErrNotFound) {
			return err
		}
		seats, err := repos.TeamSeats(ctx, tx, ownerID)
		if err != nil {
			return err
		}
		members, _, err := repos.TeamSeatsUsed(ctx, tx, inv.TeamID)
		if err != nil {
			return err
		}
		if 1+members >= seats {
			return apierr.New(http.StatusConflict, CodeTeamFull, "This team has no free seat right now. Ask the person who invited you.")
		}
		if err := repos.AcceptTeamInvite(ctx, tx, inv.ID, inv.TeamID, userID); err != nil {
			return err
		}
		if err := repos.AddAudit(ctx, tx, userID, "team.joined", "buyer_team", inv.TeamID, map[string]any{"inviteId": inv.ID}); err != nil {
			return err
		}
		return enqueue(ctx, tx, notice{
			userID: ownerID, key: emailtpl.TeamMemberJoined, dedupe: inv.ID.String(), path: teamPath,
			title: user.DisplayName + " joined your team", body: "They now share your Pro buyer membership.",
			data: map[string]string{"Member": user.DisplayName},
		})
	})
	if err != nil {
		return models.TeamState{}, err
	}
	return s.State(ctx, userID)
}

// RemoveMember takes someone off the owner's team. Their access ends at once.
func (s *TeamService) RemoveMember(ctx context.Context, ownerID, memberID uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		teamID, err := repos.TeamIDByOwner(ctx, tx, ownerID)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.NotFound("Member not found.")
		} else if err != nil {
			return err
		}
		ok, err := repos.RemoveTeamMember(ctx, tx, teamID, memberID)
		if err != nil {
			return err
		}
		if !ok {
			return apierr.NotFound("Member not found.")
		}
		owner, err := repos.GetUserByID(ctx, tx, ownerID)
		if err != nil {
			return err
		}
		if err := repos.AddAudit(ctx, tx, ownerID, "team.member_removed", "buyer_team", teamID, map[string]any{"userId": memberID}); err != nil {
			return err
		}
		return enqueue(ctx, tx, notice{
			userID: memberID, key: emailtpl.TeamMemberRemoved, dedupe: teamID.String() + ":" + strconv.FormatInt(time.Now().UnixNano(), 36),
			path: "/pricing", title: "You're no longer on " + owner.DisplayName + "'s team",
			body: "The Pro buyer benefits it shared with you have ended.",
			data: map[string]string{"Owner": owner.DisplayName},
		})
	})
}

// Leave takes the signed-in member off their team.
func (s *TeamService) Leave(ctx context.Context, userID uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		m, err := repos.GetTeamMembership(ctx, tx, userID)
		if errors.Is(err, repos.ErrNotFound) {
			return apierr.NotFound("You're not on a team.")
		} else if err != nil {
			return err
		}
		if _, err := repos.RemoveTeamMember(ctx, tx, m.TeamID, userID); err != nil {
			return err
		}
		user, err := repos.GetUserByID(ctx, tx, userID)
		if err != nil {
			return err
		}
		if err := repos.AddAudit(ctx, tx, userID, "team.left", "buyer_team", m.TeamID, map[string]any{}); err != nil {
			return err
		}
		return enqueue(ctx, tx, notice{
			userID: m.OwnerID, key: emailtpl.TeamMemberLeft, dedupe: m.TeamID.String() + ":" + userID.String() + ":" + strconv.FormatInt(time.Now().UnixNano(), 36),
			path: teamPath, title: user.DisplayName + " left your team", body: "Their seat is free again.",
			data: map[string]string{"Member": user.DisplayName},
		})
	})
}
