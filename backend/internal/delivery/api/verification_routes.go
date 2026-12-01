package api

import "github.com/gin-gonic/gin"

type QRVerificationRoutes interface {
	Verify(*gin.Context)
	VerifyEmergency(*gin.Context)
}

func (s *Service) RegisterQRVerification(handler QRVerificationRoutes, caller gin.HandlerFunc) {
	s.engine.POST("/internal/v1/qr/verify", caller, handler.Verify)
	s.engine.POST("/internal/v1/emergency-tokens/verify", caller, handler.VerifyEmergency)
}
