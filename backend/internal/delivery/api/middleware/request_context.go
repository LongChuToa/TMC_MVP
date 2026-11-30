package middleware

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"
	"TMC_MVP/internal/usecase/usermanagement/port"
	"TMC_MVP/internal/usecase/usermanagement/policy"
	"TMC_MVP/internal/delivery/api/response"
	"TMC_MVP/internal/domain/fault"
	"github.com/gin-gonic/gin"
)

func RequestContext(ids port.IDGenerator) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Header("Cache-Control", "no-store")
		values, supplied := c.Request.Header["X-Request-Id"]
		id := ""
		if supplied && len(values) == 1 && policy.ValidUUID(values[0]) {
			id = values[0]
		} else {
			var err error
			id, err = ids.New()
			if err != nil { response.Error(c, err); return }
		}
		c.Header("X-Request-Id", id)
		if supplied && (len(values) != 1 || !policy.ValidUUID(values[0])) {
			response.Error(c, fault.Validation("X-Request-Id must contain a single UUID.")); return
		}
		if values, present := c.Request.Header["Idempotency-Key"]; present && (len(values) != 1 || !validHeader(values[0], 100)) {
			response.Error(c, fault.Validation("Idempotency-Key must contain 1 to 100 characters.")); return
		}
		c.Next()
	}
}
func validHeader(value string, max int) bool {
	if !utf8.ValidString(value) || strings.TrimSpace(value) == "" || utf8.RuneCountInString(value) > max { return false }
	for _, r := range value { if r < 32 || r == 127 { return false } }
	return true
}
