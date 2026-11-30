package employee

import "context"

type Filter struct {
	FactoryID *string
	// FactoryIDs limits results to authorized factories. Nil allows all;
	// an empty non-nil slice allows none. It intersects with FactoryID.
	FactoryIDs []string
	Status     *Status
	ShiftCode  string
	Query      string
	Cursor     string
	Limit      int
}

type Page struct {
	Items      []Employee
	NextCursor *string
}

type Repository interface {
	Create(ctx context.Context, employee *Employee) error
	FindByID(ctx context.Context, id string) (*Employee, error)
	FindByCode(ctx context.Context, code string) (*Employee, error)
	Search(ctx context.Context, filter Filter) (*Page, error)
	// Update checks expectedVersion and advances Version and UpdatedAt atomically.
	Update(ctx context.Context, employee *Employee, expectedVersion int) error
}
