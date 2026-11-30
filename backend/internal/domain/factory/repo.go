package factory

import "context"

// Repository reads factory reference data managed by migrations.
type Repository interface {
	FindByID(ctx context.Context, id string) (*Factory, error)
	FindByCode(ctx context.Context, code string) (*Factory, error)
	List(ctx context.Context) ([]Factory, error)
}
