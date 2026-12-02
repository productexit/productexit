package models

import (
	"time"

	"github.com/google/uuid"
)

// BuyerProSeat is the right a seat add-on grants: catalog entries with
// metadata.grants = "buyer_pro_seat" add metadata.seats (default 1) seats to
// the buyer's team while the owner's own Pro membership is active.
const BuyerProSeat = "buyer_pro_seat"

// Team roles as GET /me/team reports them.
const (
	TeamRoleNone   = "none"
	TeamRoleOwner  = "owner"
	TeamRoleMember = "member"
)

// TeamMember is one person on a buyer team. Active is false for a member beyond
// the seats the owner currently pays for (the latest to join lose access first).
type TeamMember struct {
	UserID      uuid.UUID `json:"userId"`
	DisplayName string    `json:"displayName"`
	JoinedAt    time.Time `json:"joinedAt"`
	Active      bool      `json:"active"`
}

// TeamInvite is an open invitation, shown only to the team's owner, who typed
// the address.
type TeamInvite struct {
	ID        uuid.UUID `json:"id"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// TeamState is GET /me/team. An owner sees seats, members and open invites; a
// member sees only who manages the team and whether their seat is active, never
// the owner's billing.
type TeamState struct {
	Role string `json:"role"`
	// ProActive is the owner's own membership (owner and none roles only).
	ProActive bool `json:"proActive"`
	// Seats counts the owner's own seat; 0 while the owner has no active Pro.
	Seats     int          `json:"seats"`
	Used      int          `json:"used"`
	Members   []TeamMember `json:"members"`
	Invites   []TeamInvite `json:"invites"`
	OwnerName string       `json:"ownerName"`
	// Active is the member's own seat (member role only).
	Active   bool       `json:"active"`
	JoinedAt *time.Time `json:"joinedAt"`
}
