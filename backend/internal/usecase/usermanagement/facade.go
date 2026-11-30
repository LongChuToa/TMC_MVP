// Package usermanagement preserves the composition-root API.
// Feature implementations depend on model and port, not on this compatibility package.
package usermanagement

import (
	"TMC_MVP/internal/usecase/usermanagement/accounts"
	"TMC_MVP/internal/usecase/usermanagement/authentication"
	"TMC_MVP/internal/usecase/usermanagement/employees"
	"TMC_MVP/internal/usecase/usermanagement/internalemployee"
	"TMC_MVP/internal/usecase/usermanagement/port"
)

type UnitOfWork = port.UnitOfWork
type Passwords = port.Passwords
type AccessTokens = port.AccessTokens
type PersonalData = port.PersonalData
type Identifiers = port.Identifiers
type Secrets = port.Secrets
type Clock = port.Clock

type Dependencies struct {
	Transactions UnitOfWork
	Passwords    Passwords
	Tokens       AccessTokens
	PII          PersonalData
	IDs          Identifiers
	Secrets      Secrets
	Clock        Clock
}

type EmployeeService = employees.Service
type AccountService = accounts.Service
type AuthService = authentication.Service
type InternalEmployeeService = internalemployee.Service

func NewEmployeeService(d Dependencies) *EmployeeService {
	return employees.New(employees.Dependencies{
		Transactions: d.Transactions, Passwords: d.Passwords, NationalIDs: d.PII,
		Responses: d.PII, IDs: d.IDs, Clock: d.Clock,
	})
}
func NewAccountService(d Dependencies) *AccountService {
	return accounts.New(accounts.Dependencies{
		Transactions: d.Transactions, Responses: d.PII, IDs: d.IDs, Clock: d.Clock,
	})
}
func NewAuthService(d Dependencies) *AuthService {
	return authentication.New(authentication.Dependencies{
		Transactions: d.Transactions, Passwords: d.Passwords, Tokens: d.Tokens,
		IDs: d.IDs, Secrets: d.Secrets, Clock: d.Clock,
	})
}
func NewInternalEmployeeService(transactions UnitOfWork) *InternalEmployeeService {
	return internalemployee.New(transactions)
}
