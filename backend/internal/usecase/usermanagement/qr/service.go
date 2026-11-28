package qr

import (
	"TMC_MVP/internal/domain/device"
	emergencytoken "TMC_MVP/internal/domain/emergency_token"
	"TMC_MVP/internal/domain/employee"
	"TMC_MVP/internal/domain/fault"
	qrcredential "TMC_MVP/internal/domain/qr_credential"
	useraccount "TMC_MVP/internal/domain/user_account"
	"TMC_MVP/internal/usecase/usermanagement/model"
	"TMC_MVP/internal/usecase/usermanagement/policy"
	"TMC_MVP/internal/usecase/usermanagement/port"
	"TMC_MVP/internal/usecase/usermanagement/workflow"
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

// Credential lifetime is independent of the fixed 30-second QR payload lifetime.
const CredentialLifetime = 90 * 24 * time.Hour
const EmergencyLifetime = 72 * time.Hour

type Dependencies struct {
	Transactions port.UnitOfWork
	Responses    port.ResponseCipher
	IDs          port.IDGenerator
	Secrets      port.Secrets
	Clock        port.Clock
}
type Service struct {
	transactions port.UnitOfWork
	ids          port.IDGenerator
	secrets      port.Secrets
	clock        port.Clock
	journal      *workflow.Journal
	replay       *workflow.Idempotency
}

func New(d Dependencies) *Service {
	return &Service{d.Transactions, d.IDs, d.Secrets, d.Clock, workflow.NewJournal(d.IDs, d.Clock), workflow.NewIdempotency(d.Responses, d.Clock)}
}

// Serialize all credential/device mutations and the five-token limit on the
// employee row, using the same lock as employee suspension/termination.
func (s *Service) self(ctx context.Context, accountID, permission string, active bool, fn func(port.Repositories, model.Actor, *employee.Employee) error) error {
	if !policy.ValidUUID(accountID) {
		return fault.Unauthenticated
	}
	return s.transactions.Within(ctx, func(r port.Repositories) error {
		a, err := r.Accounts.FindByID(ctx, accountID)
		if errors.Is(err, fault.Missing) {
			return fault.Unauthenticated
		}
		if err != nil {
			return err
		}
		if a.Status != useraccount.StatusActive {
			return fault.Unauthenticated
		}
		e, err := r.Employees.LockByID(ctx, a.EmployeeID)
		if err != nil {
			return err
		}
		if active && e.Status != employee.StatusActive {
			return fault.New(fault.Forbidden, "EMPLOYEE_NOT_ACTIVE", "Employee must be active for this operation.")
		}
		actor := model.Actor{AccountID: accountID, EmployeeID: e.EmployeeID}
		if err = workflow.Require(ctx, r.Grants, actor, permission, &e.FactoryID); err != nil {
			return err
		}
		return fn(r, actor, e)
	})
}

func (s *Service) newCredential(ctx context.Context, r port.Repositories, e *employee.Employee, deviceID string, publicKey []byte, replaces *string) (*qrcredential.QRCredential, error) {
	id, err := s.ids.New()
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	c := &qrcredential.QRCredential{CredentialID: id, KeyID: strings.ReplaceAll(id, "-", ""), EmployeeID: e.EmployeeID, DeviceID: deviceID,
		Algorithm: qrcredential.AlgorithmEd25519, PublicKey: publicKey, TokenTTLSeconds: qrcredential.TokenTTLSeconds,
		Status: qrcredential.StatusActive, IssuedAt: now, NotAfter: now.Add(CredentialLifetime), ReplacesCredentialID: replaces}
	if err = r.Credentials.Create(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}
func metadata(c *qrcredential.QRCredential) model.CredentialMetadata {
	return model.CredentialMetadata{KeyID: c.KeyID, Algorithm: string(c.Algorithm), TokenTTLSeconds: c.TokenTTLSeconds, NotAfter: c.NotAfter}
}
func credentialEvent(e *employee.Employee, c *qrcredential.QRCredential) map[string]any {
	return map[string]any{"credential_id": c.CredentialID, "key_id": c.KeyID, "employee_id": e.EmployeeID, "employee_code": e.EmployeeCode,
		"employee_status": e.Status, "employee_version": e.Version, "shift_code": e.ShiftCode, "device_id": c.DeviceID,
		"algorithm": c.Algorithm, "public_key_b64": base64.StdEncoding.EncodeToString(c.PublicKey),
		"token_ttl_seconds": c.TokenTTLSeconds, "not_after": c.NotAfter}
}

func (s *Service) Register(ctx context.Context, accountID string, input model.RegisterDevice, meta model.Metadata) (result model.DeviceRegistration, err error) {
	key, err := policy.Decode32(input.PublicKey)
	if err != nil {
		return result, err
	}
	if input.Platform != string(device.PlatformWebPWA) || !policy.Optional(input.Model, 100) || !policy.Optional(input.AppVersion, 20) {
		return result, fault.Validation("Invalid device platform or metadata.")
	}
	var fingerprint []byte
	if input.FingerprintHash != nil {
		fingerprint, err = policy.Decode32(*input.FingerprintHash)
		if err != nil {
			return result, err
		}
	}
	err = s.self(ctx, accountID, "device:register_self", true, func(r port.Repositories, actor model.Actor, e *employee.Employee) error {
		return s.replay.Run(ctx, r.Replays, actor, meta, "device.register", model.Created, input, &result, func() error {
			if err := s.revokeEmployee(ctx, r, actor, meta, e, "Replaced by new device"); err != nil {
				return err
			}
			id, err := s.ids.New()
			if err != nil {
				return err
			}
			now := s.clock.Now()
			d := &device.Device{DeviceID: id, EmployeeID: e.EmployeeID, FingerprintHash: fingerprint, Platform: device.PlatformWebPWA,
				Model: input.Model, AppVersion: input.AppVersion, Status: device.StatusActive, RegisteredAt: now, LastSeenAt: &now}
			if err = r.Devices.Create(ctx, d); err != nil {
				return err
			}
			c, err := s.newCredential(ctx, r, e, id, key, nil)
			if err != nil {
				return err
			}
			result = model.DeviceRegistration{DeviceID: id, CredentialMetadata: metadata(c)}
			if err = s.journal.Audit(ctx, r.Audit, actor, meta, "DEVICE.REGISTER", "DEVICE", id, &e.FactoryID, map[string]any{"platform": input.Platform, "key_id": c.KeyID}, ""); err != nil {
				return err
			}
			return s.journal.Event(ctx, r.Events, "QR_CREDENTIAL", c.CredentialID, "QrCredentialIssued", &e.FactoryID, credentialEvent(e, c))
		})
	})
	return result, err
}

func usable(ctx context.Context, r port.Repositories, e *employee.Employee, now time.Time) (*qrcredential.QRCredential, error) {
	c, err := r.Credentials.FindActiveByEmployeeID(ctx, e.EmployeeID)
	if err != nil {
		return nil, err
	}
	if !c.NotAfter.After(now) {
		return nil, fault.Missing
	}
	d, err := r.Devices.FindByID(ctx, c.DeviceID)
	if err != nil {
		return nil, err
	}
	if d.Status != device.StatusActive || d.EmployeeID != e.EmployeeID {
		return nil, fault.Missing
	}
	return c, nil
}
func (s *Service) Get(ctx context.Context, accountID string) (result model.CredentialMetadata, err error) {
	err = s.self(ctx, accountID, "profile:read_self", false, func(r port.Repositories, _ model.Actor, e *employee.Employee) error {
		c, err := usable(ctx, r, e, s.clock.Now())
		if err != nil {
			return err
		}
		result = metadata(c)
		return nil
	})
	return result, err
}

func (s *Service) Rotate(ctx context.Context, accountID, publicKey string, meta model.Metadata) (result model.CredentialMetadata, err error) {
	key, err := policy.Decode32(publicKey)
	if err != nil {
		return result, err
	}
	err = s.self(ctx, accountID, "qr:rotate_self", true, func(r port.Repositories, actor model.Actor, e *employee.Employee) error {
		return s.replay.Run(ctx, r.Replays, actor, meta, "qr.rotate", model.Updated, publicKey, &result, func() error {
			// An expired ACTIVE key may be rotated; its device must still be active.
			old, err := r.Credentials.FindActiveByEmployeeID(ctx, e.EmployeeID)
			if err != nil {
				return err
			}
			d, err := r.Devices.FindByID(ctx, old.DeviceID)
			if err != nil {
				return err
			}
			if d.Status != device.StatusActive || d.EmployeeID != e.EmployeeID {
				return fault.Missing
			}
			if err = s.revokeTokens(ctx, r, actor, meta, e, &old.CredentialID, "QR key rotated"); err != nil {
				return err
			}
			if err = r.Credentials.MarkRotated(ctx, old.CredentialID, s.clock.Now()); err != nil {
				return err
			}
			c, err := s.newCredential(ctx, r, e, old.DeviceID, key, &old.CredentialID)
			if err != nil {
				return err
			}
			result = metadata(c)
			payload := credentialEvent(e, c)
			payload["old_key_id"] = old.KeyID
			payload["new_key_id"] = c.KeyID
			if err = s.journal.Audit(ctx, r.Audit, actor, meta, "QR_CREDENTIAL.ROTATE", "QR_CREDENTIAL", old.CredentialID, &e.FactoryID, map[string]any{"new_key_id": c.KeyID}, ""); err != nil {
				return err
			}
			return s.journal.Event(ctx, r.Events, "QR_CREDENTIAL", c.CredentialID, "QrCredentialRotated", &e.FactoryID, payload)
		})
	})
	return result, err
}

func (s *Service) IssueEmergency(ctx context.Context, accountID string, count int, meta model.Metadata) (result []string, err error) {
	if count < 1 || count > 5 {
		return nil, fault.Validation("count must be between 1 and 5.")
	}
	err = s.self(ctx, accountID, "qr:emergency_self", true, func(r port.Repositories, actor model.Actor, e *employee.Employee) error {
		return s.replay.Run(ctx, r.Replays, actor, meta, "qr.emergency.issue", model.Created, count, &result, func() error {
			now := s.clock.Now()
			c, err := usable(ctx, r, e, now)
			if err != nil {
				return err
			}
			live, err := r.EmergencyTokens.FindLiveByEmployeeID(ctx, e.EmployeeID, now)
			if err != nil {
				return err
			}
			if len(live)+count > 5 {
				return fault.New(fault.RateLimited, "TOO_MANY_TOKENS", "At most five live emergency tokens are allowed.")
			}
			until := now.Add(EmergencyLifetime)
			if c.NotAfter.Before(until) {
				until = c.NotAfter
			}
			result = make([]string, 0, count)
			tokens := make([]emergencytoken.EmergencyToken, 0, count)
			hashes := make([]map[string]any, 0, count)
			for range count {
				raw, hash, err := s.secrets.New()
				if err != nil {
					return err
				}
				id, err := s.ids.New()
				if err != nil {
					return err
				}
				tokens = append(tokens, emergencytoken.EmergencyToken{TokenID: id, CredentialID: c.CredentialID, EmployeeID: e.EmployeeID, TokenHash: hash, Status: emergencytoken.StatusIssued, ValidFrom: now, ValidUntil: until, IssuedAt: now})
				result = append(result, raw)
				hashes = append(hashes, map[string]any{"token_hash": base64.StdEncoding.EncodeToString(hash), "token_hash_hex": hex.EncodeToString(hash), "valid_from": now, "valid_until": until})
			}
			if err = r.EmergencyTokens.CreateBatch(ctx, tokens); err != nil {
				return err
			}
			if err = s.journal.Audit(ctx, r.Audit, actor, meta, "EMERGENCY_TOKEN.ISSUE", "EMPLOYEE", e.EmployeeID, &e.FactoryID, map[string]any{"count": count, "valid_until": until}, ""); err != nil {
				return err
			}
			return s.journal.Event(ctx, r.Events, "EMPLOYEE", e.EmployeeID, "EmergencyTokensIssued", &e.FactoryID, map[string]any{"employee_id": e.EmployeeID, "tokens": hashes})
		})
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
