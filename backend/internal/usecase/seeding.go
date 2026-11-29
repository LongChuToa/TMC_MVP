package usecase

import (
	"context"
	"errors"
	"strings"
	"time"

	accountrole "TMC_MVP/internal/domain/account_role"
	"TMC_MVP/internal/domain/employee"
	"TMC_MVP/internal/domain/fault"
	refreshtoken "TMC_MVP/internal/domain/refresh_token"
	useraccount "TMC_MVP/internal/domain/user_account"
)

type SeedRole struct {
	Code        string
	FactoryCode *string
}

// Fixture is application input; demo values live in the command, outside the use case.
type SeedFixture struct {
	Employee       CreateEmployee
	EmployeeStatus employee.Status
	TerminatedOn   *string
	AccountStatus  useraccount.Status
	Roles          []SeedRole
}

type SeedDependencies struct {
	Transactions UnitOfWork
	Passwords    PasswordHasher
	NationalIDs  NationalIDEncryptor
	IDs          Identifiers
	Clock        Clock
}

type SeedService struct {
	deps    SeedDependencies
	journal *Journal
}

type SeedAccountResult struct {
	EmployeeID   string
	EmployeeCode string
	AccountID    string
	Username     string
}

func NewSeedService(deps SeedDependencies) *SeedService {
	return &SeedService{deps: deps, journal: NewJournal(deps.IDs, deps.Clock)}
}

const namespace = "4a7dbb2a-fd2e-4a6d-913d-3c27b87d2058"

func conflict(message string) error {
	return fault.New(fault.Conflict, "SEED_CONFLICT", message)
}

func (s *SeedService) Run(ctx context.Context, fixtures []SeedFixture, password string) (results []SeedAccountResult, err error) {
	if len(fixtures) == 0 || !Text(password, 1024, true) || len([]rune(password)) < 12 {
		return nil, fault.Validation("Seed fixtures and an explicit password of 12 to 1024 characters are required.")
	}
	adminCode := ""
	seenCodes, seenNames := map[string]bool{}, map[string]bool{}
	for _, fixture := range fixtures {
		input := fixture.Employee
		name := strings.ToLower(input.Username)
		if !ValidEmployeeCode(input.EmployeeCode) || !ValidFactoryCode(input.FactoryCode) ||
			strings.Split(input.EmployeeCode, "-")[1] != input.FactoryCode || !Text(input.Username, 64, true) ||
			input.HRExternalID == nil || *input.HRExternalID == "" || seenCodes[input.EmployeeCode] || seenNames[name] {
			return nil, fault.Validation("Seed fixture identity is invalid or duplicated.")
		}
		seenCodes[input.EmployeeCode], seenNames[name] = true, true
		if !ValidStatus(fixture.EmployeeStatus) ||
			((fixture.EmployeeStatus == employee.StatusTerminated) != (fixture.TerminatedOn != nil)) {
			return nil, fault.Validation("Invalid fixture employee status or termination date.")
		}
		switch fixture.AccountStatus {
		case useraccount.StatusActive, useraccount.StatusLocked, useraccount.StatusDisabled:
		default:
			return nil, fault.Validation("Invalid fixture account status.")
		}
		if fixture.EmployeeStatus == employee.StatusTerminated && fixture.AccountStatus != useraccount.StatusDisabled {
			return nil, fault.Validation("A terminated fixture must have a disabled account.")
		}
		for _, role := range fixture.Roles {
			if !ValidRoleCode(role.Code) || (role.FactoryCode != nil && !ValidFactoryCode(*role.FactoryCode)) {
				return nil, fault.Validation("Invalid fixture role or scope.")
			}
			if role.Code == "SYS_ADMIN" && role.FactoryCode == nil && fixture.EmployeeStatus == employee.StatusActive && fixture.AccountStatus == useraccount.StatusActive {
				adminCode = input.EmployeeCode
			}
		}
	}
	if adminCode == "" {
		return nil, fault.Validation("An active global SYS_ADMIN fixture is required.")
	}
	requestID, err := s.deps.IDs.New()
	if err != nil {
		return nil, err
	}
	err = s.deps.Transactions.Within(ctx, func(r Repositories) error {
		results = make([]SeedAccountResult, 0, len(fixtures))
		type persisted struct {
			fixture SeedFixture
			profile *employee.Employee
			account *useraccount.UserAccount
			event   string
		}
		rows := make([]persisted, 0, len(fixtures))
		actorID := ""
		for _, fixture := range fixtures {
			e, a, event, err := s.upsert(ctx, r, fixture, password)
			if err != nil {
				return err
			}
			rows = append(rows, persisted{fixture, e, a, event})
			results = append(results, SeedAccountResult{e.EmployeeID, e.EmployeeCode, a.AccountID, a.Username})
			if e.EmployeeCode == adminCode {
				actorID = a.AccountID
			}
		}
		actor := Actor{AccountID: actorID}
		meta := Metadata{RequestID: requestID}
		for _, row := range rows {
			if err := s.grants(ctx, r, row.account.AccountID, actorID, row.fixture); err != nil {
				return err
			}
			if err := s.revokeIneligible(ctx, r, actor, row.profile, row.account); err != nil {
				return err
			}
			changes := map[string]any{"employee_id": row.profile.EmployeeID, "employee_code": row.profile.EmployeeCode,
				"status": row.account.Status, "profile": "***masked***", "password": "***masked***"}
			if err := s.journal.Audit(ctx, r.Audit, actor, meta, "ACCOUNT.SEED", "ACCOUNT", row.account.AccountID,
				&row.profile.FactoryID, changes, "Explicit development User Management seed; password replaced"); err != nil {
				return err
			}
			payload := map[string]any{"employee_id": row.profile.EmployeeID, "employee_code": row.profile.EmployeeCode,
				"status": row.profile.Status, "version": row.profile.Version, "shift_code": row.profile.ShiftCode}
			if err := s.journal.Event(ctx, r.Events, "EMPLOYEE", row.profile.EmployeeID, row.event, &row.profile.FactoryID, payload); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return results, nil
}

func (s *SeedService) upsert(ctx context.Context, r Repositories, f SeedFixture, password string) (*employee.Employee, *useraccount.UserAccount, string, error) {
	input := f.Employee
	factory, err := r.Factories.FindByCode(ctx, input.FactoryCode)
	if err != nil {
		return nil, nil, "", err
	}
	hiredOn, err := ParseDate(input.HiredOn)
	if err != nil {
		return nil, nil, "", err
	}
	var terminatedOn *time.Time
	if f.TerminatedOn != nil {
		date, err := ParseDate(*f.TerminatedOn)
		if err != nil {
			return nil, nil, "", err
		}
		if date.Before(hiredOn) {
			return nil, nil, "", fault.Validation("Fixture termination date precedes hire date.")
		}
		terminatedOn = &date
	}
	e, err := r.Employees.FindByCode(ctx, input.EmployeeCode)
	created := errors.Is(err, fault.Missing)
	if err != nil && !created {
		return nil, nil, "", err
	}
	if created {
		id, err := s.deps.IDs.ForRequest(namespace, "user-management-fixtures", "employee", input.EmployeeCode)
		if err != nil {
			return nil, nil, "", err
		}
		e = &employee.Employee{EmployeeID: id, EmployeeCode: input.EmployeeCode, FactoryID: factory.FactoryID, Version: 1}
	} else {
		e, err = r.Employees.LockByID(ctx, e.EmployeeID)
		if err != nil {
			return nil, nil, "", err
		}
		if e.FactoryID != factory.FactoryID || e.HRExternalID == nil || *e.HRExternalID != *input.HRExternalID ||
			e.HiredOn.Format("2006-01-02") != input.HiredOn {
			return nil, nil, "", conflict("Existing employee does not match the declared demo fixture identity.")
		}
	}
	before := e.Status
	event := "EmployeeUpdated"
	if created {
		event = "EmployeeCreated"
	} else if before != f.EmployeeStatus {
		event = "EmployeeStatusChanged"
	}
	if !created && e.Status == employee.StatusTerminated {
		// Preserve the normal lifecycle invariant; the supplied terminated fixture
		// has no national ID, so an immutable existing profile requires no rewrite.
		if f.EmployeeStatus != employee.StatusTerminated || input.NationalID != nil || len(e.NationalIDCiphertext) != 0 ||
			e.TerminatedOn == nil || f.TerminatedOn == nil || e.TerminatedOn.Format("2006-01-02") != *f.TerminatedOn {
			return nil, nil, "", conflict("Seed cannot rewrite or reactivate a terminated employee.")
		}
	} else {
		expected := e.Version
		e.FullName, e.WorkEmail, e.PhoneNumber = input.FullName, input.WorkEmail, input.PhoneNumber
		e.Department, e.JobTitle, e.ShiftCode, e.HRExternalID = input.Department, input.JobTitle, input.ShiftCode, input.HRExternalID
		e.Status, e.HiredOn, e.TerminatedOn = f.EmployeeStatus, hiredOn, terminatedOn
		if err = ValidateProfile(e, input.NationalID); err != nil {
			return nil, nil, "", err
		}
		e.NationalIDCiphertext, e.NationalIDHash = nil, nil
		if input.NationalID != nil {
			e.NationalIDCiphertext, e.NationalIDHash, err = s.deps.NationalIDs.Encrypt(*input.NationalID)
			if err != nil {
				return nil, nil, "", err
			}
		}
		if created {
			e.CreatedAt, e.UpdatedAt = s.deps.Clock.Now(), s.deps.Clock.Now()
			err = r.Employees.Create(ctx, e)
		} else {
			err = r.Employees.Update(ctx, e, expected)
		}
		if err != nil {
			return nil, nil, "", err
		}
	}
	a, err := r.Accounts.LockByEmployeeID(ctx, e.EmployeeID)
	newAccount := errors.Is(err, fault.Missing)
	if err != nil && !newAccount {
		return nil, nil, "", err
	}
	if newAccount {
		id, err := s.deps.IDs.ForRequest(namespace, "user-management-fixtures", "account", input.EmployeeCode)
		if err != nil {
			return nil, nil, "", err
		}
		a = &useraccount.UserAccount{AccountID: id, EmployeeID: e.EmployeeID, Username: input.Username, Version: 1, CreatedAt: s.deps.Clock.Now()}
	} else if !strings.EqualFold(a.Username, input.Username) {
		return nil, nil, "", conflict("Existing account does not match the fixture username.")
	}
	hash, err := s.deps.Passwords.Hash(password)
	if err != nil {
		return nil, nil, "", err
	}
	a.PasswordHash, a.PasswordChangedAt, a.UpdatedAt = hash, s.deps.Clock.Now(), s.deps.Clock.Now()
	a.Status, a.FailedLoginCount, a.LockedUntil = f.AccountStatus, 0, nil
	if a.Status == useraccount.StatusLocked {
		until := s.deps.Clock.Now().Add(15 * time.Minute)
		a.LockedUntil, a.FailedLoginCount = &until, 5
	}
	if newAccount {
		err = r.Accounts.Create(ctx, a)
	} else {
		err = r.Accounts.Update(ctx, a, a.Version)
	}
	if err != nil {
		return nil, nil, "", err
	}
	reason := refreshtoken.RevokeReasonLogout
	if a.Status == useraccount.StatusDisabled {
		reason = refreshtoken.RevokeReasonAccountDisabled
	}
	if err = r.Sessions.RevokeByAccountID(ctx, a.AccountID, reason, s.deps.Clock.Now()); err != nil {
		return nil, nil, "", err
	}
	return e, a, event, nil
}

func (s *SeedService) grants(ctx context.Context, r Repositories, accountID, actorID string, f SeedFixture) error {
	grants, err := r.Grants.FindByAccountID(ctx, accountID)
	if err != nil {
		return err
	}
	if f.EmployeeStatus == employee.StatusTerminated {
		for _, grant := range grants {
			if grant.RevokedAt == nil {
				if err = r.Grants.Revoke(ctx, grant.AccountRoleID, actorID, s.deps.Clock.Now()); err != nil {
					return err
				}
			}
		}
		return nil
	}
	wanted := append([]SeedRole{{Code: "EMPLOYEE"}}, f.Roles...)
	for _, desired := range wanted {
		role, err := r.Roles.FindByCode(ctx, desired.Code)
		if err != nil {
			return err
		}
		var scope *string
		if desired.FactoryCode != nil {
			factory, err := r.Factories.FindByCode(ctx, *desired.FactoryCode)
			if err != nil {
				return err
			}
			scope = &factory.FactoryID
		}
		found := false
		for _, grant := range grants {
			if grant.RevokedAt == nil && grant.RoleID == role.RoleID &&
				((scope == nil && grant.FactoryID == nil) || (scope != nil && grant.FactoryID != nil && *scope == *grant.FactoryID)) {
				found = true
				break
			}
		}
		if found {
			continue
		}
		id, err := s.deps.IDs.New()
		if err != nil {
			return err
		}
		grant := &accountrole.AccountRole{AccountRoleID: id, AccountID: accountID, RoleID: role.RoleID,
			FactoryID: scope, GrantedBy: &actorID, GrantedAt: s.deps.Clock.Now()}
		if err = r.Grants.Create(ctx, grant); err != nil {
			return err
		}
		grants = append(grants, *grant)
	}
	return nil
}

func (s *SeedService) revokeIneligible(ctx context.Context, r Repositories, actor Actor, e *employee.Employee, a *useraccount.UserAccount) error {
	if e.Status != employee.StatusSuspended && e.Status != employee.StatusTerminated {
		return nil
	}
	now := s.deps.Clock.Now()
	keys, err := r.Credentials.RevokeEmployee(ctx, e.EmployeeID, "Development seed status", now)
	if err != nil {
		return err
	}
	for _, key := range keys {
		if err = s.journal.Event(ctx, r.Events, "QR_CREDENTIAL", key.ID, "QrCredentialRevoked", &e.FactoryID,
			map[string]any{"employee_id": e.EmployeeID, "key_id": key.KeyID, "status": "REVOKED"}); err != nil {
			return err
		}
	}
	tokens, err := r.EmergencyTokens.RevokeEmployee(ctx, e.EmployeeID, now)
	if err != nil {
		return err
	}
	for _, token := range tokens {
		if err = s.journal.Event(ctx, r.Events, "EMERGENCY_TOKEN", token.ID, "EmergencyTokenRevoked", &e.FactoryID,
			map[string]any{"employee_id": e.EmployeeID, "token_hash_hex": token.HashHex}); err != nil {
			return err
		}
	}
	if e.Status != employee.StatusTerminated {
		return nil
	}
	devices, err := r.Devices.RevokeEmployee(ctx, e.EmployeeID, "Development seed termination", now)
	if err != nil {
		return err
	}
	for _, id := range devices {
		if err = s.journal.Event(ctx, r.Events, "DEVICE", id, "DeviceRevoked", &e.FactoryID,
			map[string]any{"device_id": id, "employee_id": e.EmployeeID}); err != nil {
			return err
		}
	}
	return s.journal.Event(ctx, r.Events, "ACCOUNT", a.AccountID, "AccountDisabled", &e.FactoryID,
		map[string]any{"account_id": a.AccountID, "employee_id": e.EmployeeID, "actor_account_id": actor.AccountID})
}
