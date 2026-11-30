package middleware

import (
	"crypto/subtle"
	"TMC_MVP/internal/delivery/api/response"
	"TMC_MVP/internal/domain/fault"
	"github.com/gin-gonic/gin"
)

type CSRFSigner interface { SignCSRF(string) (string, error) }

func SessionGuard(origins []string, signer CSRFSigner) gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" && !originAllowed(origin, origins) { response.Error(c, fault.Denied); return }
		raw, _ := c.Cookie("refresh_token")
		// Missing sessions are handled by refresh (401) or idempotent logout.
		if raw == "" { c.Next(); return }
		if len(raw) != 43 { c.Next(); return }
		expected, err := signer.SignCSRF(raw)
		if err != nil { response.Error(c, err); return }
		cookie, _ := c.Cookie("csrf_token")
		header := c.GetHeader("X-CSRF-Token")
		if len(header) != 43 || len(cookie) != 43 ||
			subtle.ConstantTimeCompare([]byte(header), []byte(expected)) != 1 ||
			subtle.ConstantTimeCompare([]byte(cookie), []byte(expected)) != 1 {
			response.Error(c, fault.Denied); return
		}
		c.Next()
	}
}
