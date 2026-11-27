package middleware

import (
	"TMC_MVP/internal/config"

	"github.com/gin-gonic/gin"
)

type Auth struct {
	token string
}

func NewAuthMiddleware(config *config.Config) *Auth {
	return &Auth{
		token: config.AppToken,
	}
}

func (m Auth) Handle(c *gin.Context) {
	if c.Query("token") != m.token {
		Unauthorized(c)
		return
	}
	c.Next()
}

func Unauthorized(c *gin.Context) {
	c.JSON(401, gin.H{"error": "unauthorized"})
	c.Abort()
}
