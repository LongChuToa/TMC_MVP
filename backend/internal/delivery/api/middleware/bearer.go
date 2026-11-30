package middleware

import (
	"strings"
	"TMC_MVP/internal/usecase/usermanagement/port"
	"TMC_MVP/internal/delivery/api/response"
	"TMC_MVP/internal/domain/fault"
	"github.com/gin-gonic/gin"
)

func Bearer(tokens port.TokenVerifier, clock port.Clock) gin.HandlerFunc {
	return func(c *gin.Context) {
		parts := strings.Fields(c.GetHeader("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") { response.Error(c, fault.Unauthenticated); return }
		accountID, err := tokens.Verify(parts[1], clock.Now())
		if err != nil { response.Error(c, err); return }
		c.Set("account_id", accountID)
		c.Next()
	}
}
