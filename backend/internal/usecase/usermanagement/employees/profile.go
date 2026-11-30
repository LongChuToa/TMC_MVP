package employees

import (
	"context"

	"TMC_MVP/internal/usecase/usermanagement/model"
	"TMC_MVP/internal/usecase/usermanagement/port"
	"TMC_MVP/internal/usecase/usermanagement/workflow"
)

func (s *Service) GetSelf(ctx context.Context, accountID string) (result model.EmployeeProfile, err error) {
	err = workflow.Authorized(ctx, s.transactions, accountID, func(r port.Repositories, actor model.Actor) error {
		e, err := r.Employees.FindByID(ctx, actor.EmployeeID)
		if err != nil {
			return err
		}
		if err = workflow.Require(ctx, r.Grants, actor, "profile:read_self", &e.FactoryID); err != nil {
			return err
		}
		result, err = s.projector.Project(ctx, r.Factories, r.Grants, actor, e)
		return err
	})
	return result, err
}
