package qr

import (
	"TMC_MVP/internal/domain/device"
	"TMC_MVP/internal/domain/employee"
	"TMC_MVP/internal/domain/fault"
	qrcredential "TMC_MVP/internal/domain/qr_credential"
	"TMC_MVP/internal/usecase/usermanagement/model"
	"TMC_MVP/internal/usecase/usermanagement/policy"
	"TMC_MVP/internal/usecase/usermanagement/port"
	"TMC_MVP/internal/usecase/usermanagement/workflow"
	"context"
	"encoding/hex"
)

func (s *Service) revokeTokens(ctx context.Context, r port.Repositories, actor model.Actor, meta model.Metadata, e *employee.Employee, credentialID *string, reason string) error {
	var tokens []model.RevokedToken
	var err error
	if credentialID == nil {
		tokens, err = r.EmergencyTokens.RevokeEmployee(ctx, e.EmployeeID, s.clock.Now())
	} else {
		live, readErr := r.EmergencyTokens.FindLiveByEmployeeID(ctx, e.EmployeeID, s.clock.Now())
		if readErr != nil {
			return readErr
		}
		for _, t := range live {
			if t.CredentialID == *credentialID {
				tokens = append(tokens, model.RevokedToken{ID: t.TokenID, HashHex: hex.EncodeToString(t.TokenHash)})
			}
		}
		err = r.EmergencyTokens.RevokeByCredentialID(ctx, *credentialID, s.clock.Now())
	}
	if err != nil {
		return err
	}
	for _, t := range tokens {
		payload := map[string]any{"employee_id": e.EmployeeID, "token_hash_hex": t.HashHex}
		if err = s.journal.Event(ctx, r.Events, "EMERGENCY_TOKEN", t.ID, "EmergencyTokenRevoked", &e.FactoryID, payload); err != nil {
			return err
		}
		if err = s.journal.Audit(ctx, r.Audit, actor, meta, "EMERGENCY_TOKEN.REVOKE", "EMERGENCY_TOKEN", t.ID, &e.FactoryID, map[string]any{"status": "REVOKED"}, reason); err != nil {
			return err
		}
	}
	return nil
}
func (s *Service) revokeEmployee(ctx context.Context, r port.Repositories, actor model.Actor, meta model.Metadata, e *employee.Employee, reason string) error {
	keys, err := r.Credentials.RevokeEmployee(ctx, e.EmployeeID, reason, s.clock.Now())
	if err != nil {
		return err
	}
	for _, key := range keys {
		payload := map[string]any{"employee_id": e.EmployeeID, "key_id": key.KeyID, "status": "REVOKED"}
		if err = s.journal.Event(ctx, r.Events, "QR_CREDENTIAL", key.ID, "QrCredentialRevoked", &e.FactoryID, payload); err != nil {
			return err
		}
		if err = s.journal.Audit(ctx, r.Audit, actor, meta, "QR_CREDENTIAL.REVOKE", "QR_CREDENTIAL", key.ID, &e.FactoryID, payload, reason); err != nil {
			return err
		}
	}
	if err = s.revokeTokens(ctx, r, actor, meta, e, nil, reason); err != nil {
		return err
	}
	devices, err := r.Devices.RevokeEmployee(ctx, e.EmployeeID, reason, s.clock.Now())
	if err != nil {
		return err
	}
	for _, id := range devices {
		payload := map[string]any{"employee_id": e.EmployeeID, "device_id": id, "status": "REVOKED"}
		if err = s.journal.Event(ctx, r.Events, "DEVICE", id, "DeviceRevoked", &e.FactoryID, payload); err != nil {
			return err
		}
		if err = s.journal.Audit(ctx, r.Audit, actor, meta, "DEVICE.REVOKE", "DEVICE", id, &e.FactoryID, payload, reason); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) RevokeDevice(ctx context.Context, accountID, id string, meta model.Metadata) error {
	if !policy.ValidUUID(id) {
		return fault.Validation("Invalid device UUID.")
	}
	return workflow.Authorized(ctx, s.transactions, accountID, func(r port.Repositories, actor model.Actor) error {
		d, err := r.Devices.FindByID(ctx, id)
		if err != nil {
			return err
		}
		e, err := r.Employees.LockByID(ctx, d.EmployeeID)
		if err != nil {
			return err
		}
		if err = workflow.Require(ctx, r.Grants, actor, "device:revoke", &e.FactoryID); err != nil {
			return err
		}
		return s.replay.Run(ctx, r.Replays, actor, meta, "device.revoke", model.NoContent, id, &struct{}{}, func() error {
			d, err := r.Devices.FindByID(ctx, id)
			if err != nil {
				return err
			}
			if d.Status != device.StatusActive {
				return nil
			}
			return s.revokeEmployee(ctx, r, actor, meta, e, "Revoked by administrator")
		})
	})
}
func (s *Service) RevokeCredential(ctx context.Context, accountID, id string, meta model.Metadata) error {
	if !policy.ValidUUID(id) {
		return fault.Validation("Invalid credential UUID.")
	}
	return workflow.Authorized(ctx, s.transactions, accountID, func(r port.Repositories, actor model.Actor) error {
		c, err := r.Credentials.FindByID(ctx, id)
		if err != nil {
			return err
		}
		e, err := r.Employees.LockByID(ctx, c.EmployeeID)
		if err != nil {
			return err
		}
		if err = workflow.Require(ctx, r.Grants, actor, "qr:revoke", &e.FactoryID); err != nil {
			return err
		}
		return s.replay.Run(ctx, r.Replays, actor, meta, "qr.revoke", model.NoContent, id, &struct{}{}, func() error {
			c, err := r.Credentials.FindByID(ctx, id)
			if err != nil {
				return err
			}
			if c.Status != qrcredential.StatusActive {
				return nil
			}
			if err = s.revokeTokens(ctx, r, actor, meta, e, &id, "QR key revoked"); err != nil {
				return err
			}
			if err = r.Credentials.Revoke(ctx, id, "Revoked by administrator", s.clock.Now()); err != nil {
				return err
			}
			payload := map[string]any{"employee_id": e.EmployeeID, "key_id": c.KeyID, "status": "REVOKED"}
			if err = s.journal.Audit(ctx, r.Audit, actor, meta, "QR_CREDENTIAL.REVOKE", "QR_CREDENTIAL", id, &e.FactoryID, payload, "Revoked by administrator"); err != nil {
				return err
			}
			return s.journal.Event(ctx, r.Events, "QR_CREDENTIAL", id, "QrCredentialRevoked", &e.FactoryID, payload)
		})
	})
}
