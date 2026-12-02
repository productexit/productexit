package repos

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

// seatCountSQL is the seats one catalog entry bp gives: metadata.seats, or 1.
const seatCountSQL = `CASE WHEN bp.metadata->>'seats' ~ '^[0-9]{1,4}$' THEN GREATEST((bp.metadata->>'seats')::int, 1) ELSE 1 END`

// teamSeatsSQL is how many seats (the owner's own included) the team owned by
// the user in column owner has: the largest metadata.seats among the owner's
// active Pro plans plus every active seat add-on. It is 0 while the owner has
// no Pro of their own, so add-ons alone give nothing and a lapsed owner's team
// loses its benefits at once (a grace period counts as active).
func teamSeatsSQL(owner string) string {
	own := `e.user_id = ` + owner + ` AND e.subject_type = 'user' AND e.subject_id = ` + owner + ` AND ` + activeEntitlementSQL
	return `(SELECT CASE WHEN plan.n IS NULL THEN 0 ELSE plan.n + COALESCE(extra.n, 0) END
		FROM (SELECT max(` + seatCountSQL + `) AS n FROM entitlements e JOIN billing_products bp ON bp.key = e.product_key
		      WHERE ` + own + ` AND ` + grantsSQL(`'`+models.BuyerPro+`'`) + `) plan,
		     (SELECT sum(` + seatCountSQL + `)::int AS n FROM entitlements e JOIN billing_products bp ON bp.key = e.product_key
		      WHERE ` + own + ` AND ` + grantsSQL(`'`+models.BuyerProSeat+`'`) + `) extra)`
}

// seatRankSQL is a member's place in their team by join order (1 for the
// first). The owner holds seat 0, so a member is covered while rank < seats.
// It expects buyer_team_members aliased as tm.
const seatRankSQL = `(SELECT count(*) FROM buyer_team_members x WHERE x.team_id = tm.team_id
	AND (x.joined_at, x.user_id) <= (tm.joined_at, tm.user_id))`

// teamSeatSQL is true when the user in column user holds a covered seat on a
// team whose owner's membership is active.
func teamSeatSQL(user string) string {
	return `EXISTS (SELECT 1 FROM buyer_team_members tm JOIN buyer_teams t ON t.id = tm.team_id
		WHERE tm.user_id = ` + user + ` AND ` + seatRankSQL + ` < ` + teamSeatsSQL("t.owner_id") + `)`
}

// userRightSQL is true when the user in column user holds the account-wide
// right named by param: their own active entitlement, or, for buyer_pro, a
// covered seat on a team. Use it (not a bare entitlements query) for anything
// that asks whether someone is a Pro buyer.
func userRightSQL(user, param string) string {
	return `(EXISTS (SELECT 1 FROM entitlements e WHERE e.user_id = ` + user + ` AND e.subject_type = 'user'
		AND e.subject_id = ` + user + ` AND ` + grantsSQL(param) + ` AND ` + activeEntitlementSQL + `)
		OR (` + param + ` = '` + models.BuyerPro + `' AND ` + teamSeatSQL(user) + `))`
}

// HasUserRight reports whether the user holds the account-wide right key,
// directly or through a team seat.
func HasUserRight(ctx context.Context, db DBTX, userID uuid.UUID, key string) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT `+userRightSQL("$1::uuid", "$2::text"), userID, key).Scan(&ok)
	return ok, err
}

// TeamSeats is how many seats the user's team has (their own included).
func TeamSeats(ctx context.Context, db DBTX, ownerID uuid.UUID) (int, error) {
	var n int
	err := db.QueryRow(ctx, `SELECT `+teamSeatsSQL("$1::uuid"), ownerID).Scan(&n)
	return n, err
}

// TeamIDByOwner finds the team the user owns. ErrNotFound when there is none.
func TeamIDByOwner(ctx context.Context, db DBTX, ownerID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `SELECT id FROM buyer_teams WHERE owner_id = $1`, ownerID).Scan(&id)
	return id, translate(err)
}

// EnsureTeam returns the owner's team, creating it, and locks it so seat counts
// can't race.
func EnsureTeam(ctx context.Context, db DBTX, ownerID uuid.UUID) (uuid.UUID, error) {
	if _, err := db.Exec(ctx, `INSERT INTO buyer_teams (owner_id) VALUES ($1) ON CONFLICT (owner_id) DO NOTHING`, ownerID); err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	err := db.QueryRow(ctx, `SELECT id FROM buyer_teams WHERE owner_id = $1 FOR UPDATE`, ownerID).Scan(&id)
	return id, err
}

// LockTeam locks a team row and returns its owner.
func LockTeam(ctx context.Context, db DBTX, teamID uuid.UUID) (uuid.UUID, error) {
	var owner uuid.UUID
	err := db.QueryRow(ctx, `SELECT owner_id FROM buyer_teams WHERE id = $1 FOR UPDATE`, teamID).Scan(&owner)
	return owner, translate(err)
}

// TeamMembership is the team the user is a member of.
type TeamMembership struct {
	TeamID   uuid.UUID
	OwnerID  uuid.UUID
	JoinedAt time.Time
	Active   bool
}

// GetTeamMembership finds the team the user belongs to. ErrNotFound when none.
func GetTeamMembership(ctx context.Context, db DBTX, userID uuid.UUID) (TeamMembership, error) {
	var m TeamMembership
	err := db.QueryRow(ctx, `SELECT tm.team_id, t.owner_id, tm.joined_at, `+seatRankSQL+` < `+teamSeatsSQL("t.owner_id")+`
		FROM buyer_team_members tm JOIN buyer_teams t ON t.id = tm.team_id WHERE tm.user_id = $1`, userID).
		Scan(&m.TeamID, &m.OwnerID, &m.JoinedAt, &m.Active)
	return m, translate(err)
}

// ListTeamMembers returns a team's members in join order, each marked active
// while their seat is covered.
func ListTeamMembers(ctx context.Context, db DBTX, teamID uuid.UUID) ([]models.TeamMember, error) {
	rows, err := db.Query(ctx, `SELECT tm.user_id, u.display_name, tm.joined_at, `+seatRankSQL+` < `+teamSeatsSQL("t.owner_id")+`
		FROM buyer_team_members tm JOIN buyer_teams t ON t.id = tm.team_id JOIN users u ON u.id = tm.user_id
		WHERE tm.team_id = $1 ORDER BY tm.joined_at, tm.user_id`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.TeamMember{}
	for rows.Next() {
		var m models.TeamMember
		if err := rows.Scan(&m.UserID, &m.DisplayName, &m.JoinedAt, &m.Active); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// openInviteSQL is true for an invitation that can still be accepted. It
// expects buyer_team_invites aliased as i.
const openInviteSQL = `i.accepted_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > now()`

// ListTeamInvites returns a team's open invitations, newest first.
func ListTeamInvites(ctx context.Context, db DBTX, teamID uuid.UUID) ([]models.TeamInvite, error) {
	rows, err := db.Query(ctx, `SELECT i.id, i.email, i.created_at, i.expires_at FROM buyer_team_invites i
		WHERE i.team_id = $1 AND `+openInviteSQL+` ORDER BY i.created_at DESC`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.TeamInvite{}
	for rows.Next() {
		var i models.TeamInvite
		if err := rows.Scan(&i.ID, &i.Email, &i.CreatedAt, &i.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// TeamSeatsUsed counts members plus open invitations.
func TeamSeatsUsed(ctx context.Context, db DBTX, teamID uuid.UUID) (members, invites int, err error) {
	err = db.QueryRow(ctx, `SELECT (SELECT count(*)::int FROM buyer_team_members WHERE team_id = $1),
		(SELECT count(*)::int FROM buyer_team_invites i WHERE i.team_id = $1 AND `+openInviteSQL+`)`, teamID).Scan(&members, &invites)
	return members, invites, err
}

// TeamHasMemberEmail reports whether someone with this address is on the team.
func TeamHasMemberEmail(ctx context.Context, db DBTX, teamID uuid.UUID, email string) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM buyer_team_members tm JOIN users u ON u.id = tm.user_id
		WHERE tm.team_id = $1 AND lower(u.email) = $2)`, teamID, email).Scan(&ok)
	return ok, err
}

// RevokeTeamInvitesTo cancels every unused invitation to the address (their
// links stop working), so a new one can replace them.
func RevokeTeamInvitesTo(ctx context.Context, db DBTX, teamID uuid.UUID, email string) error {
	_, err := db.Exec(ctx, `UPDATE buyer_team_invites SET revoked_at = now()
		WHERE team_id = $1 AND email = $2 AND accepted_at IS NULL AND revoked_at IS NULL`, teamID, email)
	return err
}

// CreateTeamInvite stores an invitation. Revoke earlier ones to the address first.
func CreateTeamInvite(ctx context.Context, db DBTX, teamID, invitedBy uuid.UUID, email, tokenHash string, expiresAt time.Time) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `INSERT INTO buyer_team_invites (team_id, email, token_hash, invited_by, expires_at)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`, teamID, email, tokenHash, invitedBy, expiresAt).Scan(&id)
	return id, err
}

// RevokeTeamInvite cancels an open invitation. It reports false when there was
// no open one with that id on the team.
func RevokeTeamInvite(ctx context.Context, db DBTX, teamID, inviteID uuid.UUID) (bool, error) {
	tag, err := db.Exec(ctx, `UPDATE buyer_team_invites SET revoked_at = now()
		WHERE id = $1 AND team_id = $2 AND accepted_at IS NULL AND revoked_at IS NULL`, inviteID, teamID)
	return tag.RowsAffected() == 1, err
}

// TeamInviteRow is an invitation found by its token.
type TeamInviteRow struct {
	ID        uuid.UUID
	TeamID    uuid.UUID
	Email     string
	ExpiresAt time.Time
	Open      bool
}

// LockTeamInviteByHash finds and locks an invitation by its token hash.
func LockTeamInviteByHash(ctx context.Context, db DBTX, tokenHash string) (TeamInviteRow, error) {
	var r TeamInviteRow
	err := db.QueryRow(ctx, `SELECT i.id, i.team_id, i.email, i.expires_at, `+openInviteSQL+`
		FROM buyer_team_invites i WHERE i.token_hash = $1 FOR UPDATE`, tokenHash).
		Scan(&r.ID, &r.TeamID, &r.Email, &r.ExpiresAt, &r.Open)
	return r, translate(err)
}

// AcceptTeamInvite spends an invitation and adds the user to its team.
func AcceptTeamInvite(ctx context.Context, db DBTX, inviteID, teamID, userID uuid.UUID) error {
	if _, err := db.Exec(ctx, `UPDATE buyer_team_invites SET accepted_at = now(), accepted_by = $2 WHERE id = $1`, inviteID, userID); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `INSERT INTO buyer_team_members (team_id, user_id) VALUES ($1, $2)`, teamID, userID)
	return translate(err)
}

// RemoveTeamMember takes a user off a team. It reports false when they weren't on it.
func RemoveTeamMember(ctx context.Context, db DBTX, teamID, userID uuid.UUID) (bool, error) {
	tag, err := db.Exec(ctx, `DELETE FROM buyer_team_members WHERE team_id = $1 AND user_id = $2`, teamID, userID)
	return tag.RowsAffected() == 1, err
}

// ClearTeams removes the user from any team and dissolves the team they own
// (its members lose the shared benefits and open invitations stop working).
func ClearTeams(ctx context.Context, db DBTX, userID uuid.UUID) error {
	if _, err := db.Exec(ctx, `DELETE FROM buyer_team_members WHERE user_id = $1`, userID); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `DELETE FROM buyer_teams WHERE owner_id = $1`, userID)
	return err
}
