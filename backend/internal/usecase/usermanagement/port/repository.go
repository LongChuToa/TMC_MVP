package port

import (
	accountrole "TMC_MVP/internal/domain/account_role"
	"TMC_MVP/internal/domain/device"
	emergencytoken "TMC_MVP/internal/domain/emergency_token"
	"TMC_MVP/internal/domain/employee"
	"TMC_MVP/internal/domain/factory"
	qrcredential "TMC_MVP/internal/domain/qr_credential"
	refreshtoken "TMC_MVP/internal/domain/refresh_token"
	"TMC_MVP/internal/domain/role"
	useraccount "TMC_MVP/internal/domain/user_account"
	"TMC_MVP/internal/usecase/usermanagement/model"
	"context"
	"time"
)

type EmployeeRepository interface {
	employee.Repository
	LockByID(context.Context, string) (*employee.Employee, error)
}
type AccountRepository interface {
	useraccount.Repository
	LockByID(context.Context, string) (*useraccount.UserAccount, error)
	LockByUsername(context.Context, string) (*useraccount.UserAccount, error)
	LockByEmployeeID(context.Context, string) (*useraccount.UserAccount, error)
}
type AccessReader interface {
	accountrole.PermissionReader
	UsableEmployeeID(context.Context, string) (string, error)
}
type AuditWriter interface {
	Append(context.Context, model.AuditEntry) error
}
type AuditReader interface {
	History(context.Context, string, accountrole.PermissionScope, *model.AuditCursor, int) ([]model.AuditEntry, error)
}
type AuditRepository interface {
	AuditWriter
	AuditReader
}
type EventWriter interface {
	Append(context.Context, model.Event) error
}
type ReplayRepository interface {
	Claim(context.Context, string, string, string, []byte, time.Time) ([]byte, error)
	Save(context.Context, string, string, model.ResultKind, []byte) error
}
type CredentialRevoker interface {
	RevokeEmployee(context.Context, string, string, time.Time) ([]model.RevokedKey, error)
}
type EmergencyTokenRevoker interface {
	RevokeEmployee(context.Context, string, time.Time) ([]model.RevokedToken, error)
}
type DeviceRevoker interface {
	RevokeEmployee(context.Context, string, string, time.Time) ([]string, error)
}

type DeviceRepository interface {
	device.Repository
	DeviceRevoker
}
type CredentialRepository interface {
	qrcredential.Repository
	CredentialRevoker
}
type EmergencyTokenRepository interface {
	emergencytoken.Repository
	EmergencyTokenRevoker
}

type EdgeRepository interface {
	Snapshot(context.Context, string) (model.EdgeSnapshot, error)
	Events(context.Context, string, int64, int) (model.EdgeEventPage, error)
	Publish(context.Context) error
	ClaimUsage(context.Context, string, []byte, time.Time) (bool, error)
}
type InternalReader interface {
	Basic(context.Context, string) (model.BasicEmployee, error)
	AccessStatus(context.Context, string) (model.AccessStatus, error)
}

// All repositories supplied to a callback share one transaction.
type Repositories struct {
	Employees       EmployeeRepository
	Accounts        AccountRepository
	Factories       factory.Repository
	Roles           role.Repository
	Grants          accountrole.Repository
	Access          AccessReader
	Sessions        refreshtoken.Repository
	Audit           AuditRepository
	Events          EventWriter
	Replays         ReplayRepository
	Credentials     CredentialRepository
	EmergencyTokens EmergencyTokenRepository
	Devices         DeviceRepository
	Edge            EdgeRepository
	Internal        InternalReader
}
type UnitOfWork interface {
	Within(context.Context, func(Repositories) error) error
}

// Consumers that only read a projection or check a permission do not depend on mutations.
type FactoryReader interface {
	FindByID(context.Context, string) (*factory.Factory, error)
}
type PermissionChecker interface {
	HasPermission(context.Context, string, string, *string) (bool, error)
}
