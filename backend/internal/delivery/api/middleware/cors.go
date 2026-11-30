package middleware

import (
	"net/http"
	"TMC_MVP/internal/delivery/api/response"
	"TMC_MVP/internal/domain/fault"
	"github.com/gin-gonic/gin"
)

func originAllowed(origin string, allowed []string) bool {
	for _, value := range allowed { if origin == value { return true } }
	return false
}
func CORS(origins []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		c.Header("Vary", "Origin")
		if origin != "" {
			if !originAllowed(origin, origins) { response.Error(c, fault.Denied); return }
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Access-Control-Allow-Credentials", "true")
			c.Header("Access-Control-Expose-Headers", "ETag, Location, X-Request-Id, X-CSRF-Token")
		}
		if c.Request.Method == http.MethodOptions {
			if origin == "" { response.Error(c, fault.Denied); return }
			c.Header("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
			c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type, If-Match, Idempotency-Key, X-Request-Id, X-CSRF-Token")
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
