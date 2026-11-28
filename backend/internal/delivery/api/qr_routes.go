package api

import (
	"TMC_MVP/internal/delivery/api/middleware"
	"github.com/gin-gonic/gin"
)

type QRRoutes interface {
	Register(*gin.Context)
	Get(*gin.Context)
	Rotate(*gin.Context)
	IssueEmergency(*gin.Context)
	RevokeDevice(*gin.Context)
	RevokeCredential(*gin.Context)
}
type EdgeRoutes interface {
	Snapshot(*gin.Context)
	Events(*gin.Context)
	ReportUsage(*gin.Context)
}

func (s *Service) RegisterQRManagement(qr QRRoutes, edge EdgeRoutes, bearer gin.HandlerFunc) {
	api := s.engine.Group("/api/v1", bearer)
	api.POST("/me/devices", qr.Register)
	api.GET("/me/qr-credential", qr.Get)
	api.POST("/me/qr-credential/rotate", qr.Rotate)
	api.POST("/me/emergency-tokens", qr.IssueEmergency)
	api.DELETE("/devices/:id", qr.RevokeDevice)
	api.POST("/qr-credentials/:id/revoke", qr.RevokeCredential)
	internal := s.engine.Group("/internal/v1/edge", middleware.MutualTLS)
	internal.GET("/:factory/snapshot", edge.Snapshot)
	internal.GET("/:factory/events", edge.Events)
	internal.POST("/:factory/emergency-token-usage", edge.ReportUsage)
}
