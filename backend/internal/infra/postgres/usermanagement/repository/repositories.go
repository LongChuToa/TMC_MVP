package repository

import (
	"database/sql"
	"TMC_MVP/internal/usecase/usermanagement/port"
)

func New(tx *sql.Tx) port.Repositories {
	return port.Repositories{
		Employees: &employeeRepository{tx}, Accounts: &accountRepository{tx},
		Factories: &factoryRepository{tx}, Roles: &roleRepository{tx},
		Grants: &grantRepository{tx}, Access: &accessRepository{tx},
		Sessions: &sessionRepository{tx}, Audit: &auditRepository{tx},
		Events: &eventWriter{tx}, Replays: &replayRepository{tx},
		Credentials: &credentialRevoker{tx}, EmergencyTokens: &emergencyTokenRevoker{tx},
		Devices: &deviceRevoker{tx}, Internal: &internalReader{tx},
	}
}
