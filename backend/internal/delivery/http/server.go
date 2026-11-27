package httpdelivery

import (
	"context"
	"net"
	"net/http"
	"time"

	"TMC_MVP/internal/config"

	"github.com/gin-gonic/gin"
)

type Pinger interface {
	PingContext(context.Context) error
}

func NewServer(cfg *config.Config, database Pinger) *http.Server {
	router := gin.New()
	router.Use(gin.LoggerWithConfig(gin.LoggerConfig{SkipQueryString: true}), gin.Recovery())
	router.HandleMethodNotAllowed = true
	_ = router.SetTrustedProxies(nil)

	live := func(c *gin.Context) {
		writeHealth(c, http.StatusOK, "ok")
	}
	ready := func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), time.Second)
		defer cancel()
		if database == nil || database.PingContext(ctx) != nil {
			writeHealth(c, http.StatusServiceUnavailable, "unavailable")
			return
		}
		writeHealth(c, http.StatusOK, "ok")
	}
	router.GET("/health/live", live)
	router.HEAD("/health/live", live)
	router.GET("/health/ready", ready)
	router.HEAD("/health/ready", ready)

	return &http.Server{
		Addr:              net.JoinHostPort("", cfg.AppPort),
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

func writeHealth(c *gin.Context, statusCode int, status string) {
	c.Header("Cache-Control", "no-store")
	c.JSON(statusCode, gin.H{"status": status})
}
