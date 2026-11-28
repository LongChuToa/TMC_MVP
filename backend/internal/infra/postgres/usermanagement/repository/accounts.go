package repository

import (
	"context"
	"database/sql"
	"errors"

	"TMC_MVP/internal/domain/fault"
	useraccount "TMC_MVP/internal/domain/user_account"
	um "TMC_MVP/internal/usecase/usermanagement/port"
)

type accountRepository struct { tx *sql.Tx }
const accountColumns = `account_id,employee_id,username,password_hash,status,failed_login_count,locked_until,
 mfa_enabled,last_login_at,password_changed_at,version,created_at,updated_at`

func scanAccount(row scanner) (*useraccount.UserAccount, error) {
	a := &useraccount.UserAccount{}
	err := row.Scan(&a.AccountID, &a.EmployeeID, &a.Username, &a.PasswordHash, &a.Status,
		&a.FailedLoginCount, &a.LockedUntil, &a.MFAEnabled, &a.LastLoginAt, &a.PasswordChangedAt,
		&a.Version, &a.CreatedAt, &a.UpdatedAt)
	return a, translate(err)
}
func (r *accountRepository) Create(ctx context.Context, a *useraccount.UserAccount) error {
	_, err := r.tx.ExecContext(ctx, `INSERT INTO user_qr.user_accounts (`+accountColumns+`)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`, a.AccountID, a.EmployeeID, a.Username, a.PasswordHash,
		a.Status, a.FailedLoginCount, a.LockedUntil, a.MFAEnabled, a.LastLoginAt, a.PasswordChangedAt,
		a.Version, a.CreatedAt, a.UpdatedAt)
	return translate(err)
}
func (r *accountRepository) FindByID(ctx context.Context, id string) (*useraccount.UserAccount, error) {
	return scanAccount(r.tx.QueryRowContext(ctx, `SELECT `+accountColumns+` FROM user_qr.user_accounts WHERE account_id=$1`, id))
}
func (r *accountRepository) FindByEmployeeID(ctx context.Context, id string) (*useraccount.UserAccount, error) {
	return scanAccount(r.tx.QueryRowContext(ctx, `SELECT `+accountColumns+` FROM user_qr.user_accounts WHERE employee_id=$1`, id))
}
func (r *accountRepository) FindByUsername(ctx context.Context, name string) (*useraccount.UserAccount, error) {
	return scanAccount(r.tx.QueryRowContext(ctx, `SELECT `+accountColumns+` FROM user_qr.user_accounts WHERE lower(username)=lower($1)`, name))
}
func (r *accountRepository) LockByID(ctx context.Context, id string) (*useraccount.UserAccount, error) {
	return scanAccount(r.tx.QueryRowContext(ctx, `SELECT `+accountColumns+` FROM user_qr.user_accounts WHERE account_id=$1 FOR UPDATE`, id))
}
func (r *accountRepository) LockByEmployeeID(ctx context.Context, id string) (*useraccount.UserAccount, error) {
	return scanAccount(r.tx.QueryRowContext(ctx, `SELECT `+accountColumns+` FROM user_qr.user_accounts WHERE employee_id=$1 FOR UPDATE`, id))
}
func (r *accountRepository) LockByUsername(ctx context.Context, name string) (*useraccount.UserAccount, error) {
	return scanAccount(r.tx.QueryRowContext(ctx, `SELECT `+accountColumns+` FROM user_qr.user_accounts WHERE lower(username)=lower($1) FOR UPDATE`, name))
}
func (r *accountRepository) Update(ctx context.Context, a *useraccount.UserAccount, expected int) error {
	err := r.tx.QueryRowContext(ctx, `UPDATE user_qr.user_accounts SET username=$1,password_hash=$2,status=$3,
 failed_login_count=$4,locked_until=$5,mfa_enabled=$6,last_login_at=$7,password_changed_at=$8,
 updated_at=now(),version=version+1 WHERE account_id=$9 AND version=$10 RETURNING version,updated_at`,
		a.Username, a.PasswordHash, a.Status, a.FailedLoginCount, a.LockedUntil, a.MFAEnabled,
		a.LastLoginAt, a.PasswordChangedAt, a.AccountID, expected).Scan(&a.Version, &a.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) { return fault.Stale }
	return translate(err)
}

var _ um.AccountRepository = (*accountRepository)(nil)
