package service

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// CodeUserBlocked is returned when either person has blocked the other.
const CodeUserBlocked = "USER_BLOCKED"

// requireNotBlocked refuses new contact between two people when either has
// blocked the other. The answer is the same both ways, so it never says who
// blocked whom. Call it in every path where one member contacts another, inside
// the action's transaction and after its locks: it is a plain read and locks
// nothing. Deals use requireNotBlockedInDeal instead.
func requireNotBlocked(ctx context.Context, db repos.DBTX, a, b uuid.UUID) error {
	blocked, err := repos.Blocked(ctx, db, a, b)
	if err != nil {
		return err
	}
	if blocked {
		return apierr.New(http.StatusForbidden, CodeUserBlocked, "You can't contact this person.")
	}
	return nil
}

// requireNotBlockedInDeal is requireNotBlocked for text one party of a deal
// writes to the other. Open deals go on whoever blocked whom, and so do
// completed ones: support, earnouts and seller notes still run there. A
// cancelled or refunded deal has nothing left to settle, so a block applies.
func requireNotBlockedInDeal(ctx context.Context, db repos.DBTX, dealStatus string, a, b uuid.UUID) error {
	if dealStatus == models.DealCancelled || dealStatus == models.DealRefunded {
		return requireNotBlocked(ctx, db, a, b)
	}
	return nil
}

// BlockService manages the people a member has blocked.
type BlockService struct {
	pool *pgxpool.Pool
}

// NewBlockService creates a BlockService.
func NewBlockService(pool *pgxpool.Pool) *BlockService { return &BlockService{pool: pool} }

// List returns who the user has blocked, newest first. It never says who has
// blocked them.
func (s *BlockService) List(ctx context.Context, userID uuid.UUID) ([]models.BlockedPerson, error) {
	return repos.BlockedPeople(ctx, s.pool, userID)
}

// Block stops new contact between the user and another person. Idempotent. The
// other person isn't told.
func (s *BlockService) Block(ctx context.Context, userID, otherID uuid.UUID) error {
	if userID == otherID {
		return apierr.Validation("You can't block yourself.")
	}
	err := repos.Block(ctx, s.pool, userID, otherID)
	if errors.Is(err, repos.ErrNotFound) {
		return apierr.NotFound("We couldn't find this person. Their account may have been deleted.")
	}
	return err
}

// Unblock lets contact start again, unless the other person has blocked the
// user too. Idempotent.
func (s *BlockService) Unblock(ctx context.Context, userID, otherID uuid.UUID) error {
	return repos.Unblock(ctx, s.pool, userID, otherID)
}
