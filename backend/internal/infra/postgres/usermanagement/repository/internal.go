package repository

import (
	"context"
	"database/sql"

	um "TMC_MVP/internal/usecase/usermanagement/model"
)

type internalReader struct { tx *sql.Tx }

func (r *internalReader) Basic(ctx context.Context, id string) (result um.BasicEmployee, err error) {
	err = r.tx.QueryRowContext(ctx, `SELECT employee_id,employee_code,full_name,factory_code,department,job_title,
 shift_code,status,version FROM user_qr.v_employee_basic WHERE employee_id=$1`, id).
		Scan(&result.EmployeeID, &result.EmployeeCode, &result.FullName, &result.FactoryCode,
			&result.Department, &result.JobTitle, &result.ShiftCode, &result.Status, &result.Version)
	return result, translate(err)
}
func (r *internalReader) AccessStatus(ctx context.Context, code string) (result um.AccessStatus, err error) {
	// Eligibility is defined by the database views, shared with the Edge projection.
	err = r.tx.QueryRowContext(ctx, `SELECT employee_code,factory_code,employee_status,active_key_id,may_enter
 FROM user_qr.v_access_status WHERE employee_code=$1`, code).
		Scan(&result.EmployeeCode, &result.FactoryCode, &result.EmployeeStatus, &result.ActiveKeyID, &result.MayEnter)
	return result, translate(err)
}
