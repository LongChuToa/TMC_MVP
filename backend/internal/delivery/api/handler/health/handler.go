package health

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type Pinger interface {
	PingContext(context.Context) error
}

type Handler struct {
	database Pinger
}

func New(database Pinger) *Handler {
	return &Handler{database: database}
}

type Response struct {
	Status    string `json:"status"`
	Timestamp string `json:"timestamp"`
}

func (h *Handler) Check(c *gin.Context) {
	write(c, http.StatusOK, "ok")
}

func (h *Handler) Ready(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), time.Second)
	defer cancel()
	if h.database == nil || h.database.PingContext(ctx) != nil {
		write(c, http.StatusServiceUnavailable, "unavailable")
		return
	}
	write(c, http.StatusOK, "ok")
}

func write(c *gin.Context, statusCode int, status string) {
	response := &Response{
		Status:    status,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(statusCode, response)
}
