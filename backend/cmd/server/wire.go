//go:build wireinject

package main

import (
	"github.com/google/wire"
	"gorm.io/gorm"

	"TMC_MVP/internal/config"
	"TMC_MVP/internal/delivery/api"
	"TMC_MVP/internal/delivery/api/handler"
	"TMC_MVP/internal/infra/clock"
	"TMC_MVP/internal/infra/identifier"
	"TMC_MVP/internal/infra/postgres"
	"TMC_MVP/internal/infra/security"
	"TMC_MVP/internal/usecase"
)

type Server struct {
	Config             *config.Config
	ApiService         *api.Service
	Postgres           *gorm.DB
	EdgeRelay          *usecase.EdgeService
	QRVerification     usecase.IQrVerification
	QRNonceMaintenance usecase.QRNonceMaintenance
}

func InitializeServer() (*Server, error) {
	wire.Build(
		config.LoadConfig,
		postgres.Connect,
		postgres.NewUnitOfWork,
		wire.Bind(new(usecase.UnitOfWork), new(*postgres.UnitOfWork)),
		postgres.NewHealthChecker,
		wire.Bind(new(handler.Pinger), new(*postgres.HealthChecker)),
		provideTokens,
		providePersonalData,
		wire.Value(security.Argon2id{}),
		wire.Value(security.Opaque{}),
		wire.Value(identifier.UUID{}),
		wire.Value(clock.System{}),
		wire.Bind(new(usecase.PasswordHasher), new(security.Argon2id)),
		wire.Bind(new(usecase.PasswordVerifier), new(security.Argon2id)),
		wire.Bind(new(usecase.TokenIssuer), new(*security.JWT)),
		wire.Bind(new(usecase.NationalIDProtector), new(*security.AESGCM)),
		wire.Bind(new(usecase.ResponseCipher), new(*security.AESGCM)),
		wire.Bind(new(usecase.Identifiers), new(identifier.UUID)),
		wire.Bind(new(usecase.IDGenerator), new(identifier.UUID)),
		wire.Bind(new(usecase.Secrets), new(security.Opaque)),
		wire.Bind(new(usecase.Clock), new(clock.System)),

		wire.Struct(new(usecase.EmployeeDependencies), "*"),
		wire.Struct(new(usecase.AccountDependencies), "*"),
		wire.Struct(new(usecase.AuthDependencies), "*"),
		wire.Struct(new(usecase.QRDependencies), "*"),
		usecase.NewEmployeeService,
		usecase.NewAccountService,
		usecase.NewAuthService,
		usecase.NewInternalEmployeeService,
		usecase.NewQRService,
		usecase.NewEdgeService,
		wire.Bind(new(handler.EmployeeUseCases), new(*usecase.EmployeeService)),
		wire.Bind(new(handler.AccountUseCases), new(*usecase.AccountService)),
		wire.Bind(new(handler.SessionUseCases), new(*usecase.AuthService)),
		wire.Bind(new(handler.InternalEmployeeUseCases), new(*usecase.InternalEmployeeService)),
		wire.Bind(new(handler.QRUseCases), new(*usecase.QRService)),
		wire.Bind(new(handler.EdgeUseCases), new(*usecase.EdgeService)),
		wire.Bind(new(handler.CSRFSigner), new(*security.JWT)),
		handler.NewHealthHandler,
		handler.NewEmployeeHandler,
		handler.NewAccountHandler,
		handler.NewSessionHandler,
		handler.NewInternalEmployeeHandler,
		handler.NewQRHandler,
		handler.NewEdgeHandler,
		provideAPI,
		wire.Struct(new(Server), "Config", "ApiService", "Postgres", "EdgeRelay"),
	)

	return nil, nil
}
