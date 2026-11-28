package qrcredential

import (
	"context"
	"time"
)

type Repository interface {
	Create(ctx context.Context, credential *QRCredential) error
	FindByID(ctx context.Context, id string) (*QRCredential, error)
	FindByKeyID(ctx context.Context, keyID string) (*QRCredential, error)
	FindActiveByEmployeeID(ctx context.Context, employeeID string) (*QRCredential, error)
	MarkRotated(ctx context.Context, id string, rotatedAt time.Time) error
	Revoke(ctx context.Context, id string, reason string, revokedAt time.Time) error
}
