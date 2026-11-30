package device

import (
	"context"
	"time"
)

type Repository interface {
	Create(ctx context.Context, device *Device) error
	FindByID(ctx context.Context, id string) (*Device, error)
	FindByEmployeeID(ctx context.Context, employeeID string) ([]Device, error)
	FindActiveByEmployeeID(ctx context.Context, employeeID string) (*Device, error)
	Revoke(ctx context.Context, id string, reason string, revokedAt time.Time) error
}
