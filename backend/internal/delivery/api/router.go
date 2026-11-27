package api

import (
	"TMC_MVP/internal/config"
	"TMC_MVP/internal/delivery/api/handler"
	"TMC_MVP/internal/delivery/api/middleware"
	"github.com/rs/zerolog/log"

	"github.com/gin-gonic/gin"
)

type Service struct {
	engine *gin.Engine
	port   string
}

func NewApiService(authMiddleware *middleware.Auth,
	healthHandler *handler.Health, config *config.Config) *Service {

	engine := gin.Default()

	engine.GET("/health", healthHandler.Check)
	engine.GET("/health/ready", healthHandler.Ready)

	return &Service{
		engine: engine,
		port:   config.AppPort,
	}
}

func (s *Service) Start() {
	log.Info().Str("port", s.port).Msg("Service started")

	if err := s.engine.Run(":" + s.port); err != nil {
		log.Fatal().Err(err).Msg("Failed to start Service")
		return
	}
}
