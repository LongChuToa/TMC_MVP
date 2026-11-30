package repository

import (
	"TMC_MVP/internal/domain/device"
	"context"
	"database/sql"
	"time"
)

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
