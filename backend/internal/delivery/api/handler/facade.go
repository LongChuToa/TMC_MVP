// Package handler retains constructor names consumed by the composition root.
// HTTP implementations live in feature packages and depend on consumer-owned interfaces.
package handler

import (
 "TMC_MVP/internal/delivery/api/handler/accounts"
 "TMC_MVP/internal/delivery/api/handler/authentication"
 "TMC_MVP/internal/delivery/api/handler/employees"
 "TMC_MVP/internal/delivery/api/handler/health"
 "TMC_MVP/internal/delivery/api/handler/internalemployee"
)

type EmployeeHandler = employees.Handler
type EmployeeUseCases = employees.UseCases
type AccountHandler = accounts.Handler
type AccountUseCases = accounts.UseCases
type SessionHandler = authentication.Handler
type SessionUseCases = authentication.UseCases
type CSRFSigner = authentication.CSRFSigner
type InternalEmployeeHandler = internalemployee.Handler
type InternalEmployeeUseCases = internalemployee.UseCases
type Health = health.Handler
type HealthResponse = health.Response
type Pinger = health.Pinger

func NewEmployeeHandler(useCases EmployeeUseCases) *EmployeeHandler { return employees.New(useCases) }
func NewAccountHandler(useCases AccountUseCases) *AccountHandler { return accounts.New(useCases) }
func NewSessionHandler(useCases SessionUseCases, csrf CSRFSigner) *SessionHandler {
 return authentication.New(useCases,csrf)
}
func NewInternalEmployeeHandler(useCases InternalEmployeeUseCases) *InternalEmployeeHandler {
 return internalemployee.New(useCases)
}
func NewHealthHandler(database Pinger) *Health { return health.New(database) }
