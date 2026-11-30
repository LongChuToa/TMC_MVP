package usecase

import (
	"context"

	"TMC_MVP/internal/domain/fault"
)

type InternalEmployeeService struct{ transactions UnitOfWork }

func NewInternalEmployeeService(transactions UnitOfWork) *InternalEmployeeService {
	return &InternalEmployeeService{transactions: transactions}
}

func (s *InternalEmployeeService) Basic(ctx context.Context, id string) (result BasicEmployee, err error) {
	if !ValidUUID(id) {
		return result, fault.Validation("Invalid employee UUID.")
	}
	err = s.transactions.Within(ctx, func(r Repositories) error { result, err = r.Internal.Basic(ctx, id); return err })
	return result, err
}
func (s *InternalEmployeeService) AccessStatus(ctx context.Context, code string) (result AccessStatus, err error) {
	if !ValidEmployeeCode(code) {
		return result, fault.Validation("Invalid employee code.")
	}
	err = s.transactions.Within(ctx, func(r Repositories) error { result, err = r.Internal.AccessStatus(ctx, code); return err })
	return result, err
}
