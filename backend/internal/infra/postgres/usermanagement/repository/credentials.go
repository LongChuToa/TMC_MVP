package repository

import (
	qrcredential "TMC_MVP/internal/domain/qr_credential"
	um "TMC_MVP/internal/usecase/usermanagement/model"
	"context"
	"database/sql"
	"time"
)

type credentialRepository struct{ tx *sql.Tx }

func (r *credentialRepository) RevokeEmployee(ctx context.Context, id, reason string, at time.Time) ([]um.RevokedKey, error) {
	rows, err := r.tx.QueryContext(ctx, `UPDATE user_qr.qr_credentials SET status='REVOKED',revoked_at=$3,revoke_reason=$2
 WHERE employee_id=$1 AND status='ACTIVE' RETURNING credential_id,key_id`, id, reason, at)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()
	items := []um.RevokedKey{}
	for rows.Next() {
		var item um.RevokedKey
		if err = rows.Scan(&item.ID, &item.KeyID); err != nil {
			return nil, translate(err)
		}
		items = append(items, item)
	}
	return items, translate(rows.Err())
}

const credentialColumns = `credential_id,key_id,employee_id,device_id,algorithm,public_key,token_ttl_seconds,status,issued_at,not_after,replaces_credential_id,rotated_at,revoked_at,revoke_reason`

func scanCredential(row scanner) (*qrcredential.QRCredential, error) {
	c := &qrcredential.QRCredential{}
	err := row.Scan(&c.CredentialID, &c.KeyID, &c.EmployeeID, &c.DeviceID, &c.Algorithm, &c.PublicKey, &c.TokenTTLSeconds, &c.Status, &c.IssuedAt, &c.NotAfter, &c.ReplacesCredentialID, &c.RotatedAt, &c.RevokedAt, &c.RevokeReason)
	return c, translate(err)
}
func (r *credentialRepository) Create(ctx context.Context, c *qrcredential.QRCredential) error {
	_, err := r.tx.ExecContext(ctx, `INSERT INTO user_qr.qr_credentials (`+credentialColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, c.CredentialID, c.KeyID, c.EmployeeID, c.DeviceID, c.Algorithm, c.PublicKey, c.TokenTTLSeconds, c.Status, c.IssuedAt, c.NotAfter, c.ReplacesCredentialID, c.RotatedAt, c.RevokedAt, c.RevokeReason)
	return translate(err)
}
func (r *credentialRepository) FindByID(ctx context.Context, id string) (*qrcredential.QRCredential, error) {
	return scanCredential(r.tx.QueryRowContext(ctx, `SELECT `+credentialColumns+` FROM user_qr.qr_credentials WHERE credential_id=$1`, id))
}
func (r *credentialRepository) FindByKeyID(ctx context.Context, id string) (*qrcredential.QRCredential, error) {
	return scanCredential(r.tx.QueryRowContext(ctx, `SELECT `+credentialColumns+` FROM user_qr.qr_credentials WHERE key_id=$1`, id))
}
func (r *credentialRepository) FindActiveByEmployeeID(ctx context.Context, id string) (*qrcredential.QRCredential, error) {
	return scanCredential(r.tx.QueryRowContext(ctx, `SELECT `+credentialColumns+` FROM user_qr.qr_credentials WHERE employee_id=$1 AND status='ACTIVE'`, id))
}
func (r *credentialRepository) MarkRotated(ctx context.Context, id string, at time.Time) error {
	_, err := r.tx.ExecContext(ctx, `UPDATE user_qr.qr_credentials SET status='ROTATED',rotated_at=$2 WHERE credential_id=$1 AND status='ACTIVE'`, id, at)
	return translate(err)
}
func (r *credentialRepository) Revoke(ctx context.Context, id, reason string, at time.Time) error {
	_, err := r.tx.ExecContext(ctx, `UPDATE user_qr.qr_credentials SET status='REVOKED',revoked_at=$3,revoke_reason=$2 WHERE credential_id=$1 AND status='ACTIVE'`, id, reason, at)
	return translate(err)
}
