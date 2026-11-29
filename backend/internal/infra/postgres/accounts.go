package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	accountrole "TMC_MVP/internal/domain/account_role"
	"TMC_MVP/internal/domain/fault"
	refreshtoken "TMC_MVP/internal/domain/refresh_token"
	"TMC_MVP/internal/domain/role"
	useraccount "TMC_MVP/internal/domain/user_account"
	"TMC_MVP/internal/usecase"
)

type grantRepository struct{ tx *sql.Tx }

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
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()
	items := []accountrole.AccountRole{}
	for rows.Next() {
		g, err := scanGrant(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *g)
	}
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

type accountRepository struct{ tx *sql.Tx }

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
	if errors.Is(err, sql.ErrNoRows) {
		return fault.Stale
	}
	return translate(err)
}

var _ usecase.AccountRepository = (*accountRepository)(nil)

type roleRepository struct{ tx *sql.Tx }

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
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()
	items := []role.Role{}
	for rows.Next() {
		item, err := scanRole(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *item)
	}
	return items, translate(rows.Err())
}

type sessionRepository struct{ tx *sql.Tx }

func (r *sessionRepository) Create(ctx context.Context, t *refreshtoken.RefreshToken) error {
	_, err := r.tx.ExecContext(ctx, `INSERT INTO user_qr.refresh_tokens
 (token_id,account_id,family_id,token_hash,issued_at,expires_at,user_agent,source_ip)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8::inet)`, t.TokenID, t.AccountID, t.FamilyID, t.TokenHash,
		t.IssuedAt, t.ExpiresAt, t.UserAgent, t.SourceIP)
	return translate(err)
}
func (r *sessionRepository) FindByHash(ctx context.Context, hash []byte) (*refreshtoken.RefreshToken, error) {
	// Account-before-session locking serializes login, refresh, logout and disable.
	var accountID string
	if err := r.tx.QueryRowContext(ctx, `SELECT account_id FROM user_qr.refresh_tokens WHERE token_hash=$1`, hash).Scan(&accountID); err != nil {
		return nil, translate(err)
	}
	if _, err := (&accountRepository{r.tx}).LockByID(ctx, accountID); err != nil {
		return nil, err
	}
	t := &refreshtoken.RefreshToken{}
	err := r.tx.QueryRowContext(ctx, `SELECT token_id,account_id,family_id,token_hash,issued_at,expires_at,
 replaced_by,revoked_at,revoke_reason,user_agent,source_ip::text FROM user_qr.refresh_tokens WHERE token_hash=$1 FOR UPDATE`, hash).
		Scan(&t.TokenID, &t.AccountID, &t.FamilyID, &t.TokenHash, &t.IssuedAt, &t.ExpiresAt,
			&t.ReplacedBy, &t.RevokedAt, &t.RevokeReason, &t.UserAgent, &t.SourceIP)
	return t, translate(err)
}
func (r *sessionRepository) MarkRotated(ctx context.Context, id, replacement string, at time.Time) error {
	_, err := r.tx.ExecContext(ctx, `UPDATE user_qr.refresh_tokens SET replaced_by=$2,revoked_at=$3,
 revoke_reason='ROTATED' WHERE token_id=$1 AND revoked_at IS NULL`, id, replacement, at)
	return translate(err)
}
func (r *sessionRepository) RevokeFamily(ctx context.Context, familyID string, reason refreshtoken.RevokeReason, at time.Time) error {
	// Keep ROTATED rows and their replaced_by evidence intact to satisfy the CHECK.
	_, err := r.tx.ExecContext(ctx, `UPDATE user_qr.refresh_tokens SET revoked_at=$3,revoke_reason=$2 WHERE family_id=$1 AND revoked_at IS NULL`, familyID, reason, at)
	return translate(err)
}
func (r *sessionRepository) RevokeByAccountID(ctx context.Context, accountID string, reason refreshtoken.RevokeReason, at time.Time) error {
	_, err := r.tx.ExecContext(ctx, `UPDATE user_qr.refresh_tokens SET revoked_at=$3,revoke_reason=$2 WHERE account_id=$1 AND revoked_at IS NULL`, accountID, reason, at)
	return translate(err)
}
