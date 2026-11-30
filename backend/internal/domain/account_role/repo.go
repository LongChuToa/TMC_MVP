package accountrole

import (
	"context"
	"time"
)

type Repository interface {
	Create(ctx context.Context, grant *AccountRole) error
	FindByID(ctx context.Context, id string) (*AccountRole, error)
	FindByAccountID(ctx context.Context, accountID string) ([]AccountRole, error)
	Revoke(ctx context.Context, id string, revokedBy string, revokedAt time.Time) error
	// HasPermission checks live grants and account/employee status. A nil
	// factoryID matches global grants only; a factory also matches global grants.
	HasPermission(ctx context.Context, accountID string, permissionCode string, factoryID *string) (bool, error)
}

type PermissionReader interface {
	PermissionScope(ctx context.Context, accountID, permissionCode string) (PermissionScope, error)
}
