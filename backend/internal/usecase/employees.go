package usecase

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	accountrole "TMC_MVP/internal/domain/account_role"
	"TMC_MVP/internal/domain/employee"
	"TMC_MVP/internal/domain/fault"
	refreshtoken "TMC_MVP/internal/domain/refresh_token"
	useraccount "TMC_MVP/internal/domain/user_account"
)

type EmployeeDependencies struct {
	Transactions UnitOfWork
	Passwords    PasswordHasher
	NationalIDs  NationalIDProtector
	Responses    ResponseCipher
	IDs          Identifiers
	Clock        Clock
}
type EmployeeService struct {
	transactions UnitOfWork
	passwords    PasswordHasher
	nationalIDs  NationalIDProtector
	ids          Identifiers
	clock        Clock
	journal      *Journal
	replay       *Idempotency
}

func NewEmployeeService(d EmployeeDependencies) *EmployeeService {
	return &EmployeeService{
		transactions: d.Transactions, passwords: d.Passwords, nationalIDs: d.NationalIDs, ids: d.IDs, clock: d.Clock,
		journal: NewJournal(d.IDs, d.Clock), replay: NewIdempotency(d.Responses, d.Clock),
	}
}

func (s *EmployeeService) GetSelf(ctx context.Context, accountID string) (result EmployeeProfile, err error) {
	err = Authorized(ctx, s.transactions, accountID, func(r Repositories, actor Actor) error {
		e, err := r.Employees.FindByID(ctx, actor.EmployeeID)
		if err != nil {
			return err
		}
		if err = Require(ctx, r.Grants, actor, "profile:read_self", &e.FactoryID); err != nil {
			return err
		}
		result, err = s.profile(ctx, r, actor, e)
		return err
	})
	return result, err
}

func (s *EmployeeService) Create(ctx context.Context, accountID string, input CreateEmployee, meta Metadata) (result EmployeeProfile, err error) {
	if !ValidEmployeeCode(input.EmployeeCode) || !ValidFactoryCode(input.FactoryCode) ||
		strings.Split(input.EmployeeCode, "-")[1] != input.FactoryCode {
		return result, fault.Validation("employee_code must match the selected factory.")
	}
	if !Text(input.Username, 64, true) || !Text(input.Password, 1024, true) {
		return result, fault.Validation("Invalid username or password.")
	}
	hiredOn, err := ParseDate(input.HiredOn)
	if err != nil {
		return result, err
	}
	e := &employee.Employee{EmployeeCode: input.EmployeeCode, FullName: input.FullName,
		WorkEmail: input.WorkEmail, PhoneNumber: input.PhoneNumber, Department: input.Department,
		JobTitle: input.JobTitle, ShiftCode: input.ShiftCode, HRExternalID: input.HRExternalID,
		HiredOn: hiredOn, Status: employee.StatusActive, Version: 1}
	if err = ValidateProfile(e, input.NationalID); err != nil {
		return result, err
	}
	err = Authorized(ctx, s.transactions, accountID, func(r Repositories, actor Actor) error {
		factory, err := r.Factories.FindByCode(ctx, input.FactoryCode)
		if err != nil {
			return err
		}
		e.FactoryID = factory.FactoryID
		if err = Require(ctx, r.Grants, actor, "employee:create", &e.FactoryID); err != nil {
			return err
		}
		err = s.replay.Run(ctx, r.Replays, actor, meta, "employee.create", Created, input, &result, func() error {
			e.EmployeeID = s.ids.ForRequest(accountID, meta.IdempotencyKey, "employee.create", "employee")
			newAccountID := s.ids.ForRequest(accountID, meta.IdempotencyKey, "employee.create", "account")
			grantID := s.ids.ForRequest(accountID, meta.IdempotencyKey, "employee.create", "grant")
			hash := s.passwords.Hash(input.Password)
			if input.NationalID != nil {
				e.NationalIDCiphertext, e.NationalIDHash, err = s.nationalIDs.Encrypt(*input.NationalID)
				if err != nil {
					return err
				}
			}
			now := s.clock.Now()
			e.CreatedAt, e.UpdatedAt, e.CreatedBy, e.UpdatedBy = now, now, &accountID, &accountID
			if err = r.Employees.Create(ctx, e); err != nil {
				return err
			}
			account := &useraccount.UserAccount{AccountID: newAccountID, EmployeeID: e.EmployeeID,
				Username: input.Username, PasswordHash: hash, Status: useraccount.StatusActive,
				Version: 1, CreatedAt: now, UpdatedAt: now, PasswordChangedAt: now}
			if err = r.Accounts.Create(ctx, account); err != nil {
				return err
			}
			role, err := r.Roles.FindByCode(ctx, "EMPLOYEE")
			if err != nil {
				return err
			}
			if err = r.Grants.Create(ctx, &accountrole.AccountRole{AccountRoleID: grantID,
				AccountID: newAccountID, RoleID: role.RoleID, GrantedBy: &accountID, GrantedAt: now}); err != nil {
				return err
			}
			if err = s.journal.Audit(ctx, r.Audit, actor, meta, "EMPLOYEE.CREATE", "EMPLOYEE", e.EmployeeID, &e.FactoryID,
				map[string]any{"employee_code": e.EmployeeCode, "account_id": newAccountID, "profile": "***masked***"}, ""); err != nil {
				return err
			}
			if err = s.journal.Event(ctx, r.Events, "EMPLOYEE", e.EmployeeID, "EmployeeCreated", &e.FactoryID, employeeEvent(e)); err != nil {
				return err
			}
			result, err = s.profile(ctx, r, actor, e)
			result.AccountID = newAccountID
			return err
		})
		if err != nil {
			return err
		}
		allowed, err := r.Grants.HasPermission(ctx, accountID, "employee:read_pii", &e.FactoryID)
		if !allowed {
			result.WorkEmail, result.PhoneNumber, result.NationalID = nil, nil, nil
		}
		return err
	})
	return result, err
}

func (s *EmployeeService) Get(ctx context.Context, accountID, id string) (result EmployeeProfile, err error) {
	if !ValidUUID(id) {
		return result, fault.Validation("Invalid employee UUID.")
	}
	err = Authorized(ctx, s.transactions, accountID, func(r Repositories, actor Actor) error {
		e, err := r.Employees.FindByID(ctx, id)
		if err != nil {
			return err
		}
		if err = Require(ctx, r.Grants, actor, "employee:read", &e.FactoryID); err != nil {
			return err
		}
		result, err = s.profile(ctx, r, actor, e)
		return err
	})
	return result, err
}

func (s *EmployeeService) List(ctx context.Context, accountID string, input EmployeeQuery) (result EmployeePage, err error) {
	result.Items = []EmployeeProfile{}
	if input.Limit < 1 || input.Limit > 100 || !Text(input.Query, 256, false) || !Text(input.ShiftCode, 20, false) ||
		(input.Factory != "" && !ValidFactoryCode(input.Factory)) ||
		(input.Status != "" && !ValidStatus(employee.Status(input.Status))) ||
		(input.Cursor != "" && !ValidEmployeeCode(input.Cursor)) {
		return result, fault.Validation("Invalid employee query or pagination parameters.")
	}
	err = Authorized(ctx, s.transactions, accountID, func(r Repositories, actor Actor) error {
		scope, err := r.Access.PermissionScope(ctx, accountID, "employee:read")
		if err != nil {
			return err
		}
		if scope.Empty() {
			return fault.Denied
		}
		filter := employee.Filter{Query: input.Query, ShiftCode: input.ShiftCode, Cursor: input.Cursor, Limit: input.Limit}
		if !scope.AllFactories {
			filter.FactoryIDs = append([]string{}, scope.FactoryIDs...)
		}
		if input.Factory != "" {
			factory, err := r.Factories.FindByCode(ctx, input.Factory)
			if err != nil {
				return err
			}
			filter.FactoryID = &factory.FactoryID
		}
		if input.Status != "" {
			status := employee.Status(input.Status)
			filter.Status = &status
		}
		page, err := r.Employees.Search(ctx, filter)
		if err != nil {
			return err
		}
		result.NextCursor = page.NextCursor
		for i := range page.Items {
			profile, err := s.profile(ctx, r, actor, &page.Items[i])
			if err != nil {
				return err
			}
			result.Items = append(result.Items, profile)
		}
		return nil
	})
	return result, err
}

func (s *EmployeeService) Update(ctx context.Context, accountID, id string, version int, patch map[string]*string, meta Metadata) (result EmployeeProfile, err error) {
	if !ValidUUID(id) || version < 1 || len(patch) == 0 {
		return result, fault.Validation("Invalid employee ID, version or empty patch.")
	}
	err = Authorized(ctx, s.transactions, accountID, func(r Repositories, actor Actor) error {
		e, err := r.Employees.LockByID(ctx, id)
		if err != nil {
			return err
		}
		if err = Require(ctx, r.Grants, actor, "employee:update", &e.FactoryID); err != nil {
			return err
		}
		if e.Version != version {
			return fault.Stale
		}
		if e.Status == employee.StatusTerminated {
			return fault.New(fault.Conflict, "INVALID_STATUS_TRANSITION", "A terminated employee cannot be updated.")
		}
		nationalID, changes, err := applyEmployeePatch(e, patch)
		if err != nil {
			return err
		}
		if _, changed := patch["national_id"]; changed {
			e.NationalIDCiphertext, e.NationalIDHash = nil, nil
			if nationalID != nil {
				e.NationalIDCiphertext, e.NationalIDHash, err = s.nationalIDs.Encrypt(*nationalID)
				if err != nil {
					return err
				}
			}
		}
		e.UpdatedBy = &accountID
		if err = r.Employees.Update(ctx, e, version); err != nil {
			return err
		}
		if err = s.journal.Audit(ctx, r.Audit, actor, meta, "EMPLOYEE.UPDATE", "EMPLOYEE", id, &e.FactoryID, changes, ""); err != nil {
			return err
		}
		if err = s.journal.Event(ctx, r.Events, "EMPLOYEE", id, "EmployeeUpdated", &e.FactoryID, employeeEvent(e)); err != nil {
			return err
		}
		result, err = s.profile(ctx, r, actor, e)
		return err
	})
	return result, err
}

func (s *EmployeeService) Audit(ctx context.Context, accountID, id, cursor string, limit int) (result AuditPage, err error) {
	if !ValidUUID(id) || limit < 1 || limit > 100 {
		return result, fault.Validation("Invalid employee UUID or limit.")
	}
	var position *AuditCursor
	if cursor != "" {
		data, decodeErr := base64.RawURLEncoding.DecodeString(cursor)
		var value AuditCursor
		if decodeErr != nil || json.Unmarshal(data, &value) != nil || value.At.IsZero() || !ValidUUID(value.ID) {
			return result, fault.Validation("Invalid audit cursor.")
		}
		position = &value
	}
	err = Authorized(ctx, s.transactions, accountID, func(r Repositories, actor Actor) error {
		e, err := r.Employees.FindByID(ctx, id)
		if err != nil {
			return err
		}
		if err = Require(ctx, r.Grants, actor, "audit:read", &e.FactoryID); err != nil {
			return err
		}
		scope, err := r.Access.PermissionScope(ctx, accountID, "audit:read")
		if err != nil {
			return err
		}
		items, err := r.Audit.History(ctx, id, scope, position, limit+1)
		if err != nil {
			return err
		}
		result.Items = items
		if len(items) > limit {
			last := items[limit-1]
			data, err := json.Marshal(AuditCursor{At: last.OccurredAt, ID: last.AuditID})
			if err != nil {
				return err
			}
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

func (s *EmployeeService) ChangeStatus(ctx context.Context, accountID, id string, version int, input StatusChange, meta Metadata) (result StatusResult, err error) {
	if !ValidUUID(id) || version < 1 || !ValidStatus(input.Status) || !Text(input.Reason, 255, true) ||
		((input.Status == employee.StatusTerminated) != (input.TerminatedOn != nil)) {
		return result, fault.Validation("Invalid status change; reason is required and terminated_on is required only for TERMINATED.")
	}
	var terminatedOn *time.Time
	if input.TerminatedOn != nil {
		value, err := ParseDate(*input.TerminatedOn)
		if err != nil {
			return result, err
		}
		terminatedOn = &value
	}
	err = Authorized(ctx, s.transactions, accountID, func(r Repositories, actor Actor) error {
		e, err := r.Employees.LockByID(ctx, id)
		if err != nil {
			return err
		}
		if err = Require(ctx, r.Grants, actor, "employee:change_status", &e.FactoryID); err != nil {
			return err
		}
		request := struct {
			ID      string
			Version int
			Body    StatusChange
		}{id, version, input}
		return s.replay.Run(ctx, r.Replays, actor, meta, "employee.status", Updated, request, &result, func() error {
			if e.Version != version {
				return fault.Stale
			}
			if !CanTransition(e.Status, input.Status) {
				return fault.New(fault.Conflict, "INVALID_STATUS_TRANSITION", "Employee status transition is not allowed.")
			}
			if terminatedOn != nil && terminatedOn.Before(e.HiredOn) {
				return fault.Validation("terminated_on cannot precede hired_on.")
			}
			before := e.Status
			e.Status, e.TerminatedOn, e.UpdatedBy = input.Status, terminatedOn, &accountID
			if err = r.Employees.Update(ctx, e, version); err != nil {
				return err
			}
			revoked, err := s.cascade(ctx, r, actor, meta, e, input.Reason)
			if err != nil {
				return err
			}
			if err = s.journal.Audit(ctx, r.Audit, actor, meta, "EMPLOYEE.STATUS_CHANGE", "EMPLOYEE", id, &e.FactoryID,
				map[string]any{"status": map[string]any{"from": before, "to": e.Status}, "terminated_on": input.TerminatedOn}, input.Reason); err != nil {
				return err
			}
			if err = s.journal.Event(ctx, r.Events, "EMPLOYEE", id, "EmployeeStatusChanged", &e.FactoryID, employeeEvent(e)); err != nil {
				return err
			}
			result = StatusResult{EmployeeID: id, Status: e.Status, Version: e.Version, Revoked: revoked}
			return nil
		})
	})
	return result, err
}

func (s *EmployeeService) cascade(ctx context.Context, r Repositories, actor Actor, meta Metadata, e *employee.Employee, reason string) (result Revocations, err error) {
	if e.Status != employee.StatusSuspended && e.Status != employee.StatusTerminated {
		return result, nil
	}
	now := s.clock.Now()
	keys, err := r.Credentials.RevokeEmployee(ctx, e.EmployeeID, reason, now)
	if err != nil {
		return result, err
	}
	result.QRCredentials = len(keys)
	for _, key := range keys {
		payload := map[string]any{"employee_id": e.EmployeeID, "key_id": key.KeyID, "status": "REVOKED"}
		if err = s.journal.Event(ctx, r.Events, "QR_CREDENTIAL", key.ID, "QrCredentialRevoked", &e.FactoryID, payload); err != nil {
			return result, err
		}
		if err = s.journal.Audit(ctx, r.Audit, actor, meta, "QR_CREDENTIAL.REVOKE", "QR_CREDENTIAL", key.ID, &e.FactoryID, payload, reason); err != nil {
			return result, err
		}
	}
	tokens, err := r.EmergencyTokens.RevokeEmployee(ctx, e.EmployeeID, now)
	if err != nil {
		return result, err
	}
	result.EmergencyTokens = len(tokens)
	for _, token := range tokens {
		if err = s.journal.Event(ctx, r.Events, "EMERGENCY_TOKEN", token.ID, "EmergencyTokenRevoked", &e.FactoryID,
			map[string]any{"employee_id": e.EmployeeID, "token_hash_hex": token.HashHex}); err != nil {
			return result, err
		}
	}
	if e.Status != employee.StatusTerminated {
		return result, nil
	}
	deviceIDs, err := r.Devices.RevokeEmployee(ctx, e.EmployeeID, reason, now)
	if err != nil {
		return result, err
	}
	for _, deviceID := range deviceIDs {
		if err = s.journal.Event(ctx, r.Events, "DEVICE", deviceID, "DeviceRevoked", &e.FactoryID,
			map[string]any{"employee_id": e.EmployeeID, "device_id": deviceID}); err != nil {
			return result, err
		}
	}
	account, err := r.Accounts.LockByEmployeeID(ctx, e.EmployeeID)
	if err != nil {
		return result, err
	}
	version := account.Version
	account.Status, account.LockedUntil, account.FailedLoginCount = useraccount.StatusDisabled, nil, 0
	if err = r.Accounts.Update(ctx, account, version); err != nil {
		return result, err
	}
	grants, err := r.Grants.FindByAccountID(ctx, account.AccountID)
	if err != nil {
		return result, err
	}
	for _, grant := range grants {
		if grant.RevokedAt == nil {
			if err = r.Grants.Revoke(ctx, grant.AccountRoleID, actor.AccountID, now); err != nil {
				return result, err
			}
		}
	}
	if err = r.Sessions.RevokeByAccountID(ctx, account.AccountID, refreshtoken.RevokeReasonAccountDisabled, now); err != nil {
		return result, err
	}
	if err = s.journal.Audit(ctx, r.Audit, actor, meta, "ACCOUNT.DISABLE", "ACCOUNT", account.AccountID, &e.FactoryID,
		map[string]any{"status": "DISABLED", "roles_revoked": true, "sessions_revoked": true}, reason); err != nil {
		return result, err
	}
	return result, s.journal.Event(ctx, r.Events, "ACCOUNT", account.AccountID, "AccountDisabled", &e.FactoryID,
		map[string]any{"account_id": account.AccountID, "employee_id": e.EmployeeID})
}

func (s *EmployeeService) profile(ctx context.Context, r Repositories, actor Actor, e *employee.Employee) (EmployeeProfile, error) {
	factory, err := r.Factories.FindByID(ctx, e.FactoryID)
	if err != nil {
		return EmployeeProfile{}, err
	}
	result := EmployeeProfile{EmployeeID: e.EmployeeID, EmployeeCode: e.EmployeeCode, FactoryCode: factory.Code,
		FullName: e.FullName, Department: e.Department, JobTitle: e.JobTitle, ShiftCode: e.ShiftCode,
		Status: e.Status, HiredOn: e.HiredOn.Format("2006-01-02"), Version: e.Version}
	manageAccount, err := r.Grants.HasPermission(ctx, actor.AccountID, "account:manage", &e.FactoryID)
	if err != nil {
		return EmployeeProfile{}, err
	}
	assignRole, err := r.Grants.HasPermission(ctx, actor.AccountID, "role:assign", &e.FactoryID)
	if err != nil {
		return EmployeeProfile{}, err
	}
	if manageAccount || assignRole {
		account, err := r.Accounts.FindByEmployeeID(ctx, e.EmployeeID)
		if err != nil {
			return EmployeeProfile{}, err
		}
		result.AccountID = account.AccountID
		result.Username, result.AccountStatus, result.LockedUntil = account.Username, string(account.Status), account.LockedUntil
	}
	if e.TerminatedOn != nil {
		value := e.TerminatedOn.Format("2006-01-02")
		result.TerminatedOn = &value
	}
	allowed, err := r.Grants.HasPermission(ctx, actor.AccountID, "employee:read_pii", &e.FactoryID)
	if err != nil {
		return EmployeeProfile{}, err
	}
	if allowed {
		result.WorkEmail, result.PhoneNumber = e.WorkEmail, e.PhoneNumber
		if len(e.NationalIDCiphertext) != 0 {
			plain, err := s.nationalIDs.Decrypt(e.NationalIDCiphertext)
			if err != nil {
				return EmployeeProfile{}, err
			}
			result.NationalID = &plain
		}
	}
	return result, nil
}
