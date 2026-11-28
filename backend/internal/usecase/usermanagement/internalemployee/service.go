package internalemployee

import (
	"context"
	"TMC_MVP/internal/domain/fault"
	"TMC_MVP/internal/usecase/usermanagement/model"
	"TMC_MVP/internal/usecase/usermanagement/port"
	"TMC_MVP/internal/usecase/usermanagement/policy"
)


type Service struct { transactions port.UnitOfWork }
func New(transactions port.UnitOfWork) *Service { return &Service{transactions:transactions} }

func (s *Service) Basic(ctx context.Context, id string) (result model.BasicEmployee, err error) {
	if !policy.ValidUUID(id) { return result, fault.Validation("Invalid employee UUID.") }
	err = s.transactions.Within(ctx, func(r port.Repositories) error { result, err = r.Internal.Basic(ctx, id); return err })
	return result, err
}
func (s *Service) AccessStatus(ctx context.Context, code string) (result model.AccessStatus, err error) {
	if !policy.ValidEmployeeCode(code) { return result, fault.Validation("Invalid employee code.") }
	err = s.transactions.Within(ctx, func(r port.Repositories) error { result, err = r.Internal.AccessStatus(ctx, code); return err })
	return result, err
}
