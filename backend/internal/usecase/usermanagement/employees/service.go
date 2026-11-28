package employees

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	accountrole "TMC_MVP/internal/domain/account_role"
	"TMC_MVP/internal/domain/employee"
	"TMC_MVP/internal/domain/fault"
	useraccount "TMC_MVP/internal/domain/user_account"
	"TMC_MVP/internal/usecase/usermanagement/model"
	"TMC_MVP/internal/usecase/usermanagement/port"
	"TMC_MVP/internal/usecase/usermanagement/policy"
	"TMC_MVP/internal/usecase/usermanagement/workflow"
)


type Dependencies struct {
 Transactions port.UnitOfWork
 Passwords port.PasswordHasher
 NationalIDs port.NationalIDProtector
 Responses port.ResponseCipher
 IDs port.Identifiers
 Clock port.Clock
}
type Service struct {
 transactions port.UnitOfWork
 passwords port.PasswordHasher
 nationalIDs port.NationalIDProtector
 ids port.Identifiers
 clock port.Clock
 journal *workflow.Journal
 replay *workflow.Idempotency
 projector *workflow.EmployeeProjector
}
func New(d Dependencies) *Service {
 return &Service{
  transactions:d.Transactions, passwords:d.Passwords, nationalIDs:d.NationalIDs, ids:d.IDs, clock:d.Clock,
  journal:workflow.NewJournal(d.IDs,d.Clock), replay:workflow.NewIdempotency(d.Responses,d.Clock),
  projector:workflow.NewEmployeeProjector(d.NationalIDs),
 }
}

func (s *Service) Create(ctx context.Context, accountID string, input model.CreateEmployee, meta model.Metadata) (result model.EmployeeProfile, err error) {
	if !policy.ValidEmployeeCode(input.EmployeeCode) || !policy.ValidFactoryCode(input.FactoryCode) ||
		strings.Split(input.EmployeeCode, "-")[1] != input.FactoryCode {
		return result, fault.Validation("employee_code must match the selected factory.")
	}
	if !policy.Text(input.Username, 64, true) || !policy.Text(input.Password, 1024, true) { return result, fault.Validation("Invalid username or password.") }
	hiredOn, err := policy.ParseDate(input.HiredOn)
	if err != nil { return result, err }
	e := &employee.Employee{EmployeeCode: input.EmployeeCode, FullName: input.FullName,
		WorkEmail: input.WorkEmail, PhoneNumber: input.PhoneNumber, Department: input.Department,
		JobTitle: input.JobTitle, ShiftCode: input.ShiftCode, HRExternalID: input.HRExternalID,
		HiredOn: hiredOn, Status: employee.StatusActive, Version: 1}
	if err = policy.ValidateProfile(e, input.NationalID); err != nil { return result, err }
	err = workflow.Authorized(ctx, s.transactions, accountID, func(r port.Repositories, actor model.Actor) error {
		factory, err := r.Factories.FindByCode(ctx, input.FactoryCode)
		if err != nil { return err }
		e.FactoryID = factory.FactoryID
		if err = workflow.Require(ctx, r.Grants, actor, "employee:create", &e.FactoryID); err != nil { return err }
		err = s.replay.Run(ctx, r.Replays, actor, meta, "employee.create", model.Created, input, &result, func() error {
			e.EmployeeID, err = s.ids.ForRequest(accountID, meta.IdempotencyKey, "employee.create", "employee")
			if err != nil { return err }
			newAccountID, err := s.ids.ForRequest(accountID, meta.IdempotencyKey, "employee.create", "account")
			if err != nil { return err }
			grantID, err := s.ids.ForRequest(accountID, meta.IdempotencyKey, "employee.create", "grant")
			if err != nil { return err }
			hash, err := s.passwords.Hash(input.Password)
			if err != nil { return err }
			if input.NationalID != nil {
				e.NationalIDCiphertext, e.NationalIDHash, err = s.nationalIDs.Encrypt(*input.NationalID)
				if err != nil { return err }
			}
			now := s.clock.Now()
			e.CreatedAt, e.UpdatedAt, e.CreatedBy, e.UpdatedBy = now, now, &accountID, &accountID
			if err = r.Employees.Create(ctx, e); err != nil { return err }
			account := &useraccount.UserAccount{AccountID: newAccountID, EmployeeID: e.EmployeeID,
				Username: input.Username, PasswordHash: hash, Status: useraccount.StatusActive,
				Version: 1, CreatedAt: now, UpdatedAt: now, PasswordChangedAt: now}
			if err = r.Accounts.Create(ctx, account); err != nil { return err }
			role, err := r.Roles.FindByCode(ctx, "EMPLOYEE")
			if err != nil { return err }
			if err = r.Grants.Create(ctx, &accountrole.AccountRole{AccountRoleID: grantID,
				AccountID: newAccountID, RoleID: role.RoleID, GrantedBy: &accountID, GrantedAt: now}); err != nil { return err }
			if err = s.journal.Audit(ctx, r.Audit, actor, meta, "EMPLOYEE.CREATE", "EMPLOYEE", e.EmployeeID, &e.FactoryID,
				map[string]any{"employee_code": e.EmployeeCode, "account_id": newAccountID, "profile": "***masked***"}, ""); err != nil { return err }
			if err = s.journal.Event(ctx, r.Events, "EMPLOYEE", e.EmployeeID, "EmployeeCreated", &e.FactoryID, employeeEvent(e)); err != nil { return err }
			result, err = s.projector.Project(ctx, r.Factories, r.Grants, actor, e)
			result.AccountID = newAccountID
			return err
		})
		if err != nil { return err }
		allowed, err := r.Grants.HasPermission(ctx, accountID, "employee:read_pii", &e.FactoryID)
		if !allowed { result.WorkEmail, result.PhoneNumber, result.NationalID = nil, nil, nil }
		return err
	})
	return result, err
}

func (s *Service) Get(ctx context.Context, accountID, id string) (result model.EmployeeProfile, err error) {
	if !policy.ValidUUID(id) { return result, fault.Validation("Invalid employee UUID.") }
	err = workflow.Authorized(ctx, s.transactions, accountID, func(r port.Repositories, actor model.Actor) error {
		e, err := r.Employees.FindByID(ctx, id)
		if err != nil { return err }
		if err = workflow.Require(ctx, r.Grants, actor, "employee:read", &e.FactoryID); err != nil { return err }
		result, err = s.projector.Project(ctx, r.Factories, r.Grants, actor, e)
		return err
	})
	return result, err
}

func (s *Service) List(ctx context.Context, accountID string, input model.EmployeeQuery) (result model.EmployeePage, err error) {
	result.Items = []model.EmployeeProfile{}
	if input.Limit < 1 || input.Limit > 100 || !policy.Text(input.Query, 256, false) ||
		(input.Factory != "" && !policy.ValidFactoryCode(input.Factory)) ||
		(input.Status != "" && !policy.ValidStatus(employee.Status(input.Status))) ||
		(input.Cursor != "" && !policy.ValidEmployeeCode(input.Cursor)) { return result, fault.Validation("Invalid employee query or pagination parameters.") }
	err = workflow.Authorized(ctx, s.transactions, accountID, func(r port.Repositories, actor model.Actor) error {
		scope, err := r.Access.PermissionScope(ctx, accountID, "employee:read")
		if err != nil { return err }
		if scope.Empty() { return fault.Denied }
		filter := employee.Filter{Query: input.Query, Cursor: input.Cursor, Limit: input.Limit}
		if !scope.AllFactories { filter.FactoryIDs = append([]string{}, scope.FactoryIDs...) }
		if input.Factory != "" {
			factory, err := r.Factories.FindByCode(ctx, input.Factory)
			if err != nil { return err }
			filter.FactoryID = &factory.FactoryID
		}
		if input.Status != "" { status := employee.Status(input.Status); filter.Status = &status }
		page, err := r.Employees.Search(ctx, filter)
		if err != nil { return err }
		result.NextCursor = page.NextCursor
		for i := range page.Items {
			profile, err := s.projector.Project(ctx, r.Factories, r.Grants, actor, &page.Items[i])
			if err != nil { return err }
			result.Items = append(result.Items, profile)
		}
		return nil
	})
	return result, err
}

func (s *Service) Update(ctx context.Context, accountID, id string, version int, patch map[string]*string, meta model.Metadata) (result model.EmployeeProfile, err error) {
	if !policy.ValidUUID(id) || version < 1 || len(patch) == 0 { return result, fault.Validation("Invalid employee ID, version or empty patch.") }
	err = workflow.Authorized(ctx, s.transactions, accountID, func(r port.Repositories, actor model.Actor) error {
		e, err := r.Employees.LockByID(ctx, id)
		if err != nil { return err }
		if err = workflow.Require(ctx, r.Grants, actor, "employee:update", &e.FactoryID); err != nil { return err }
		if e.Version != version { return fault.Stale }
		if e.Status == employee.StatusTerminated { return fault.New(fault.Conflict, "INVALID_STATUS_TRANSITION", "A terminated employee cannot be updated.") }
		var nationalID *string
		changes := map[string]any{}
		for name, value := range patch {
			switch name {
			case "full_name":
				if value == nil { return fault.Validation("full_name cannot be null.") }
				e.FullName = *value
			case "work_email": e.WorkEmail = value
			case "phone_number": e.PhoneNumber = value
			case "national_id": nationalID = value
			case "department": e.Department = value
			case "job_title": e.JobTitle = value
			case "shift_code": e.ShiftCode = value
			case "hr_external_id": e.HRExternalID = value
			default: return fault.Validation("Unknown or immutable profile field: " + name)
			}
			switch name {
			case "full_name", "work_email", "phone_number", "national_id", "hr_external_id": changes[name] = "***masked***"
			default: changes[name] = map[string]any{"to": value}
			}
		}
		if err = policy.ValidateProfile(e, nationalID); err != nil { return err }
		if _, changed := patch["national_id"]; changed {
			e.NationalIDCiphertext, e.NationalIDHash = nil, nil
			if nationalID != nil {
				e.NationalIDCiphertext, e.NationalIDHash, err = s.nationalIDs.Encrypt(*nationalID)
				if err != nil { return err }
			}
		}
		e.UpdatedBy = &accountID
		if err = r.Employees.Update(ctx, e, version); err != nil { return err }
		if err = s.journal.Audit(ctx, r.Audit, actor, meta, "EMPLOYEE.UPDATE", "EMPLOYEE", id, &e.FactoryID, changes, ""); err != nil { return err }
		if err = s.journal.Event(ctx, r.Events, "EMPLOYEE", id, "EmployeeUpdated", &e.FactoryID, employeeEvent(e)); err != nil { return err }
		result, err = s.projector.Project(ctx, r.Factories, r.Grants, actor, e)
		return err
	})
	return result, err
}

func (s *Service) Audit(ctx context.Context, accountID, id, cursor string, limit int) (result model.AuditPage, err error) {
	if !policy.ValidUUID(id) || limit < 1 || limit > 100 { return result, fault.Validation("Invalid employee UUID or limit.") }
	var position *model.AuditCursor
	if cursor != "" {
		data, decodeErr := base64.RawURLEncoding.DecodeString(cursor)
		var value model.AuditCursor
		if decodeErr != nil || json.Unmarshal(data, &value) != nil || value.At.IsZero() || !policy.ValidUUID(value.ID) { return result, fault.Validation("Invalid audit cursor.") }
		position = &value
	}
	err = workflow.Authorized(ctx, s.transactions, accountID, func(r port.Repositories, actor model.Actor) error {
		e, err := r.Employees.FindByID(ctx, id)
		if err != nil { return err }
		if err = workflow.Require(ctx, r.Grants, actor, "audit:read", &e.FactoryID); err != nil { return err }
		scope, err := r.Access.PermissionScope(ctx, accountID, "audit:read")
		if err != nil { return err }
		items, err := r.Audit.History(ctx, id, scope, position, limit+1)
		if err != nil { return err }
		result.Items = items
		if len(items) > limit {
			last := items[limit-1]
			data, err := json.Marshal(model.AuditCursor{At: last.OccurredAt, ID: last.AuditID})
			if err != nil { return err }
			next := base64.RawURLEncoding.EncodeToString(data)
			result.NextCursor, result.Items = &next, items[:limit]
		}
		return nil
	})
	return result, err
}

func employeeEvent(e *employee.Employee) any {
	return map[string]any{"employee_id": e.EmployeeID, "employee_code": e.EmployeeCode,
		"status": e.Status, "version": e.Version, "shift_code": e.ShiftCode}
}
