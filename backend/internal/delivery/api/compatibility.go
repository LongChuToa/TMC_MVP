package api

import (
 "TMC_MVP/internal/config"
 "TMC_MVP/internal/delivery/api/handler"
 "TMC_MVP/internal/delivery/api/middleware"
)

// NewApiService retains the signature consumed by the existing Wire injector.
func NewApiService(_ *middleware.Auth, health *handler.Health, cfg *config.Config) *Service {
 return NewService(cfg.AppPort,health)
}
