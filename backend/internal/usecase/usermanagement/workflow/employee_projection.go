package workflow

import (
	"context"
	"TMC_MVP/internal/domain/employee"
	"TMC_MVP/internal/usecase/usermanagement/model"
	"TMC_MVP/internal/usecase/usermanagement/port"
)


type EmployeeProjector struct { pii port.NationalIDReader }
func NewEmployeeProjector(pii port.NationalIDReader) *EmployeeProjector {
 return &EmployeeProjector{pii: pii}
}
func (p *EmployeeProjector) Project(ctx context.Context, factories port.FactoryReader, permissions port.PermissionChecker, actor model.Actor, e *employee.Employee) (model.EmployeeProfile, error) {
	factory, err := factories.FindByID(ctx, e.FactoryID)
	if err != nil { return model.EmployeeProfile{}, err }
	result := model.EmployeeProfile{EmployeeID: e.EmployeeID, EmployeeCode: e.EmployeeCode, FactoryCode: factory.Code,
		FullName: e.FullName, Department: e.Department, JobTitle: e.JobTitle, ShiftCode: e.ShiftCode,
		Status: e.Status, HiredOn: e.HiredOn.Format("2006-01-02"), Version: e.Version}
	if e.TerminatedOn != nil { value := e.TerminatedOn.Format("2006-01-02"); result.TerminatedOn = &value }
	allowed, err := permissions.HasPermission(ctx, actor.AccountID, "employee:read_pii", &e.FactoryID)
	if err != nil { return model.EmployeeProfile{}, err }
	if allowed {
		result.WorkEmail, result.PhoneNumber = e.WorkEmail, e.PhoneNumber
		if len(e.NationalIDCiphertext) != 0 {
			plain, err := p.pii.Decrypt(e.NationalIDCiphertext)
			if err != nil { return model.EmployeeProfile{}, err }
			result.NationalID = &plain
		}
	}
	return result, nil
}
