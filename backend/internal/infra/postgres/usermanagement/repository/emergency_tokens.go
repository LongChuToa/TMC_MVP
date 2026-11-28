package repository

import (
	"context"
	"database/sql"
	"time"
	um "TMC_MVP/internal/usecase/usermanagement/model"
)

type emergencyTokenRevoker struct { tx *sql.Tx }

func (r *emergencyTokenRevoker) RevokeEmployee(ctx context.Context, id string, at time.Time) ([]um.RevokedToken, error) {
	rows, err := r.tx.QueryContext(ctx, `UPDATE user_qr.emergency_tokens SET status='REVOKED',revoked_at=$2
 WHERE employee_id=$1 AND status='ISSUED' RETURNING token_id,encode(token_hash,'hex')`, id, at)
	if err != nil { return nil, translate(err) }
	defer rows.Close()
	items := []um.RevokedToken{}
	for rows.Next() { var item um.RevokedToken; if err = rows.Scan(&item.ID, &item.HashHex); err != nil { return nil, translate(err) }; items = append(items, item) }
	return items, translate(rows.Err())
}
