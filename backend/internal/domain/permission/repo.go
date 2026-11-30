package permission

import "context"

// Repository reads permissions and role membership managed by migrations.
type Repository interface {
	FindByID(ctx context.Context, id string) (*Permission, error)
	FindByCode(ctx context.Context, code string) (*Permission, error)
	FindByRoleID(ctx context.Context, roleID string) ([]Permission, error)
	List(ctx context.Context) ([]Permission, error)
}
