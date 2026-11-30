package userpostgres

import (
	"context"
	"database/sql"
	"TMC_MVP/internal/infra/postgres/dberror"
	"TMC_MVP/internal/infra/postgres/usermanagement/repository"
	"TMC_MVP/internal/usecase/usermanagement/port"
	"gorm.io/gorm"
)

type UnitOfWork struct { db *sql.DB }

func NewUnitOfWork(db *gorm.DB) (*UnitOfWork, error) {
	pool, err := db.DB()
	if err != nil { return nil, err }
	return &UnitOfWork{db: pool}, nil
}

func (u *UnitOfWork) Within(ctx context.Context, fn func(port.Repositories) error) error {
	tx, err := u.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil { return dberror.Translate(err) }
	defer tx.Rollback()
	r := repository.New(tx)
	if err = fn(r); err != nil { return dberror.Translate(err) }
	return dberror.Translate(tx.Commit())
}

var _ port.UnitOfWork = (*UnitOfWork)(nil)
