package api

import (
	"crypto/tls"
	"github.com/gin-gonic/gin"
)

type Service struct {
	engine      *gin.Engine
	port        string
	tlsConfig   *tls.Config
	tlsCertFile string
	tlsKeyFile  string
}

type HealthRoutes interface {
	Check(*gin.Context)
	Ready(*gin.Context)
}

// NewService requires only the configuration and HTTP capabilities it uses.
func NewService(port string, health HealthRoutes) *Service {
	engine := gin.New()
	engine.Use(gin.LoggerWithConfig(gin.LoggerConfig{SkipQueryString: true}), gin.Recovery())
	_ = engine.SetTrustedProxies(nil)
	engine.GET("/health", health.Check)
	engine.GET("/health/ready", health.Ready)
	return &Service{engine: engine, port: port}
}
