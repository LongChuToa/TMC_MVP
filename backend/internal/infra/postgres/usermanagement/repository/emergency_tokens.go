package repository

import (
	emergencytoken "TMC_MVP/internal/domain/emergency_token"
	um "TMC_MVP/internal/usecase/usermanagement/model"
	"context"
	"database/sql"
	"time"
)

type emergencyTokenRepository struct{ tx *sql.Tx }

func (r *emergencyTokenRepository) RevokeEmployee(ctx context.Context, id string, at time.Time) ([]um.RevokedToken, error) {
	rows, err := r.tx.QueryContext(ctx, `UPDATE user_qr.emergency_tokens SET status='REVOKED',revoked_at=$2
 WHERE employee_id=$1 AND status='ISSUED' RETURNING token_id,encode(token_hash,'hex')`, id, at)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()
	items := []um.RevokedToken{}
	for rows.Next() {
		var item um.RevokedToken
		if err = rows.Scan(&item.ID, &item.HashHex); err != nil {
			return nil, translate(err)
		}
		items = append(items, item)
	}
	return items, translate(rows.Err())
}

const emergencyColumns = `token_id,credential_id,employee_id,token_hash,status,valid_from,valid_until,issued_at,used_at,used_at_factory_id,revoked_at`

func scanEmergency(row scanner) (*emergencytoken.EmergencyToken, error) {
	t := &emergencytoken.EmergencyToken{}
	err := row.Scan(&t.TokenID, &t.CredentialID, &t.EmployeeID, &t.TokenHash, &t.Status, &t.ValidFrom, &t.ValidUntil, &t.IssuedAt, &t.UsedAt, &t.UsedAtFactoryID, &t.RevokedAt)
	return t, translate(err)
}
func (r *emergencyTokenRepository) CreateBatch(ctx context.Context, tokens []emergencytoken.EmergencyToken) error {
	for _, t := range tokens {
		_, err := r.tx.ExecContext(ctx, `INSERT INTO user_qr.emergency_tokens (`+emergencyColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, t.TokenID, t.CredentialID, t.EmployeeID, t.TokenHash, t.Status, t.ValidFrom, t.ValidUntil, t.IssuedAt, t.UsedAt, t.UsedAtFactoryID, t.RevokedAt)
		if err != nil {
			return translate(err)
		}
	}
	return nil
}
func (r *emergencyTokenRepository) FindByHash(ctx context.Context, hash []byte) (*emergencytoken.EmergencyToken, error) {
	return scanEmergency(r.tx.QueryRowContext(ctx, `SELECT `+emergencyColumns+` FROM user_qr.emergency_tokens WHERE token_hash=$1 FOR UPDATE`, hash))
}
func (r *emergencyTokenRepository) FindLiveByEmployeeID(ctx context.Context, id string, at time.Time) ([]emergencytoken.EmergencyToken, error) {
	rows, err := r.tx.QueryContext(ctx, `SELECT `+emergencyColumns+` FROM user_qr.emergency_tokens WHERE employee_id=$1 AND status='ISSUED' AND valid_until>$2 ORDER BY token_id`, id, at)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()
	items := []emergencytoken.EmergencyToken{}
	for rows.Next() {
		t, err := scanEmergency(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *t)
	}
	return items, translate(rows.Err())
}
func (r *emergencyTokenRepository) MarkUsed(ctx context.Context, id, factoryID string, at time.Time) error {
	_, err := r.tx.ExecContext(ctx, `UPDATE user_qr.emergency_tokens SET status='USED',used_at=$3,used_at_factory_id=$2 WHERE token_id=$1 AND status='ISSUED'`, id, factoryID, at)
	return translate(err)
}
func (r *emergencyTokenRepository) RevokeByCredentialID(ctx context.Context, id string, at time.Time) error {
	_, err := r.tx.ExecContext(ctx, `UPDATE user_qr.emergency_tokens SET status='REVOKED',revoked_at=$2 WHERE credential_id=$1 AND status='ISSUED'`, id, at)
	return translate(err)
}
