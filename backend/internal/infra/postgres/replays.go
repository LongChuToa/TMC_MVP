package postgres

import (
	"bytes"
	"context"
	"database/sql"
	"time"

	"TMC_MVP/internal/domain/fault"
	"TMC_MVP/internal/usecase"
)

type replayRepository struct{ tx *sql.Tx }

func (r *replayRepository) Claim(ctx context.Context, accountID, key, operation string, hash []byte, now time.Time) ([]byte, error) {
	if _, err := r.tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, accountID+":"+key); err != nil {
		return nil, translate(err)
	}
	if _, err := r.tx.ExecContext(ctx, `DELETE FROM user_qr.idempotency_keys WHERE account_id=$1 AND idempotency_key=$2 AND expires_at<=$3`, accountID, key, now); err != nil {
		return nil, translate(err)
	}
	inserted, err := r.tx.ExecContext(ctx, `INSERT INTO user_qr.idempotency_keys
 (account_id,idempotency_key,operation,request_hash,created_at,expires_at) VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`,
		accountID, key, operation, hash, now, now.Add(24*time.Hour))
	if err != nil {
		return nil, translate(err)
	}
	count, err := inserted.RowsAffected()
	if err != nil || count == 1 {
		return nil, err
	}
	var storedOperation string
	var storedHash, body []byte
	var status sql.NullInt64
	err = r.tx.QueryRowContext(ctx, `SELECT operation,request_hash,response_status,response_body FROM user_qr.idempotency_keys
 WHERE account_id=$1 AND idempotency_key=$2`, accountID, key).Scan(&storedOperation, &storedHash, &status, &body)
	if err != nil {
		return nil, translate(err)
	}
	if storedOperation != operation || !bytes.Equal(storedHash, hash) {
		return nil, fault.New(fault.Unprocessable, "IDEMPOTENCY_KEY_REUSED", "Idempotency key was used for another request.")
	}
	if !status.Valid || body == nil {
		return nil, fault.New(fault.Unavailable, "INCOMPLETE_REPLAY", "Stored response is incomplete.")
	}
	return body, nil
}
func (r *replayRepository) Save(ctx context.Context, accountID, key string, kind usecase.ResultKind, body []byte) error {
	status := 200
	switch kind {
	case usecase.Created:
		status = 201
	case usecase.NoContent:
		status = 204
	}
	_, err := r.tx.ExecContext(ctx, `UPDATE user_qr.idempotency_keys SET response_status=$3,response_body=$4::jsonb
 WHERE account_id=$1 AND idempotency_key=$2`, accountID, key, status, string(body))
	return translate(err)
}
