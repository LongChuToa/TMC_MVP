package repository

import (
	"context"
	"database/sql"
	"time"
)

type deviceRevoker struct { tx *sql.Tx }

func (r *deviceRevoker) RevokeEmployee(ctx context.Context, id, reason string, at time.Time) ([]string, error) {
	rows, err := r.tx.QueryContext(ctx, `UPDATE user_qr.devices SET status='REVOKED',revoked_at=$3,revoke_reason=$2
 WHERE employee_id=$1 AND status='ACTIVE' RETURNING device_id`, id, reason, at)
	if err != nil { return nil, translate(err) }
	defer rows.Close()
	items := []string{}
	for rows.Next() { var item string; if err = rows.Scan(&item); err != nil { return nil, translate(err) }; items = append(items, item) }
	return items, translate(rows.Err())
}
