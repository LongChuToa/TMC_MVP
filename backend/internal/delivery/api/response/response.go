package response

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"TMC_MVP/internal/delivery/api/dto"
	"TMC_MVP/internal/domain/fault"
)

func Error(c *gin.Context, err error) {
	var failure *fault.Error
	if !errors.As(err, &failure) {
		failure = &fault.Error{Kind: fault.Unavailable, Code: "DB_UNAVAILABLE", Message: "Service is temporarily unavailable."}
	}
	status := http.StatusInternalServerError
	switch failure.Kind {
	case fault.Invalid:
		status = http.StatusBadRequest
	case fault.Unauthorized:
		status = http.StatusUnauthorized
	case fault.Forbidden:
		status = http.StatusForbidden
	case fault.NotFound:
		status = http.StatusNotFound
	case fault.Conflict:
		status = http.StatusConflict
	case fault.Locked:
		status = http.StatusLocked
	case fault.Unprocessable:
		status = http.StatusUnprocessableEntity
	case fault.Unavailable:
		status = http.StatusServiceUnavailable
	case fault.RateLimited:
		status = http.StatusTooManyRequests
	case fault.Gone:
		status = http.StatusGone
	}
	if status == http.StatusUnauthorized {
		c.Header("WWW-Authenticate", "Bearer")
	}
	c.AbortWithStatusJSON(status, dto.ErrorResponse{Error: dto.ErrorDetail{Code: failure.Code,
		Message: failure.Message, RequestID: c.Writer.Header().Get("X-Request-Id")}})
}

func ETag(version int) string {
	return strconv.Quote(strconv.Itoa(version))
}

func MethodNotAllowed(c *gin.Context) {
	c.AbortWithStatusJSON(http.StatusMethodNotAllowed, dto.ErrorResponse{
		Error: dto.ErrorDetail{Code: "METHOD_NOT_ALLOWED", Message: "Method not allowed.",
			RequestID: c.Writer.Header().Get("X-Request-Id")},
	})
}
