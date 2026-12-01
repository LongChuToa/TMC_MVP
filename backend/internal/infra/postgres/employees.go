package postgres

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"TMC_MVP/internal/domain/employee"
	"TMC_MVP/internal/domain/factory"
	"TMC_MVP/internal/domain/fault"
	"TMC_MVP/internal/usecase"
)

type employeeRepository struct{ tx *sql.Tx }

const employeeColumns = `employee_id,employee_code,factory_id,full_name,work_email,phone_number,
 national_id_ciphertext,national_id_hash,department,job_title,shift_code,hr_external_id,status,
 hired_on,terminated_on,version,created_at,updated_at,created_by,updated_by`

func scanEmployee(row scanner) (*employee.Employee, error) {
	e := &employee.Employee{}
	err := row.Scan(&e.EmployeeID, &e.EmployeeCode, &e.FactoryID, &e.FullName, &e.WorkEmail, &e.PhoneNumber,
		&e.NationalIDCiphertext, &e.NationalIDHash, &e.Department, &e.JobTitle, &e.ShiftCode,
		&e.HRExternalID, &e.Status, &e.HiredOn, &e.TerminatedOn, &e.Version,
		&e.CreatedAt, &e.UpdatedAt, &e.CreatedBy, &e.UpdatedBy)
	return e, translate(err)
}
func (r *employeeRepository) Create(ctx context.Context, e *employee.Employee) error {
	_, err := r.tx.ExecContext(ctx, `INSERT INTO user_qr.employees (`+employeeColumns+`)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)`,
		e.EmployeeID, e.EmployeeCode, e.FactoryID, e.FullName, e.WorkEmail, e.PhoneNumber,
		e.NationalIDCiphertext, e.NationalIDHash, e.Department, e.JobTitle, e.ShiftCode, e.HRExternalID,
		e.Status, e.HiredOn, e.TerminatedOn, e.Version, e.CreatedAt, e.UpdatedAt, e.CreatedBy, e.UpdatedBy)
	return translate(err)
}
func (r *employeeRepository) FindByID(ctx context.Context, id string) (*employee.Employee, error) {
	return scanEmployee(r.tx.QueryRowContext(ctx, `SELECT `+employeeColumns+` FROM user_qr.employees WHERE employee_id=$1`, id))
}
func (r *employeeRepository) FindByCode(ctx context.Context, code string) (*employee.Employee, error) {
	return scanEmployee(r.tx.QueryRowContext(ctx, `SELECT `+employeeColumns+` FROM user_qr.employees WHERE employee_code=$1`, code))
}
func (r *employeeRepository) LockByID(ctx context.Context, id string) (*employee.Employee, error) {
	return scanEmployee(r.tx.QueryRowContext(ctx, `SELECT `+employeeColumns+` FROM user_qr.employees WHERE employee_id=$1 FOR UPDATE`, id))
}
func (r *employeeRepository) Update(ctx context.Context, e *employee.Employee, expected int) error {
	err := r.tx.QueryRowContext(ctx, `UPDATE user_qr.employees SET full_name=$1,work_email=$2,phone_number=$3,
 national_id_ciphertext=$4,national_id_hash=$5,department=$6,job_title=$7,shift_code=$8,hr_external_id=$9,
 status=$10,terminated_on=$11,updated_by=$12,updated_at=now(),version=version+1
 WHERE employee_id=$13 AND version=$14 AND status<>'TERMINATED' RETURNING version,updated_at`,
		e.FullName, e.WorkEmail, e.PhoneNumber, e.NationalIDCiphertext, e.NationalIDHash, e.Department,
		e.JobTitle, e.ShiftCode, e.HRExternalID, e.Status, e.TerminatedOn, e.UpdatedBy, e.EmployeeID, expected).Scan(&e.Version, &e.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return fault.Stale
	}
	return translate(err)
}
func (r *employeeRepository) Search(ctx context.Context, f employee.Filter) (*employee.Page, error) {
	p := &parameters{}
	where := []string{p.scope("factory_id", f.FactoryIDs == nil, f.FactoryIDs)}
	if f.FactoryID != nil {
		where = append(where, "factory_id="+p.add(*f.FactoryID)+"::uuid")
	}
	if f.Status != nil {
		where = append(where, "status="+p.add(*f.Status)+"::user_qr.employee_status")
	}
	if f.ShiftCode != "" {
		where = append(where, "shift_code="+p.add(f.ShiftCode))
	}
	if f.Cursor != "" {
		where = append(where, "employee_code>"+p.add(f.Cursor))
	}
	if f.Query != "" {
		value := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(f.Query) + "%"
		term := p.add(value)
		where = append(where, "(employee_code ILIKE "+term+" OR full_name ILIKE "+term+")")
	}
	query := `SELECT ` + employeeColumns + ` FROM user_qr.employees WHERE ` + strings.Join(where, " AND ") + ` ORDER BY employee_code LIMIT ` + p.add(f.Limit+1)
	rows, err := r.tx.QueryContext(ctx, query, p.values...)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()
	page := &employee.Page{Items: []employee.Employee{}}
	for rows.Next() {
		e, err := scanEmployee(rows)
		if err != nil {
			return nil, err
		}
		page.Items = append(page.Items, *e)
	}
	if err = rows.Err(); err != nil {
		return nil, translate(err)
	}
	if len(page.Items) > f.Limit {
		cursor := page.Items[f.Limit-1].EmployeeCode
		page.NextCursor, page.Items = &cursor, page.Items[:f.Limit]
	}
	return page, nil
}

var _ usecase.EmployeeRepository = (*employeeRepository)(nil)

type factoryRepository struct{ tx *sql.Tx }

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
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()
	items := []factory.Factory{}
	for rows.Next() {
		item, err := scanFactory(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *item)
	}
	return items, translate(rows.Err())
}

type internalReader struct{ tx *sql.Tx }

func (r *internalReader) Basic(ctx context.Context, id string) (result usecase.BasicEmployee, err error) {
	err = r.tx.QueryRowContext(ctx, `SELECT employee_id,employee_code,full_name,factory_code,department,job_title,
 shift_code,status,version FROM user_qr.v_employee_basic WHERE employee_id=$1`, id).
		Scan(&result.EmployeeID, &result.EmployeeCode, &result.FullName, &result.FactoryCode,
			&result.Department, &result.JobTitle, &result.ShiftCode, &result.Status, &result.Version)
	return result, translate(err)
}
func (r *internalReader) AccessStatus(ctx context.Context, code string) (result usecase.AccessStatus, err error) {
	// Eligibility is defined by the database views, shared with the Edge projection.
	err = r.tx.QueryRowContext(ctx, `SELECT employee_code,factory_code,employee_status,active_key_id,may_enter
 FROM user_qr.v_access_status WHERE employee_code=$1`, code).
		Scan(&result.EmployeeCode, &result.FactoryCode, &result.EmployeeStatus, &result.ActiveKeyID, &result.MayEnter)
	return result, translate(err)
}
