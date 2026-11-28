package dberror

import (
	"TMC_MVP/internal/domain/fault"
	"database/sql"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
)

func Translate(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return fault.Missing
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505":
			code, message := "DUPLICATE_EMPLOYEE", "Employee already exists."
			switch pg.ConstraintName {
			case "uq_user_accounts_username":
				code, message = "DUPLICATE_USERNAME", "Username already exists."
			case "uq_account_roles_active":
				code, message = "ROLE_ALREADY_GRANTED", "Role is already granted."
			case "uq_devices_active_fingerprint":
				code, message = "DEVICE_ALREADY_BOUND", "This device fingerprint is already registered to another employee."
			case "uq_qr_credentials_public_key", "uq_qr_credentials_key_id":
				code, message = "KEY_ALREADY_REGISTERED", "QR signing key is already registered."
			case "uq_devices_one_active_per_employee", "uq_qr_credentials_one_active":
				code, message = "CONCURRENT_UPDATE", "An active device or credential already exists."
			}
			return fault.New(fault.Conflict, code, message)
		case "23503":
			return fault.Missing
		case "23514", "22001", "22P02", "22007", "22008":
			return fault.Validation("Request violates data constraints.")
		case "40001", "40P01", "55P03":
			return fault.New(fault.Conflict, "CONCURRENT_UPDATE", "Concurrent update; retry the request.")
		}
	}
	return err
}
