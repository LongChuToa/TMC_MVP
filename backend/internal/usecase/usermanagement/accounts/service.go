package accounts

import (
	"context"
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
 Responses port.ResponseCipher
 IDs port.Identifiers
 Clock port.Clock
}
type Service struct {
 transactions port.UnitOfWork
 ids port.Identifiers
 clock port.Clock
 journal *workflow.Journal
 replay *workflow.Idempotency
}
func New(d Dependencies) *Service {
 return &Service{transactions:d.Transactions, ids:d.IDs, clock:d.Clock,
  journal:workflow.NewJournal(d.IDs,d.Clock), replay:workflow.NewIdempotency(d.Responses,d.Clock)}
}

func (s *Service) GrantRole(ctx context.Context, accountID, targetID string, input model.GrantRole, meta model.Metadata) (result model.RoleGrant, err error) {
	if !policy.ValidUUID(targetID) || !policy.ValidRoleCode(input.RoleCode) ||
		(input.FactoryCode != nil && !policy.ValidFactoryCode(*input.FactoryCode)) {
		return result, fault.Validation("Invalid account UUID, role_code or factory_code.")
	}
	err = workflow.Authorized(ctx, s.transactions, accountID, func(r port.Repositories, actor model.Actor) error {
		account, err := r.Accounts.LockByID(ctx, targetID)
		if err != nil { return err }
		e, err := r.Employees.FindByID(ctx, account.EmployeeID)
		if err != nil { return err }
		if err = workflow.Require(ctx, r.Grants, actor, "role:assign", &e.FactoryID); err != nil { return err }
		var factoryID *string
		if input.FactoryCode != nil {
			factory, err := r.Factories.FindByCode(ctx, *input.FactoryCode)
			if err != nil { return err }
			factoryID = &factory.FactoryID
		}
		if err = workflow.Require(ctx, r.Grants, actor, "role:assign", factoryID); err != nil { return err }
		request := struct { ID string; Body model.GrantRole }{targetID, input}
		return s.replay.Run(ctx, r.Replays, actor, meta, "account.role.grant", model.Created, request, &result, func() error {
			if account.Status == useraccount.StatusDisabled || e.Status == employee.StatusTerminated {
				return fault.New(fault.Conflict, "INVALID_ACCOUNT_STATE", "Cannot grant roles to a disabled account or terminated employee.")
			}
			role, err := r.Roles.FindByCode(ctx, input.RoleCode)
			if err != nil { return err }
			id, err := s.ids.ForRequest(accountID, meta.IdempotencyKey, "account.role.grant:"+targetID, "grant")
			if err != nil { return err }
			grant := &accountrole.AccountRole{AccountRoleID: id, AccountID: targetID, RoleID: role.RoleID,
				FactoryID: factoryID, GrantedBy: &accountID, GrantedAt: s.clock.Now()}
			if err = r.Grants.Create(ctx, grant); err != nil { return err }
			result = model.RoleGrant{GrantID: id, AccountID: targetID, RoleCode: role.Code,
				FactoryCode: input.FactoryCode, GrantedAt: grant.GrantedAt}
			payload := map[string]any{"grant_id": id, "account_id": targetID, "role_code": role.Code,
				"factory_code": input.FactoryCode, "granted_at": grant.GrantedAt}
			if err = s.journal.Audit(ctx, r.Audit, actor, meta, "ROLE.ASSIGN", "ACCOUNT", targetID, factoryID, payload, ""); err != nil { return err }
			return s.journal.Event(ctx, r.Events, "ACCOUNT", targetID, "AccountRoleGranted", factoryID, payload)
		})
	})
	return result, err
}

func (s *Service) RevokeRole(ctx context.Context, accountID, targetID, grantID string, meta model.Metadata) error {
	if !policy.ValidUUID(targetID) || !policy.ValidUUID(grantID) { return fault.Validation("Invalid account or grant UUID.") }
	return workflow.Authorized(ctx, s.transactions, accountID, func(r port.Repositories, actor model.Actor) error {
		account, err := r.Accounts.LockByID(ctx, targetID)
		if err != nil { return err }
		e, err := r.Employees.FindByID(ctx, account.EmployeeID)
		if err != nil { return err }
		if err = workflow.Require(ctx, r.Grants, actor, "role:assign", &e.FactoryID); err != nil { return err }
		grant, err := r.Grants.FindByID(ctx, grantID)
		if err != nil { return err }
		if grant.AccountID != targetID { return fault.Missing }
		if err = workflow.Require(ctx, r.Grants, actor, "role:assign", grant.FactoryID); err != nil { return err }
		if grant.RevokedAt != nil { return nil }
		if err = r.Grants.Revoke(ctx, grantID, accountID, s.clock.Now()); err != nil { return err }
		payload := map[string]any{"grant_id": grantID, "account_id": targetID}
		if err = s.journal.Audit(ctx, r.Audit, actor, meta, "ROLE.REVOKE", "ACCOUNT", targetID, grant.FactoryID, payload, ""); err != nil { return err }
		return s.journal.Event(ctx, r.Events, "ACCOUNT", targetID, "AccountRoleRevoked", grant.FactoryID, payload)
	})
}

func (s *Service) Unlock(ctx context.Context, accountID, targetID string, meta model.Metadata) error {
	if !policy.ValidUUID(targetID) { return fault.Validation("Invalid account UUID.") }
	return workflow.Authorized(ctx, s.transactions, accountID, func(r port.Repositories, actor model.Actor) error {
		account, err := r.Accounts.LockByID(ctx, targetID)
		if err != nil { return err }
		e, err := r.Employees.FindByID(ctx, account.EmployeeID)
		if err != nil { return err }
		if err = workflow.Require(ctx, r.Grants, actor, "account:manage", &e.FactoryID); err != nil { return err }
		result := struct{}{}
		return s.replay.Run(ctx, r.Replays, actor, meta, "account.unlock", model.NoContent, targetID, &result, func() error {
			if account.Status == useraccount.StatusDisabled || e.Status == employee.StatusTerminated {
				return fault.New(fault.Conflict, "INVALID_ACCOUNT_STATE", "A disabled account or terminated employee cannot be unlocked.")
			}
			version := account.Version
			account.Status, account.FailedLoginCount, account.LockedUntil = useraccount.StatusActive, 0, nil
			if err = r.Accounts.Update(ctx, account, version); err != nil { return err }
			payload := map[string]any{"account_id": targetID, "status": "ACTIVE", "failed_login_count": 0}
			if err = s.journal.Audit(ctx, r.Audit, actor, meta, "ACCOUNT.UNLOCK", "ACCOUNT", targetID, &e.FactoryID, payload, ""); err != nil { return err }
			return s.journal.Event(ctx, r.Events, "ACCOUNT", targetID, "AccountUnlocked", &e.FactoryID, payload)
		})
	})
}
