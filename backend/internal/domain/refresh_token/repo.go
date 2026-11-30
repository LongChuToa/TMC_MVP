package refreshtoken

import (
	"context"
	"time"
)

type Repository interface {
	Create(ctx context.Context, token *RefreshToken) error
	FindByHash(ctx context.Context, tokenHash []byte) (*RefreshToken, error)
	MarkRotated(ctx context.Context, id string, replacedBy string, rotatedAt time.Time) error
	RevokeFamily(ctx context.Context, familyID string, reason RevokeReason, revokedAt time.Time) error
	RevokeByAccountID(ctx context.Context, accountID string, reason RevokeReason, revokedAt time.Time) error
}
