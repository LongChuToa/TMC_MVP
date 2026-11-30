package postgres

import (
	"TMC_MVP/internal/infra/identifier"
	"TMC_MVP/internal/usecase"
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	_ "github.com/jackc/pgx/v5/stdlib"
	"os"
	"testing"
	"time"
)

func TestPostgresNonceRollbackRetentionAndLocks(t *testing.T) {
	dsn := os.Getenv("TMC_QR_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("Set TMC_QR_TEST_DATABASE_URL to a disposable migrated/seeded database with an enrolled credential")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("open disposable database failed")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err = db.PingContext(ctx); err != nil {
		t.Fatal("cannot reach disposable database")
	}
	store := &QRVerificationStore{db: db}
	var keyID string
	if err = db.QueryRowContext(ctx, `SELECT key_id FROM user_qr.qr_credentials ORDER BY issued_at DESC LIMIT 1`).Scan(&keyID); err != nil {
		t.Fatal("enroll a fixture credential first")
	}
	ids := identifier.UUID{}
	makeClaim := func(k *usecase.QRVerificationKey, at time.Time) usecase.QRNonceClaim {
		id := ids.New()
		nonce := make([]byte, 16)
		if _, err = rand.Read(nonce); err != nil {
			t.Fatal(err)
		}
		return usecase.QRNonceClaim{KeyID: k.KeyID, Nonce: nonce, EmployeeID: k.EmployeeID, FactoryID: k.FactoryID, GateID: "db-test", VerificationID: id, RequestID: id, ClaimedAt: at}
	}
	var rollback usecase.QRNonceClaim
	failure := errors.New("force rollback")
	err = store.WithinKey(ctx, keyID, func(k *usecase.QRVerificationKey, claims usecase.QRNonceClaimer) error {
		rollback = makeClaim(k, time.Now().UTC())
		ok, err := claims.Claim(ctx, rollback)
		if err != nil {
			return err
		}
		if !ok {
			t.Fatal("fresh nonce rejected")
		}
		return failure
	})
	if !errors.Is(err, failure) {
		t.Fatal("callback error was not returned")
	}
	var count int
	if err = db.QueryRowContext(ctx, `SELECT count(*) FROM user_qr.qr_nonce_claims WHERE verification_id=$1`, rollback.VerificationID).Scan(&count); err != nil || count != 0 {
		t.Fatal("rollback persisted nonce")
	}
	var expired, fresh usecase.QRNonceClaim
	err = store.WithinKey(ctx, keyID, func(k *usecase.QRVerificationKey, claims usecase.QRNonceClaimer) error {
		expired = makeClaim(k, time.Now().UTC().Add(-121*time.Second))
		fresh = makeClaim(k, time.Now().UTC())
		for _, claim := range []usecase.QRNonceClaim{expired, fresh} {
			ok, err := claims.Claim(ctx, claim)
			if err != nil {
				return err
			}
			if !ok {
				t.Fatal("fresh nonce rejected")
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Prune(ctx, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id   string
		want int
	}{{expired.VerificationID, 0}, {fresh.VerificationID, 1}} {
		if err = db.QueryRowContext(ctx, `SELECT count(*) FROM user_qr.qr_nonce_claims WHERE verification_id=$1`, tc.id).Scan(&count); err != nil || count != tc.want {
			t.Fatal("retention removed a live claim or retained expired fixture")
		}
	}
	// Every verification must wait on the employee lock used by revocation;
	// cancellation while waiting cannot call the callback or produce a claim.
	var employeeID string
	if err = db.QueryRowContext(ctx, `SELECT employee_id FROM user_qr.qr_credentials WHERE key_id=$1`, keyID).Scan(&employeeID); err != nil {
		t.Fatal(err)
	}
	lock, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback()
	if _, err = lock.ExecContext(ctx, `SELECT employee_id FROM user_qr.employees WHERE employee_id=$1 FOR UPDATE`, employeeID); err != nil {
		t.Fatal(err)
	}
	blocked, cancelBlocked := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancelBlocked()
	called := false
	err = store.WithinKey(blocked, keyID, func(*usecase.QRVerificationKey, usecase.QRNonceClaimer) error { called = true; return nil })
	if err == nil || called {
		t.Fatal("verification bypassed mutation lock/cancellation")
	}
}
