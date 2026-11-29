package main

import (
	"TMC_MVP/internal/config"
	"TMC_MVP/internal/delivery/api"
	"TMC_MVP/internal/delivery/api/handler"
	"TMC_MVP/internal/delivery/api/middleware"
	"TMC_MVP/internal/infra/clock"
	"TMC_MVP/internal/infra/identifier"
	"TMC_MVP/internal/infra/security"
)

func provideTokens(cfg *config.Config) *security.JWT {
	return security.NewTokens(cfg.JWTSecret)
}

func providePersonalData(cfg *config.Config) *security.AESGCM {
	return security.NewPersonalData(cfg.PIIEncryptionKey, cfg.PIIIndexKey)
}

// Wire constructs the handlers and their dependencies. The composition root
// registers their HTTP routes and configures the listener.
func provideAPI(cfg *config.Config, health *handler.Health,
	employees *handler.EmployeeHandler, accounts *handler.AccountHandler,
	sessions *handler.SessionHandler, internal *handler.InternalEmployeeHandler,
	qr *handler.QRHandler, edge *handler.EdgeHandler,
	tokens *security.JWT, ids identifier.UUID, clock clock.System,
) (*api.Service, error) {
	service := api.NewService(cfg.AppPort, health)
	if err := service.ConfigureTLS(cfg.TLSCertFile, cfg.TLSKeyFile, cfg.TLSClientCAFile); err != nil {
		return nil, err
	}
	bearer := middleware.Bearer(tokens, clock)
	service.RegisterUserManagement(api.UserRoutes{
		Employees: employees, Accounts: accounts, Sessions: sessions, Internal: internal,
		Context: middleware.RequestContext(ids), CORS: middleware.CORS(cfg.AllowedOrigins),
		Bearer: bearer, SessionGuard: middleware.SessionGuard(cfg.AllowedOrigins, tokens),
	})
	service.RegisterQRManagement(qr, edge, bearer)
	return service, nil
}
