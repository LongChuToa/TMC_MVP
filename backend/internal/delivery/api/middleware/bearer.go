package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"

	"TMC_MVP/internal/delivery/api/response"
	"TMC_MVP/internal/domain/fault"
	"TMC_MVP/internal/usecase"
)

func Bearer(tokens usecase.TokenVerifier, clock usecase.Clock) gin.HandlerFunc {
	return func(c *gin.Context) {
		parts := strings.Fields(c.GetHeader("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			response.Error(c, fault.Unauthenticated)
			return
		}
		accountID, err := tokens.Verify(parts[1], clock.Now())
		if err != nil {
			response.Error(c, err)
			return
		}
		c.Set("account_id", accountID)
		c.Next()
	}
}
