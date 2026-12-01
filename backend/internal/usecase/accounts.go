package usecase

import (
	"context"
	"sort"

	accountrole "TMC_MVP/internal/domain/account_role"
	"TMC_MVP/internal/domain/employee"
	"TMC_MVP/internal/domain/fault"
	useraccount "TMC_MVP/internal/domain/user_account"
)

type AccountDependencies struct {
	Transactions UnitOfWork
	Responses    ResponseCipher
	IDs          Identifiers
	Clock        Clock
}
type AccountService struct {
	transactions UnitOfWork
	ids          Identifiers
	clock        Clock
	journal      *Journal
	replay       *Idempotency
}

func NewAccountService(d AccountDependencies) *AccountService {
	return &AccountService{transactions: d.Transactions, ids: d.IDs, clock: d.Clock,
		journal: NewJournal(d.IDs, d.Clock), replay: NewIdempotency(d.Responses, d.Clock)}
}

func roleGrants(ctx context.Context, r Repositories, accountID string) ([]RoleGrant, error) {
	grants, err := r.Grants.FindByAccountID(ctx, accountID)
	if err != nil {
		return nil, err
	}
	result := []RoleGrant{}
	for _, grant := range grants {
		role, err := r.Roles.FindByID(ctx, grant.RoleID)
		if err != nil {
			return nil, err
		}
		item := RoleGrant{GrantID: grant.AccountRoleID, AccountID: accountID, RoleCode: role.Code,
			GrantedAt: grant.GrantedAt, RevokedAt: grant.RevokedAt}
		if grant.FactoryID != nil {
			factory, err := r.Factories.FindByID(ctx, *grant.FactoryID)
			if err != nil {
				return nil, err
			}
			item.FactoryCode = &factory.Code
		}
		result = append(result, item)
	}
	return result, nil
}

func (s *AccountService) Principal(ctx context.Context, accountID string) (result Principal, err error) {
	err = Authorized(ctx, s.transactions, accountID, func(r Repositories, actor Actor) error {
		account, err := r.Accounts.FindByID(ctx, accountID)
		if err != nil {
			return err
		}
		employee, err := r.Employees.FindByID(ctx, actor.EmployeeID)
		if err != nil {
			return err
		}
		permissions, err := r.Access.EffectivePermissions(ctx, accountID)
		if err != nil {
			return err
		}
		grants, err := roleGrants(ctx, r, accountID)
		if err != nil {
			return err
		}
		result = Principal{AccountID: accountID, EmployeeID: actor.EmployeeID, Username: account.Username,
			DisplayName: employee.FullName, PermissionFactories: permissions, Permissions: []string{}, Roles: []RoleGrant{}}
		for code := range permissions {
			result.Permissions = append(result.Permissions, code)
		}
		sort.Strings(result.Permissions)
		if factories := permissions["employee:read"]; len(factories) == 1 {
			result.FactoryScope = &factories[0]
		}
		for _, grant := range grants {
			if grant.RevokedAt == nil {
				result.Roles = append(result.Roles, grant)
			}
		}
		return nil
	})
	return result, err
}

func (s *AccountService) ListRoles(ctx context.Context, accountID, targetID string) (result []RoleGrant, err error) {
	if !ValidUUID(targetID) {
		return nil, fault.Validation("Invalid account UUID.")
	}
	err = Authorized(ctx, s.transactions, accountID, func(r Repositories, actor Actor) error {
		account, err := r.Accounts.FindByID(ctx, targetID)
		if err != nil {
			return err
		}
		employee, err := r.Employees.FindByID(ctx, account.EmployeeID)
		if err != nil {
			return err
		}
		if err = Require(ctx, r.Grants, actor, "role:assign", &employee.FactoryID); err != nil {
			return err
		}
		grants, err := roleGrants(ctx, r, targetID)
		if err != nil {
			return err
		}
		result = []RoleGrant{}
		for _, grant := range grants {
			var factoryID *string
			if grant.FactoryCode != nil {
				factory, err := r.Factories.FindByCode(ctx, *grant.FactoryCode)
				if err != nil {
					return err
				}
				factoryID = &factory.FactoryID
			}
			allowed, err := r.Grants.HasPermission(ctx, accountID, "role:assign", factoryID)
			if err != nil {
				return err
			}
			if allowed {
				result = append(result, grant)
			}
		}
		return nil
	})
	return result, err
}

func (s *AccountService) GrantRole(ctx context.Context, accountID, targetID string, input GrantRole, meta Metadata) (result RoleGrant, err error) {
	if !ValidUUID(targetID) || !ValidRoleCode(input.RoleCode) ||
		(input.FactoryCode != nil && !ValidFactoryCode(*input.FactoryCode)) {
		return result, fault.Validation("Invalid account UUID, role_code or factory_code.")
	}
	err = Authorized(ctx, s.transactions, accountID, func(r Repositories, actor Actor) error {
		account, err := r.Accounts.LockByID(ctx, targetID)
		if err != nil {
			return err
		}
		e, err := r.Employees.FindByID(ctx, account.EmployeeID)
		if err != nil {
			return err
		}
		if err = Require(ctx, r.Grants, actor, "role:assign", &e.FactoryID); err != nil {
			return err
		}
		var factoryID *string
		if input.FactoryCode != nil {
			factory, err := r.Factories.FindByCode(ctx, *input.FactoryCode)
			if err != nil {
				return err
			}
			factoryID = &factory.FactoryID
		}
		if err = Require(ctx, r.Grants, actor, "role:assign", factoryID); err != nil {
			return err
		}
		request := struct {
			ID   string
			Body GrantRole
		}{targetID, input}
		return s.replay.Run(ctx, r.Replays, actor, meta, "account.role.grant", Created, request, &result, func() error {
			if account.Status == useraccount.StatusDisabled || e.Status == employee.StatusTerminated {
				return fault.New(fault.Conflict, "INVALID_ACCOUNT_STATE", "Cannot grant roles to a disabled account or terminated employee.")
			}
			role, err := r.Roles.FindByCode(ctx, input.RoleCode)
			if err != nil {
				return err
			}
			id := s.ids.ForRequest(accountID, meta.IdempotencyKey, "account.role.grant:"+targetID, "grant")
			grant := &accountrole.AccountRole{AccountRoleID: id, AccountID: targetID, RoleID: role.RoleID,
				FactoryID: factoryID, GrantedBy: &accountID, GrantedAt: s.clock.Now()}
			if err = r.Grants.Create(ctx, grant); err != nil {
				return err
			}
			result = RoleGrant{GrantID: id, AccountID: targetID, RoleCode: role.Code,
				FactoryCode: input.FactoryCode, GrantedAt: grant.GrantedAt}
			payload := map[string]any{"grant_id": id, "account_id": targetID, "role_code": role.Code,
				"factory_code": input.FactoryCode, "granted_at": grant.GrantedAt}
			if err = s.journal.Audit(ctx, r.Audit, actor, meta, "ROLE.ASSIGN", "ACCOUNT", targetID, factoryID, payload, ""); err != nil {
				return err
			}
			return s.journal.Event(ctx, r.Events, "ACCOUNT", targetID, "AccountRoleGranted", factoryID, payload)
		})
	})
	return result, err
}

func (s *AccountService) RevokeRole(ctx context.Context, accountID, targetID, grantID string, meta Metadata) error {
	if !ValidUUID(targetID) || !ValidUUID(grantID) {
		return fault.Validation("Invalid account or grant UUID.")
	}
	return Authorized(ctx, s.transactions, accountID, func(r Repositories, actor Actor) error {
		account, err := r.Accounts.LockByID(ctx, targetID)
		if err != nil {
			return err
		}
		e, err := r.Employees.FindByID(ctx, account.EmployeeID)
		if err != nil {
			return err
		}
		if err = Require(ctx, r.Grants, actor, "role:assign", &e.FactoryID); err != nil {
			return err
		}
		grant, err := r.Grants.FindByID(ctx, grantID)
		if err != nil {
			return err
		}
		if grant.AccountID != targetID {
			return fault.Missing
		}
		if err = Require(ctx, r.Grants, actor, "role:assign", grant.FactoryID); err != nil {
			return err
		}
		if grant.RevokedAt != nil {
			return nil
		}
		if err = r.Grants.Revoke(ctx, grantID, accountID, s.clock.Now()); err != nil {
			return err
		}
		payload := map[string]any{"grant_id": grantID, "account_id": targetID}
		if err = s.journal.Audit(ctx, r.Audit, actor, meta, "ROLE.REVOKE", "ACCOUNT", targetID, grant.FactoryID, payload, ""); err != nil {
			return err
		}
		return s.journal.Event(ctx, r.Events, "ACCOUNT", targetID, "AccountRoleRevoked", grant.FactoryID, payload)
	})
}

func (s *AccountService) Unlock(ctx context.Context, accountID, targetID string, meta Metadata) error {
	if !ValidUUID(targetID) {
		return fault.Validation("Invalid account UUID.")
	}
	return Authorized(ctx, s.transactions, accountID, func(r Repositories, actor Actor) error {
		account, err := r.Accounts.LockByID(ctx, targetID)
		if err != nil {
			return err
		}
		e, err := r.Employees.FindByID(ctx, account.EmployeeID)
		if err != nil {
			return err
		}
		if err = Require(ctx, r.Grants, actor, "account:manage", &e.FactoryID); err != nil {
			return err
		}
		result := struct{}{}
		return s.replay.Run(ctx, r.Replays, actor, meta, "account.unlock", NoContent, targetID, &result, func() error {
			if account.Status == useraccount.StatusDisabled || e.Status == employee.StatusTerminated {
				return fault.New(fault.Conflict, "INVALID_ACCOUNT_STATE", "A disabled account or terminated employee cannot be unlocked.")
			}
			version := account.Version
			account.Status, account.FailedLoginCount, account.LockedUntil = useraccount.StatusActive, 0, nil
			if err = r.Accounts.Update(ctx, account, version); err != nil {
				return err
			}
			payload := map[string]any{"account_id": targetID, "status": "ACTIVE", "failed_login_count": 0}
			if err = s.journal.Audit(ctx, r.Audit, actor, meta, "ACCOUNT.UNLOCK", "ACCOUNT", targetID, &e.FactoryID, payload, ""); err != nil {
				return err
			}
			return s.journal.Event(ctx, r.Events, "ACCOUNT", targetID, "AccountUnlocked", &e.FactoryID, payload)
		})
	})
}
