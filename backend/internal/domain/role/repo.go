package role

import "context"

// Repository reads system roles managed by migrations.
type Repository interface {
	FindByID(ctx context.Context, id string) (*Role, error)
	FindByCode(ctx context.Context, code string) (*Role, error)
	List(ctx context.Context) ([]Role, error)
}
