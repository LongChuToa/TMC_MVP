package usecase

import (
	"context"
	"time"

	accountrole "TMC_MVP/internal/domain/account_role"
	"TMC_MVP/internal/domain/device"
	emergencytoken "TMC_MVP/internal/domain/emergency_token"
	"TMC_MVP/internal/domain/employee"
	"TMC_MVP/internal/domain/factory"
	qrcredential "TMC_MVP/internal/domain/qr_credential"
	refreshtoken "TMC_MVP/internal/domain/refresh_token"
	"TMC_MVP/internal/domain/role"
	useraccount "TMC_MVP/internal/domain/user_account"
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
	EffectivePermissions(context.Context, string) (map[string][]string, error)
}
type AuditWriter interface {
	Append(context.Context, AuditEntry) error
}
type AuditReader interface {
	History(context.Context, string, accountrole.PermissionScope, *AuditCursor, int) ([]AuditEntry, error)
}
type AuditRepository interface {
	AuditWriter
	AuditReader
}
type EventWriter interface {
	Append(context.Context, Event) error
}
type ReplayRepository interface {
	Claim(context.Context, string, string, string, []byte, time.Time) ([]byte, error)
	Save(context.Context, string, string, ResultKind, []byte) error
}
type DeviceRepository interface {
	device.Repository
	RevokeEmployee(context.Context, string, string, time.Time) ([]string, error)
}
type CredentialRepository interface {
	qrcredential.Repository
	RevokeEmployee(context.Context, string, string, time.Time) ([]RevokedKey, error)
}
type EmergencyTokenRepository interface {
	emergencytoken.Repository
	RevokeEmployee(context.Context, string, time.Time) ([]RevokedToken, error)
	RecentByEmployeeID(context.Context, string, time.Time) ([]emergencytoken.EmergencyToken, error)
}

type EdgeRepository interface {
	Snapshot(context.Context, string) (EdgeSnapshot, error)
	Events(context.Context, string, int64, int) (EdgeEventPage, error)
	Publish(context.Context) error
	ClaimUsage(context.Context, string, []byte, time.Time) (bool, error)
}
type InternalReader interface {
	Basic(context.Context, string) (BasicEmployee, error)
	AccessStatus(context.Context, string) (AccessStatus, error)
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

type PermissionChecker interface {
	HasPermission(context.Context, string, string, *string) (bool, error)
}

type PasswordHasher interface{ Hash(string) string }
type PasswordVerifier interface{ Verify(string, string) bool }

type TokenIssuer interface {
	Issue(string, time.Time) (string, error)
}
type TokenVerifier interface {
	Verify(string, time.Time) (string, error)
}
type NationalIDEncryptor interface {
	Encrypt(string) ([]byte, []byte, error)
}
type NationalIDProtector interface {
	NationalIDEncryptor
	Decrypt([]byte) (string, error)
}
type ResponseCipher interface {
	Seal([]byte) ([]byte, error)
	Open([]byte) ([]byte, error)
}

type IDGenerator interface{ New() string }
type Identifiers interface {
	IDGenerator
	ForRequest(string, string, string, string) string
}
type Secrets interface {
	New() (string, []byte)
	Hash(string) []byte
}
type Clock interface{ Now() time.Time }
