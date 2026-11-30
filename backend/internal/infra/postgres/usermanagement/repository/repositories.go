package repository

import (
	"TMC_MVP/internal/usecase/usermanagement/port"
	"database/sql"
)

func New(tx *sql.Tx) port.Repositories {
	return port.Repositories{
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
