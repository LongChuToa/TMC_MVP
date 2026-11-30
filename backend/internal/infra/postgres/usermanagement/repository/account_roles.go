package repository

import (
	"context"
	"database/sql"
	"time"
	accountrole "TMC_MVP/internal/domain/account_role"
)

type grantRepository struct { tx *sql.Tx }

const grantColumns = `account_role_id,account_id,role_id,factory_id,granted_by,granted_at,revoked_by,revoked_at`
func scanGrant(row scanner) (*accountrole.AccountRole, error) {
	g := &accountrole.AccountRole{}
	err := row.Scan(&g.AccountRoleID, &g.AccountID, &g.RoleID, &g.FactoryID, &g.GrantedBy,
		&g.GrantedAt, &g.RevokedBy, &g.RevokedAt)
	return g, translate(err)
}
func (r *grantRepository) Create(ctx context.Context, g *accountrole.AccountRole) error {
	_, err := r.tx.ExecContext(ctx, `INSERT INTO user_qr.account_roles (`+grantColumns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		g.AccountRoleID, g.AccountID, g.RoleID, g.FactoryID, g.GrantedBy, g.GrantedAt, g.RevokedBy, g.RevokedAt)
	return translate(err)
}
func (r *grantRepository) FindByID(ctx context.Context, id string) (*accountrole.AccountRole, error) {
	return scanGrant(r.tx.QueryRowContext(ctx, `SELECT `+grantColumns+` FROM user_qr.account_roles WHERE account_role_id=$1`, id))
}
func (r *grantRepository) FindByAccountID(ctx context.Context, id string) ([]accountrole.AccountRole, error) {
	rows, err := r.tx.QueryContext(ctx, `SELECT `+grantColumns+` FROM user_qr.account_roles WHERE account_id=$1 ORDER BY granted_at,account_role_id`, id)
	if err != nil { return nil, translate(err) }
	defer rows.Close()
	items := []accountrole.AccountRole{}
	for rows.Next() { g, err := scanGrant(rows); if err != nil { return nil, err }; items = append(items, *g) }
	return items, translate(rows.Err())
}
func (r *grantRepository) Revoke(ctx context.Context, id, actor string, at time.Time) error {
	_, err := r.tx.ExecContext(ctx, `UPDATE user_qr.account_roles SET revoked_at=$3,revoked_by=$2 WHERE account_role_id=$1 AND revoked_at IS NULL`, id, actor, at)
	return translate(err)
}
func (r *grantRepository) HasPermission(ctx context.Context, accountID, code string, factoryID *string) (allowed bool, err error) {
	err = r.tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM user_qr.v_account_effective_permissions
 WHERE account_id=$1 AND permission_code=$2 AND (scope_factory_id IS NULL OR scope_factory_id=$3::uuid))`,
		accountID, code, factoryID).Scan(&allowed)
	return allowed, translate(err)
}
