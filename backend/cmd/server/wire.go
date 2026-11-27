//go:build wireinject

package main

import (
	"TMC_MVP/internal/config"
	"TMC_MVP/internal/delivery/api"
	"TMC_MVP/internal/delivery/api/handler"
	"TMC_MVP/internal/delivery/api/middleware"

	"github.com/google/wire"
)

type Server struct {
	Config     *config.Config
	ApiService *api.Service
}

func InitializeServer() (*Server, error) {
	wire.Build(
		config.LoadConfig,

		middleware.NewAuthMiddleware,
		handler.NewHealthHandler,

		api.NewApiService,

		wire.Struct(new(Server), "*"),
	)

	return &Server{}, nil
}
