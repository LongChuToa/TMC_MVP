package postgres

import (
	"TMC_MVP/internal/infra/postgres/dberror"
	"TMC_MVP/internal/usecase"
	"context"
	"database/sql"
	"errors"
	"gorm.io/gorm"
	"time"
)

type QRVerificationStore struct{ db *sql.DB }

func NewQRVerificationStore(db *gorm.DB) (*QRVerificationStore, error) {
	pool, err := db.DB()
	if err != nil {
		return nil, err
	}
	return &QRVerificationStore{db: pool}, nil
}

func (s *QRVerificationStore) WithinKey(ctx context.Context, keyID string, fn func(*usecase.QRVerificationKey, usecase.QRNonceClaimer) error) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return dberror.Translate(err)
	}
	defer tx.Rollback()
	// Resolve the owner, then use the employee lock shared by registration,
	// rotation, revocation and status changes. Re-read mutable state afterwards.
	var employeeID string
	err = tx.QueryRowContext(ctx, `SELECT employee_id FROM user_qr.qr_credentials WHERE key_id=$1`, keyID).Scan(&employeeID)
	var key *usecase.QRVerificationKey
	if err == nil {
		var locked string
		err = tx.QueryRowContext(ctx, `SELECT employee_id FROM user_qr.employees WHERE employee_id=$1 FOR UPDATE`, employeeID).Scan(&locked)
		if err == nil {
			k := &usecase.QRVerificationKey{}
			err = tx.QueryRowContext(ctx, `SELECT c.key_id,c.employee_id,e.factory_id,f.code,c.algorithm,c.status,c.public_key,
 c.token_ttl_seconds,c.not_after,d.status,d.employee_id,e.status
 FROM user_qr.qr_credentials c JOIN user_qr.employees e ON e.employee_id=c.employee_id
 JOIN user_qr.factories f ON f.factory_id=e.factory_id JOIN user_qr.devices d ON d.device_id=c.device_id
 WHERE c.key_id=$1 AND c.employee_id=$2`, keyID, employeeID).Scan(&k.KeyID, &k.EmployeeID, &k.FactoryID, &k.FactoryCode,
				&k.Algorithm, &k.CredentialStatus, &k.PublicKey, &k.TokenTTLSeconds, &k.NotAfter, &k.DeviceStatus, &k.DeviceEmployeeID, &k.EmployeeStatus)
			if err == nil {
				key = k
			}
		}
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return dberror.Translate(err)
	}
	if err = fn(key, &nonceClaims{tx: tx}); err != nil {
		return err
	}
	return dberror.Translate(tx.Commit())
}

type nonceClaims struct{ tx *sql.Tx }

func (n *nonceClaims) Claim(ctx context.Context, c usecase.QRNonceClaim) (bool, error) {
	result, err := n.tx.ExecContext(ctx, `INSERT INTO user_qr.qr_nonce_claims
 (key_id,nonce,employee_id,factory_id,gate_id,verification_id,request_id,claimed_at,expires_at)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT (key_id,nonce) DO NOTHING`,
		c.KeyID, c.Nonce, c.EmployeeID, c.FactoryID, c.GateID, c.VerificationID, c.RequestID, c.ClaimedAt, c.ClaimedAt.Add(120*time.Second))
	if err != nil {
		return false, dberror.Translate(err)
	}
	rows, err := result.RowsAffected()
	return rows == 1, err
}

func (s *QRVerificationStore) Prune(ctx context.Context, now time.Time) error {
	// Bound each batch without FOR UPDATE, which would require granting UPDATE
	// on immutable claims. Concurrent cleanup is safe; delayed cleanup denies
	// conservatively. Recheck expiry in the DELETE as well as the selection.
	_, err := s.db.ExecContext(ctx, `WITH expired AS (
 SELECT key_id,nonce FROM user_qr.qr_nonce_claims WHERE expires_at<=$1 ORDER BY expires_at
 LIMIT 1000)
 DELETE FROM user_qr.qr_nonce_claims n USING expired e
 WHERE n.key_id=e.key_id AND n.nonce=e.nonce AND n.expires_at<=$1`, now)
	return dberror.Translate(err)
}

var _ usecase.QRVerificationStore = (*QRVerificationStore)(nil)
var _ usecase.QRNonceMaintenance = (*QRVerificationStore)(nil)
