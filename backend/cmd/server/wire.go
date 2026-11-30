//go:build wireinject

package main

import (
	"TMC_MVP/internal/config"
	"TMC_MVP/internal/delivery/api"
	"TMC_MVP/internal/delivery/api/handler/health"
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
		wire.FieldsOf(new(*config.Config), "AppPort"),
		postgres.Connect,
		postgres.NewHealthChecker,
		wire.Bind(new(health.Pinger), new(*postgres.HealthChecker)),
		health.New,
		wire.Bind(new(api.HealthRoutes), new(*health.Handler)),
		api.NewService,

		wire.Struct(new(Server), "*"),
	)

	return nil, nil
}
