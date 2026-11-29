package postgres

import (
	"context"
	"database/sql"

	"gorm.io/gorm"

	"TMC_MVP/internal/infra/postgres/dberror"
	"TMC_MVP/internal/usecase"
)

func newRepositories(tx *sql.Tx) usecase.Repositories {
	return usecase.Repositories{
		Employees: &employeeRepository{tx}, Accounts: &accountRepository{tx},
		Factories: &factoryRepository{tx}, Roles: &roleRepository{tx},
		Grants: &grantRepository{tx}, Access: &accessRepository{tx},
		Sessions: &sessionRepository{tx}, Audit: &auditRepository{tx},
		Events: &eventWriter{tx}, Replays: &replayRepository{tx},
		Credentials: &credentialRepository{tx}, EmergencyTokens: &emergencyTokenRepository{tx},
		Devices: &deviceRepository{tx}, Internal: &internalReader{tx},
		Edge: &edgeRepository{tx},
	}
}

type UnitOfWork struct{ db *sql.DB }

func NewUnitOfWork(db *gorm.DB) (*UnitOfWork, error) {
	pool, err := db.DB()
	if err != nil {
		return nil, err
	}
	return &UnitOfWork{db: pool}, nil
}

func (u *UnitOfWork) Within(ctx context.Context, fn func(usecase.Repositories) error) error {
	tx, err := u.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return dberror.Translate(err)
	}
	defer tx.Rollback()
	r := newRepositories(tx)
	if err = fn(r); err != nil {
		return dberror.Translate(err)
	}
	return dberror.Translate(tx.Commit())
}

var _ usecase.UnitOfWork = (*UnitOfWork)(nil)
