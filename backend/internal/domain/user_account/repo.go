package useraccount

import "context"

type Repository interface {
	Create(ctx context.Context, account *UserAccount) error
	FindByID(ctx context.Context, id string) (*UserAccount, error)
	FindByEmployeeID(ctx context.Context, employeeID string) (*UserAccount, error)
	FindByUsername(ctx context.Context, username string) (*UserAccount, error)
	// Update checks expectedVersion and advances Version and UpdatedAt atomically.
	Update(ctx context.Context, account *UserAccount, expectedVersion int) error
}
