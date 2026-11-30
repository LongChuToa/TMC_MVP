package usecase

import (
	"context"

	"TMC_MVP/internal/domain/fault"
)

func Authorized(ctx context.Context, transactions UnitOfWork, accountID string, fn func(Repositories, Actor) error) error {
	if !ValidUUID(accountID) {
		return fault.Unauthenticated
	}
	return transactions.Within(ctx, func(r Repositories) error {
		employeeID, err := r.Access.UsableEmployeeID(ctx, accountID)
		if err != nil {
			return err
		}
		return fn(r, Actor{AccountID: accountID, EmployeeID: employeeID})
	})
}
func Require(ctx context.Context, checker PermissionChecker, actor Actor, permission string, factoryID *string) error {
	allowed, err := checker.HasPermission(ctx, actor.AccountID, permission, factoryID)
	if err != nil {
		return err
	}
	if !allowed {
		return fault.Denied
	}
	return nil
}
