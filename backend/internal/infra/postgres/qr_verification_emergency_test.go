package postgres

import (
	"TMC_MVP/internal/infra/identifier"
	opaque "TMC_MVP/internal/infra/security"
	"TMC_MVP/internal/usecase"
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

type failedEmergencyEvent struct{}

func (failedEmergencyEvent) Append(context.Context, usecase.Event) error {
	return errors.New("forced outbox failure")
}

func TestEmergencyConsumptionRollbackAndPersistence(t *testing.T) {
	dsn := os.Getenv("TMC_QR_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("Set TMC_QR_TEST_DATABASE_URL to a disposable database with enrolled fixtures")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot open test database")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var credentialID, employeeID, factoryID string
	err = db.QueryRowContext(ctx, `SELECT c.credential_id,c.employee_id,e.factory_id FROM user_qr.qr_credentials c JOIN user_qr.employees e ON e.employee_id=c.employee_id ORDER BY c.issued_at DESC LIMIT 1`).Scan(&credentialID, &employeeID, &factoryID)
	if err != nil {
		t.Fatal("enroll a fixture credential first")
	}
	ids := identifier.UUID{}
	tokenID := ids.New()
	decisionID := ids.New()
	raw, hash := (opaque.Opaque{}).New()
	now := time.Now().UTC()
	_, err = db.ExecContext(ctx, `INSERT INTO user_qr.emergency_tokens(token_id,credential_id,employee_id,token_hash,status,valid_from,valid_until,issued_at) VALUES ($1,$2,$3,$4,'ISSUED',$5,$6,$5)`, tokenID, credentialID, employeeID, hash, now, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	store := &QRVerificationStore{db: db}
	consume := func(token *usecase.EmergencyVerificationToken, c usecase.EmergencyTokenConsumer) error {
		if token == nil || token.TokenID != tokenID {
			t.Fatal("wrong token resolved")
		}
		ok, err := c.Consume(ctx, usecase.EmergencyTokenConsumption{TokenID: tokenID, TokenHash: hash, EmployeeID: employeeID, FactoryID: factoryID, GateID: "db-01", VerificationID: decisionID, RequestID: decisionID, UsedAt: time.Now().UTC()})
		if err != nil {
			return err
		}
		if !ok {
			t.Fatal("fresh fixture could not be consumed")
		}
		return nil
	}
	// If the outbox fails after UPDATE and audit INSERT, all writes must roll back.
	err = store.WithinEmergency(ctx, hash, func(token *usecase.EmergencyVerificationToken, c usecase.EmergencyTokenConsumer) error {
		c.(*emergencyConsumer).events = failedEmergencyEvent{}
		return consume(token, c)
	})
	if err == nil {
		t.Fatal("forced outbox failure ignored")
	}
	var state string
	var audits, events int
	read := func() {
		t.Helper()
		err = db.QueryRowContext(ctx, `SELECT status,(SELECT count(*) FROM user_qr.audit_log WHERE audit_id=$2),(SELECT count(*) FROM user_qr.outbox_events WHERE event_id=$2) FROM user_qr.emergency_tokens WHERE token_id=$1`, tokenID, decisionID).Scan(&state, &audits, &events)
		if err != nil {
			t.Fatal(err)
		}
	}
	read()
	if state != "ISSUED" || audits != 0 || events != 0 {
		t.Fatal("failed consumption persisted partial writes")
	}
	if err = store.WithinEmergency(ctx, hash, consume); err != nil {
		t.Fatal(err)
	}
	read()
	if state != "USED" || audits != 1 || events != 1 {
		t.Fatal("consume/audit/event did not commit together")
	}
	// A new store must see the committed terminal state and cannot consume again.
	reopened := &QRVerificationStore{db: db}
	err = reopened.WithinEmergency(ctx, hash, func(token *usecase.EmergencyVerificationToken, c usecase.EmergencyTokenConsumer) error {
		if token.Status != "USED" {
			t.Fatal("committed token consumption not persisted")
		}
		ok, err := c.Consume(ctx, usecase.EmergencyTokenConsumption{TokenID: tokenID, TokenHash: hash, EmployeeID: employeeID, FactoryID: factoryID, GateID: "db-01", VerificationID: decisionID, RequestID: decisionID, UsedAt: time.Now().UTC()})
		if err == nil && ok {
			t.Fatal("token consumed twice")
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var payload string
	if err = db.QueryRowContext(ctx, `SELECT payload::text FROM user_qr.outbox_events WHERE event_id=$1`, decisionID).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(payload, hex.EncodeToString(hash)) || strings.Contains(payload, raw) {
		t.Fatal("consumption event must contain hash, never raw token")
	}
	t.Log("Atomic USED/audit/outbox, rollback after outbox failure and persisted replay rejection: passed")
}
