package middleware

import (
	"TMC_MVP/internal/delivery/api/response"
	"TMC_MVP/internal/domain/fault"
	"github.com/gin-gonic/gin"
)

func MutualTLS(c *gin.Context) {
	if c.Request.TLS == nil || len(c.Request.TLS.VerifiedChains) == 0 { response.Error(c, fault.Denied); return }
	c.Next()
}
