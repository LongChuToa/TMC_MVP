package repository

import (
	"context"
	"database/sql"
	"time"
	um "TMC_MVP/internal/usecase/usermanagement/model"
)

type credentialRevoker struct { tx *sql.Tx }

func (r *credentialRevoker) RevokeEmployee(ctx context.Context, id, reason string, at time.Time) ([]um.RevokedKey, error) {
	rows, err := r.tx.QueryContext(ctx, `UPDATE user_qr.qr_credentials SET status='REVOKED',revoked_at=$3,revoke_reason=$2
 WHERE employee_id=$1 AND status='ACTIVE' RETURNING credential_id,key_id`, id, reason, at)
	if err != nil { return nil, translate(err) }
	defer rows.Close()
	items := []um.RevokedKey{}
	for rows.Next() { var item um.RevokedKey; if err = rows.Scan(&item.ID, &item.KeyID); err != nil { return nil, translate(err) }; items = append(items, item) }
	return items, translate(rows.Err())
}
