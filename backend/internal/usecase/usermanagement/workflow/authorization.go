package workflow

import (
	"TMC_MVP/internal/domain/fault"
	"TMC_MVP/internal/usecase/usermanagement/model"
	"TMC_MVP/internal/usecase/usermanagement/policy"
	"TMC_MVP/internal/usecase/usermanagement/port"
	"context"
)

func Authorized(ctx context.Context, transactions port.UnitOfWork, accountID string, fn func(port.Repositories, model.Actor) error) error {
	if !policy.ValidUUID(accountID) {
		return fault.Unauthenticated
	}
	return transactions.Within(ctx, func(r port.Repositories) error {
		employeeID, err := r.Access.UsableEmployeeID(ctx, accountID)
		if err != nil {
			return err
		}
		return fn(r, model.Actor{AccountID: accountID, EmployeeID: employeeID})
	})
}
func Require(ctx context.Context, checker port.PermissionChecker, actor model.Actor, permission string, factoryID *string) error {
	allowed, err := checker.HasPermission(ctx, actor.AccountID, permission, factoryID)
	if err != nil {
		return err
	}
	if !allowed {
		return fault.Denied
	}
	return nil
}
