package postgres

import (
	"context"
	"database/sql"
	"time"

	"TMC_MVP/internal/domain/device"
	emergencytoken "TMC_MVP/internal/domain/emergency_token"
	qrcredential "TMC_MVP/internal/domain/qr_credential"
	"TMC_MVP/internal/usecase"
)

type credentialRepository struct{ tx *sql.Tx }

func (r *credentialRepository) RevokeEmployee(ctx context.Context, id, reason string, at time.Time) ([]usecase.RevokedKey, error) {
	rows, err := r.tx.QueryContext(ctx, `UPDATE user_qr.qr_credentials SET status='REVOKED',revoked_at=$3,revoke_reason=$2
 WHERE employee_id=$1 AND status='ACTIVE' RETURNING credential_id,key_id`, id, reason, at)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()
	items := []usecase.RevokedKey{}
	for rows.Next() {
		var item usecase.RevokedKey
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

type deviceRepository struct{ tx *sql.Tx }

func (r *deviceRepository) RevokeEmployee(ctx context.Context, id, reason string, at time.Time) ([]string, error) {
	rows, err := r.tx.QueryContext(ctx, `UPDATE user_qr.devices SET status='REVOKED',revoked_at=$3,revoke_reason=$2
 WHERE employee_id=$1 AND status='ACTIVE' RETURNING device_id`, id, reason, at)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()
	items := []string{}
	for rows.Next() {
		var item string
		if err = rows.Scan(&item); err != nil {
			return nil, translate(err)
		}
		items = append(items, item)
	}
	return items, translate(rows.Err())
}

const deviceColumns = `device_id,employee_id,fingerprint_hash,platform,model,app_version,status,registered_at,last_seen_at,revoked_at,revoke_reason`

func scanDevice(row scanner) (*device.Device, error) {
	d := &device.Device{}
	err := row.Scan(&d.DeviceID, &d.EmployeeID, &d.FingerprintHash, &d.Platform, &d.Model, &d.AppVersion, &d.Status, &d.RegisteredAt, &d.LastSeenAt, &d.RevokedAt, &d.RevokeReason)
	return d, translate(err)
}
func (r *deviceRepository) Create(ctx context.Context, d *device.Device) error {
	_, err := r.tx.ExecContext(ctx, `INSERT INTO user_qr.devices (`+deviceColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, d.DeviceID, d.EmployeeID, d.FingerprintHash, d.Platform, d.Model, d.AppVersion, d.Status, d.RegisteredAt, d.LastSeenAt, d.RevokedAt, d.RevokeReason)
	return translate(err)
}
func (r *deviceRepository) FindByID(ctx context.Context, id string) (*device.Device, error) {
	return scanDevice(r.tx.QueryRowContext(ctx, `SELECT `+deviceColumns+` FROM user_qr.devices WHERE device_id=$1`, id))
}
func (r *deviceRepository) FindActiveByEmployeeID(ctx context.Context, id string) (*device.Device, error) {
	return scanDevice(r.tx.QueryRowContext(ctx, `SELECT `+deviceColumns+` FROM user_qr.devices WHERE employee_id=$1 AND status='ACTIVE'`, id))
}
func (r *deviceRepository) FindByEmployeeID(ctx context.Context, id string) ([]device.Device, error) {
	rows, err := r.tx.QueryContext(ctx, `SELECT `+deviceColumns+` FROM user_qr.devices WHERE employee_id=$1 ORDER BY registered_at,device_id`, id)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()
	items := []device.Device{}
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *d)
	}
	return items, translate(rows.Err())
}
func (r *deviceRepository) Revoke(ctx context.Context, id, reason string, at time.Time) error {
	_, err := r.tx.ExecContext(ctx, `UPDATE user_qr.devices SET status='REVOKED',revoked_at=$3,revoke_reason=$2 WHERE device_id=$1 AND status='ACTIVE'`, id, reason, at)
	return translate(err)
}

type emergencyTokenRepository struct{ tx *sql.Tx }

func (r *emergencyTokenRepository) RevokeEmployee(ctx context.Context, id string, at time.Time) ([]usecase.RevokedToken, error) {
	rows, err := r.tx.QueryContext(ctx, `UPDATE user_qr.emergency_tokens SET status='REVOKED',revoked_at=$2
 WHERE employee_id=$1 AND status='ISSUED' RETURNING token_id,encode(token_hash,'hex')`, id, at)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()
	items := []usecase.RevokedToken{}
	for rows.Next() {
		var item usecase.RevokedToken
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

// Include every live token first, then recent history. Never return raw secrets.
func (r *emergencyTokenRepository) RecentByEmployeeID(ctx context.Context, id string, at time.Time) ([]emergencytoken.EmergencyToken, error) {
	rows, err := r.tx.QueryContext(ctx, `SELECT `+emergencyColumns+` FROM user_qr.emergency_tokens
 WHERE employee_id=$1 ORDER BY (status='ISSUED' AND valid_until>$2) DESC,issued_at DESC,token_id LIMIT 100`, id, at)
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
