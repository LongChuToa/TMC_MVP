package repository

import (
	"context"
	"database/sql"
	"TMC_MVP/internal/domain/role"
)

type roleRepository struct { tx *sql.Tx }

func scanRole(row scanner) (*role.Role, error) {
	r := &role.Role{}
	err := row.Scan(&r.RoleID, &r.Code, &r.Name, &r.Description, &r.IsSystem, &r.CreatedAt)
	return r, translate(err)
}
func (r *roleRepository) FindByID(ctx context.Context, id string) (*role.Role, error) {
	return scanRole(r.tx.QueryRowContext(ctx, `SELECT role_id,code,name,description,is_system,created_at FROM user_qr.roles WHERE role_id=$1`, id))
}
func (r *roleRepository) FindByCode(ctx context.Context, code string) (*role.Role, error) {
	return scanRole(r.tx.QueryRowContext(ctx, `SELECT role_id,code,name,description,is_system,created_at FROM user_qr.roles WHERE code=$1`, code))
}
func (r *roleRepository) List(ctx context.Context) ([]role.Role, error) {
	rows, err := r.tx.QueryContext(ctx, `SELECT role_id,code,name,description,is_system,created_at FROM user_qr.roles ORDER BY code`)
	if err != nil { return nil, translate(err) }
	defer rows.Close()
	items := []role.Role{}
	for rows.Next() { item, err := scanRole(rows); if err != nil { return nil, err }; items = append(items, *item) }
	return items, translate(rows.Err())
}
