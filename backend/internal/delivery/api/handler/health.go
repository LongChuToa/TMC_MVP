package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type Pinger interface {
	PingContext(context.Context) error
}

type Health struct {
	database Pinger
}

func NewHealthHandler(database Pinger) *Health {
	return &Health{database: database}
}

type HealthResponse struct {
	Status    string `json:"status"`
	Timestamp string `json:"timestamp"`
}

func (h *Health) Check(c *gin.Context) {
	write(c, http.StatusOK, "ok")
}

func (h *Health) Ready(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), time.Second)
	defer cancel()
	if h.database == nil || h.database.PingContext(ctx) != nil {
		write(c, http.StatusServiceUnavailable, "unavailable")
		return
	}
	write(c, http.StatusOK, "ok")
}

func write(c *gin.Context, statusCode int, status string) {
	response := &HealthResponse{
		Status:    status,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(statusCode, response)
}
