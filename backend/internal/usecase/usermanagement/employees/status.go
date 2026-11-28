package employees

import (
	"context"
	"time"
	"TMC_MVP/internal/domain/employee"
	"TMC_MVP/internal/domain/fault"
	refreshtoken "TMC_MVP/internal/domain/refresh_token"
	useraccount "TMC_MVP/internal/domain/user_account"
	"TMC_MVP/internal/usecase/usermanagement/model"
	"TMC_MVP/internal/usecase/usermanagement/port"
	"TMC_MVP/internal/usecase/usermanagement/policy"
	"TMC_MVP/internal/usecase/usermanagement/workflow"
)

func (s *Service) ChangeStatus(ctx context.Context, accountID, id string, version int, input model.StatusChange, meta model.Metadata) (result model.StatusResult, err error) {
	if !policy.ValidUUID(id) || version < 1 || !policy.ValidStatus(input.Status) || !policy.Text(input.Reason, 255, true) ||
		((input.Status == employee.StatusTerminated) != (input.TerminatedOn != nil)) {
		return result, fault.Validation("Invalid status change; reason is required and terminated_on is required only for TERMINATED.")
	}
	var terminatedOn *time.Time
	if input.TerminatedOn != nil {
		value, err := policy.ParseDate(*input.TerminatedOn)
		if err != nil { return result, err }
		terminatedOn = &value
	}
	err = workflow.Authorized(ctx, s.transactions, accountID, func(r port.Repositories, actor model.Actor) error {
		e, err := r.Employees.LockByID(ctx, id)
		if err != nil { return err }
		if err = workflow.Require(ctx, r.Grants, actor, "employee:change_status", &e.FactoryID); err != nil { return err }
		request := struct { ID string; Version int; Body model.StatusChange }{id, version, input}
		return s.replay.Run(ctx, r.Replays, actor, meta, "employee.status", model.Updated, request, &result, func() error {
			if e.Version != version { return fault.Stale }
			if !policy.CanTransition(e.Status, input.Status) { return fault.New(fault.Conflict, "INVALID_STATUS_TRANSITION", "Employee status transition is not allowed.") }
			if terminatedOn != nil && terminatedOn.Before(e.HiredOn) { return fault.Validation("terminated_on cannot precede hired_on.") }
			before := e.Status
			e.Status, e.TerminatedOn, e.UpdatedBy = input.Status, terminatedOn, &accountID
			if err = r.Employees.Update(ctx, e, version); err != nil { return err }
			revoked, err := s.cascade(ctx, r, actor, meta, e, input.Reason)
			if err != nil { return err }
			if err = s.journal.Audit(ctx, r.Audit, actor, meta, "EMPLOYEE.STATUS_CHANGE", "EMPLOYEE", id, &e.FactoryID,
				map[string]any{"status": map[string]any{"from": before, "to": e.Status}, "terminated_on": input.TerminatedOn}, input.Reason); err != nil { return err }
			if err = s.journal.Event(ctx, r.Events, "EMPLOYEE", id, "EmployeeStatusChanged", &e.FactoryID, employeeEvent(e)); err != nil { return err }
			result = model.StatusResult{EmployeeID: id, Status: e.Status, Version: e.Version, Revoked: revoked}
			return nil
		})
	})
	return result, err
}

func (s *Service) cascade(ctx context.Context, r port.Repositories, actor model.Actor, meta model.Metadata, e *employee.Employee, reason string) (result model.Revocations, err error) {
	if e.Status != employee.StatusSuspended && e.Status != employee.StatusTerminated { return result, nil }
	now := s.clock.Now()
	keys, err := r.Credentials.RevokeEmployee(ctx, e.EmployeeID, reason, now)
	if err != nil { return result, err }
	result.QRCredentials = len(keys)
	for _, key := range keys {
		payload := map[string]any{"employee_id": e.EmployeeID, "key_id": key.KeyID, "status": "REVOKED"}
		if err = s.journal.Event(ctx, r.Events, "QR_CREDENTIAL", key.ID, "QrCredentialRevoked", &e.FactoryID, payload); err != nil { return result, err }
		if err = s.journal.Audit(ctx, r.Audit, actor, meta, "QR_CREDENTIAL.REVOKE", "QR_CREDENTIAL", key.ID, &e.FactoryID, payload, reason); err != nil { return result, err }
	}
	tokens, err := r.EmergencyTokens.RevokeEmployee(ctx, e.EmployeeID, now)
	if err != nil { return result, err }
	result.EmergencyTokens = len(tokens)
	for _, token := range tokens {
		if err = s.journal.Event(ctx, r.Events, "EMERGENCY_TOKEN", token.ID, "EmergencyTokenRevoked", &e.FactoryID,
			map[string]any{"employee_id": e.EmployeeID, "token_hash_hex": token.HashHex}); err != nil { return result, err }
	}
	if e.Status != employee.StatusTerminated { return result, nil }
	deviceIDs, err := r.Devices.RevokeEmployee(ctx, e.EmployeeID, reason, now)
	if err != nil { return result, err }
	for _, deviceID := range deviceIDs {
		if err = s.journal.Event(ctx, r.Events, "DEVICE", deviceID, "DeviceRevoked", &e.FactoryID,
			map[string]any{"employee_id": e.EmployeeID, "device_id": deviceID}); err != nil { return result, err }
	}
	account, err := r.Accounts.LockByEmployeeID(ctx, e.EmployeeID)
	if err != nil { return result, err }
	version := account.Version
	account.Status, account.LockedUntil, account.FailedLoginCount = useraccount.StatusDisabled, nil, 0
	if err = r.Accounts.Update(ctx, account, version); err != nil { return result, err }
	grants, err := r.Grants.FindByAccountID(ctx, account.AccountID)
	if err != nil { return result, err }
	for _, grant := range grants {
		if grant.RevokedAt == nil {
			if err = r.Grants.Revoke(ctx, grant.AccountRoleID, actor.AccountID, now); err != nil { return result, err }
		}
	}
	if err = r.Sessions.RevokeByAccountID(ctx, account.AccountID, refreshtoken.RevokeReasonAccountDisabled, now); err != nil { return result, err }
	if err = s.journal.Audit(ctx, r.Audit, actor, meta, "ACCOUNT.DISABLE", "ACCOUNT", account.AccountID, &e.FactoryID,
		map[string]any{"status": "DISABLED", "roles_revoked": true, "sessions_revoked": true}, reason); err != nil { return result, err }
	return result, s.journal.Event(ctx, r.Events, "ACCOUNT", account.AccountID, "AccountDisabled", &e.FactoryID,
		map[string]any{"account_id": account.AccountID, "employee_id": e.EmployeeID})
}
