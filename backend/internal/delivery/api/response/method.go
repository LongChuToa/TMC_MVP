package response

import (
 "net/http"
 "TMC_MVP/internal/delivery/api/dto"
 "github.com/gin-gonic/gin"
)

func MethodNotAllowed(c *gin.Context) {
 c.AbortWithStatusJSON(http.StatusMethodNotAllowed,dto.ErrorResponse{
  Error:dto.ErrorDetail{Code:"METHOD_NOT_ALLOWED",Message:"Method not allowed.",
   RequestID:c.Writer.Header().Get("X-Request-Id")},
 })
}
