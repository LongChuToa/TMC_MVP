// Package usermanagement preserves the composition-root API.
// Feature implementations depend on model and port, not on this compatibility package.
package usermanagement

import (
 "TMC_MVP/internal/usecase/usermanagement/accounts"
 "TMC_MVP/internal/usecase/usermanagement/authentication"
 "TMC_MVP/internal/usecase/usermanagement/employees"
 "TMC_MVP/internal/usecase/usermanagement/internalemployee"
 "TMC_MVP/internal/usecase/usermanagement/model"
 "TMC_MVP/internal/usecase/usermanagement/policy"
 "TMC_MVP/internal/usecase/usermanagement/port"
)

type EmployeeRepository = port.EmployeeRepository
type AccountRepository = port.AccountRepository
type AccessReader = port.AccessReader
type AuditRepository = port.AuditRepository
type EventWriter = port.EventWriter
type ReplayRepository = port.ReplayRepository
type CredentialRevoker = port.CredentialRevoker
type EmergencyTokenRevoker = port.EmergencyTokenRevoker
type DeviceRevoker = port.DeviceRevoker
type InternalReader = port.InternalReader
type Repositories = port.Repositories
type UnitOfWork = port.UnitOfWork
type Passwords = port.Passwords
type AccessTokens = port.AccessTokens
type PersonalData = port.PersonalData
type Identifiers = port.Identifiers
type Secrets = port.Secrets
type Clock = port.Clock
type Metadata = model.Metadata
type Actor = model.Actor
type CreateEmployee = model.CreateEmployee
type EmployeeProfile = model.EmployeeProfile
type EmployeePage = model.EmployeePage
type EmployeeQuery = model.EmployeeQuery
type StatusChange = model.StatusChange
type Revocations = model.Revocations
type StatusResult = model.StatusResult
type GrantRole = model.GrantRole
type RoleGrant = model.RoleGrant
type Login = model.Login
type SessionResult = model.SessionResult
type AuditEntry = model.AuditEntry
type AuditCursor = model.AuditCursor
type AuditPage = model.AuditPage
type Event = model.Event
type RevokedKey = model.RevokedKey
type RevokedToken = model.RevokedToken
type BasicEmployee = model.BasicEmployee
type AccessStatus = model.AccessStatus
type ResultKind = model.ResultKind
const (
 Created = model.Created
 Updated = model.Updated
 NoContent = model.NoContent
)

type Dependencies struct {
	Transactions UnitOfWork
	Passwords Passwords
	Tokens AccessTokens
	PII PersonalData
	IDs Identifiers
	Secrets Secrets
	Clock Clock
}


type EmployeeService = employees.Service
type AccountService = accounts.Service
type AuthService = authentication.Service
type InternalEmployeeService = internalemployee.Service

func NewEmployeeService(d Dependencies) *EmployeeService {
 return employees.New(employees.Dependencies{
  Transactions:d.Transactions, Passwords:d.Passwords, NationalIDs:d.PII,
  Responses:d.PII, IDs:d.IDs, Clock:d.Clock,
 })
}
func NewAccountService(d Dependencies) *AccountService {
 return accounts.New(accounts.Dependencies{
  Transactions:d.Transactions, Responses:d.PII, IDs:d.IDs, Clock:d.Clock,
 })
}
func NewAuthService(d Dependencies) *AuthService {
 return authentication.New(authentication.Dependencies{
  Transactions:d.Transactions, Passwords:d.Passwords, Tokens:d.Tokens,
  IDs:d.IDs, Secrets:d.Secrets, Clock:d.Clock,
 })
}
func NewInternalEmployeeService(transactions UnitOfWork) *InternalEmployeeService {
 return internalemployee.New(transactions)
}
func ValidUUID(value string) bool { return policy.ValidUUID(value) }
func ValidEmployeeCode(value string) bool { return policy.ValidEmployeeCode(value) }
