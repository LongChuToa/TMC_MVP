package emergencytoken

import (
	"context"
	"time"
)

type Repository interface {
	CreateBatch(ctx context.Context, tokens []EmergencyToken) error
	FindByHash(ctx context.Context, tokenHash []byte) (*EmergencyToken, error)
	FindLiveByEmployeeID(ctx context.Context, employeeID string, at time.Time) ([]EmergencyToken, error)
	MarkUsed(ctx context.Context, id string, factoryID string, usedAt time.Time) error
	RevokeByCredentialID(ctx context.Context, credentialID string, revokedAt time.Time) error
}
