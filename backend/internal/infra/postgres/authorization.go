package postgres

import (
	"context"
	"database/sql"
	"errors"

	accountrole "TMC_MVP/internal/domain/account_role"
	"TMC_MVP/internal/domain/fault"
)

type accessRepository struct{ tx *sql.Tx }

func (r *accessRepository) UsableEmployeeID(ctx context.Context, id string) (employeeID string, err error) {
	err = r.tx.QueryRowContext(ctx, `SELECT a.employee_id FROM user_qr.user_accounts a JOIN user_qr.employees e
 ON e.employee_id=a.employee_id WHERE a.account_id=$1 AND a.status='ACTIVE' AND e.status IN ('ACTIVE','ON_LEAVE')`, id).Scan(&employeeID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fault.Unauthenticated
	}
	return employeeID, translate(err)
}
func (r *accessRepository) PermissionScope(ctx context.Context, id, code string) (scope accountrole.PermissionScope, err error) {
	scope.FactoryIDs = []string{}
	rows, err := r.tx.QueryContext(ctx, `SELECT DISTINCT scope_factory_id FROM user_qr.v_account_effective_permissions WHERE account_id=$1 AND permission_code=$2`, id, code)
	if err != nil {
		return scope, translate(err)
	}
	defer rows.Close()
	for rows.Next() {
		var factoryID *string
		if err = rows.Scan(&factoryID); err != nil {
			return scope, translate(err)
		}
		if factoryID == nil {
			scope.AllFactories = true
		} else {
			scope.FactoryIDs = append(scope.FactoryIDs, *factoryID)
		}
	}
	return scope, translate(rows.Err())
}
