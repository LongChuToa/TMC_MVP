//go:build wireinject

package main

import (
	"TMC_MVP/internal/config"
	"TMC_MVP/internal/delivery/api"
	"TMC_MVP/internal/delivery/api/handler"
	"TMC_MVP/internal/delivery/api/middleware"
	"TMC_MVP/internal/infra/postgres"

	"github.com/google/wire"
	"gorm.io/gorm"
)

type Server struct {
	Config     *config.Config
	ApiService *api.Service
	Postgres   *gorm.DB
}

func InitializeServer() (*Server, error) {
	wire.Build(
		config.LoadConfig,
		postgres.Connect,
		postgres.NewHealthChecker,
		wire.Bind(new(handler.Pinger), new(*postgres.HealthChecker)),

		middleware.NewAuthMiddleware,
		handler.NewHealthHandler,

		api.NewApiService,

		wire.Struct(new(Server), "*"),
	)

	return nil, nil
}
