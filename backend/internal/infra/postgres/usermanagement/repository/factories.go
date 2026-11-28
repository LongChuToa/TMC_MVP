package repository

import (
	"context"
	"database/sql"
	"TMC_MVP/internal/domain/factory"
)

type factoryRepository struct { tx *sql.Tx }

func scanFactory(row scanner) (*factory.Factory, error) {
	f := &factory.Factory{}
	err := row.Scan(&f.FactoryID, &f.Code, &f.Name, &f.Timezone, &f.CreatedAt)
	return f, translate(err)
}
func (r *factoryRepository) FindByID(ctx context.Context, id string) (*factory.Factory, error) {
	return scanFactory(r.tx.QueryRowContext(ctx, `SELECT factory_id,code,name,timezone,created_at FROM user_qr.factories WHERE factory_id=$1`, id))
}
func (r *factoryRepository) FindByCode(ctx context.Context, code string) (*factory.Factory, error) {
	return scanFactory(r.tx.QueryRowContext(ctx, `SELECT factory_id,code,name,timezone,created_at FROM user_qr.factories WHERE code=$1`, code))
}
func (r *factoryRepository) List(ctx context.Context) ([]factory.Factory, error) {
	rows, err := r.tx.QueryContext(ctx, `SELECT factory_id,code,name,timezone,created_at FROM user_qr.factories ORDER BY code`)
	if err != nil { return nil, translate(err) }
	defer rows.Close()
	items := []factory.Factory{}
	for rows.Next() { item, err := scanFactory(rows); if err != nil { return nil, err }; items = append(items, *item) }
	return items, translate(rows.Err())
}
