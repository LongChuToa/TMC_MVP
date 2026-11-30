package main

import (
	"TMC_MVP/internal/delivery/api"
	"TMC_MVP/internal/delivery/api/handler"
	"TMC_MVP/internal/delivery/api/middleware"
	userpostgres "TMC_MVP/internal/infra/postgres/usermanagement"
	"TMC_MVP/internal/infra/security"
	um "TMC_MVP/internal/usecase/usermanagement"
)

// Composition remains outside delivery and use cases. Existing generated Wire
// output stays valid, and no generator is needed to register this feature.
func configureUserManagement(server *Server) error {
	transactions, err := userpostgres.NewUnitOfWork(server.Postgres)
	if err != nil { return err }
	tokens := security.NewTokens(server.Config.JWTSecret)
	ids, clock := security.Identifiers{}, security.Clock{}
	deps := um.Dependencies{Transactions: transactions, Passwords: security.Passwords{}, Tokens: tokens,
		PII: security.NewPersonalData(server.Config.PIIEncryptionKey, server.Config.PIIIndexKey),
		IDs: ids, Secrets: security.Secrets{}, Clock: clock}
	server.ApiService.RegisterUserManagement(api.UserRoutes{
		Employees: handler.NewEmployeeHandler(um.NewEmployeeService(deps)),
		Accounts: handler.NewAccountHandler(um.NewAccountService(deps)),
		Sessions: handler.NewSessionHandler(um.NewAuthService(deps), tokens),
		Internal: handler.NewInternalEmployeeHandler(um.NewInternalEmployeeService(transactions)),
		Context: middleware.RequestContext(ids), CORS: middleware.CORS(server.Config.AllowedOrigins),
		Bearer: middleware.Bearer(tokens, clock), SessionGuard: middleware.SessionGuard(server.Config.AllowedOrigins, tokens),
	})
	return nil
}
