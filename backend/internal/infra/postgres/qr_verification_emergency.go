package postgres

import (
	"TMC_MVP/internal/infra/postgres/dberror"
	"TMC_MVP/internal/usecase"
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
)

func (s *QRVerificationStore) WithinEmergency(ctx context.Context, hash []byte, fn func(*usecase.EmergencyVerificationToken, usecase.EmergencyTokenConsumer) error) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return dberror.Translate(err)
	}
	defer tx.Rollback()
	var employeeID string
	err = tx.QueryRowContext(ctx, `SELECT employee_id FROM user_qr.emergency_tokens WHERE token_hash=$1`, hash).Scan(&employeeID)
	var token *usecase.EmergencyVerificationToken
	if err == nil {
		var locked string
		err = tx.QueryRowContext(ctx, `SELECT employee_id FROM user_qr.employees WHERE employee_id=$1 FOR UPDATE`, employeeID).Scan(&locked)
		if err == nil {
			t := &usecase.EmergencyVerificationToken{}
			// Lock the token after its employee. Usage-report updates also lock
			// the token, so consume/report/revoke cannot each win independently.
			err = tx.QueryRowContext(ctx, `SELECT t.token_id,t.credential_id,t.status,t.token_hash,t.valid_from,t.valid_until,
 c.key_id,c.employee_id,e.factory_id,f.code,c.status,c.not_after,d.status,d.employee_id,e.status
 FROM user_qr.emergency_tokens t JOIN user_qr.qr_credentials c
 ON c.credential_id=t.credential_id AND c.employee_id=t.employee_id
 JOIN user_qr.employees e ON e.employee_id=t.employee_id JOIN user_qr.factories f ON f.factory_id=e.factory_id
 JOIN user_qr.devices d ON d.device_id=c.device_id
 WHERE t.token_hash=$1 AND t.employee_id=$2 FOR UPDATE OF t`, hash, employeeID).Scan(
				&t.TokenID, &t.CredentialID, &t.Status, &t.TokenHash, &t.ValidFrom, &t.ValidUntil,
				&t.KeyID, &t.EmployeeID, &t.FactoryID, &t.FactoryCode, &t.CredentialStatus, &t.NotAfter, &t.DeviceStatus, &t.DeviceEmployeeID, &t.EmployeeStatus)
			if err == nil {
				token = t
			}
		}
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return dberror.Translate(err)
	}
	repos := newRepositories(tx)
	if err = fn(token, &emergencyConsumer{tx: tx, audit: repos.Audit, events: repos.Events}); err != nil {
		return err
	}
	return dberror.Translate(tx.Commit())
}

type emergencyConsumer struct {
	tx     *sql.Tx
	audit  usecase.AuditWriter
	events usecase.EventWriter
}

func (c *emergencyConsumer) Consume(ctx context.Context, input usecase.EmergencyTokenConsumption) (bool, error) {
	result, err := c.tx.ExecContext(ctx, `UPDATE user_qr.emergency_tokens
 SET status='USED',used_at=$4,used_at_factory_id=$3
 WHERE token_id=$1 AND token_hash=$2 AND employee_id=$5 AND status='ISSUED' AND valid_from<=$4 AND valid_until>$4`,
		input.TokenID, input.TokenHash, input.FactoryID, input.UsedAt, input.EmployeeID)
	if err != nil {
		return false, dberror.Translate(err)
	}
	count, err := result.RowsAffected()
	if err != nil || count != 1 {
		return false, err
	}
	data, err := json.Marshal(map[string]any{"employee_id": input.EmployeeID, "token_hash_hex": hex.EncodeToString(input.TokenHash),
		"used_at": input.UsedAt, "gate_id": input.GateID, "verification_id": input.VerificationID})
	if err != nil {
		return false, err
	}
	// The decision ID correlates the immutable audit and outbox event. Never
	// persist the raw token. All writes roll back if audit/event persistence fails.
	err = c.audit.Append(ctx, usecase.AuditEntry{AuditID: input.VerificationID, OccurredAt: input.UsedAt, Action: "EMERGENCY_TOKEN.USE",
		EntityType: "EMERGENCY_TOKEN", EntityID: input.TokenID, FactoryID: &input.FactoryID, RequestID: &input.RequestID, Changes: data})
	if err != nil {
		return false, err
	}
	err = c.events.Append(ctx, usecase.Event{EventID: input.VerificationID, AggregateType: "EMERGENCY_TOKEN", AggregateID: input.TokenID,
		EventType: "EmergencyTokenUsed", FactoryID: &input.FactoryID, Payload: data, OccurredAt: input.UsedAt})
	return err == nil, err
}

var _ usecase.EmergencyVerificationStore = (*QRVerificationStore)(nil)
