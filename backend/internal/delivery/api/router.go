package api

import (
	"crypto/tls"

	"github.com/gin-gonic/gin"

	"TMC_MVP/internal/delivery/api/middleware"
	"TMC_MVP/internal/delivery/api/response"
	"TMC_MVP/internal/domain/fault"
)

type Service struct {
	engine      *gin.Engine
	port        string
	tlsConfig   *tls.Config
	tlsCertFile string
	tlsKeyFile  string
}

type HealthRoutes interface {
	Check(*gin.Context)
	Ready(*gin.Context)
}

// Route registration depends on HTTP capabilities, not concrete handlers.
type EmployeeRoutes interface {
	GetSelf(*gin.Context)
	Create(*gin.Context)
	List(*gin.Context)
	Get(*gin.Context)
	Update(*gin.Context)
	ChangeStatus(*gin.Context)
	Audit(*gin.Context)
}

type AccountRoutes interface {
	Principal(*gin.Context)
	ListRoles(*gin.Context)
	GrantRole(*gin.Context)
	RevokeRole(*gin.Context)
	Unlock(*gin.Context)
}

type SessionRoutes interface {
	Login(*gin.Context)
	Refresh(*gin.Context)
	Logout(*gin.Context)
}

type InternalEmployeeRoutes interface {
	Basic(*gin.Context)
	AccessStatus(*gin.Context)
}

type QRRoutes interface {
	Register(*gin.Context)
	Get(*gin.Context)
	Rotate(*gin.Context)
	IssueEmergency(*gin.Context)
	EmergencyStatus(*gin.Context)
	RevokeDevice(*gin.Context)
	RevokeCredential(*gin.Context)
}

type EdgeRoutes interface {
	Snapshot(*gin.Context)
	Events(*gin.Context)
	ReportUsage(*gin.Context)
}

type UserRoutes struct {
	Employees    EmployeeRoutes
	Accounts     AccountRoutes
	Sessions     SessionRoutes
	Internal     InternalEmployeeRoutes
	Context      gin.HandlerFunc
	CORS         gin.HandlerFunc
	Bearer       gin.HandlerFunc
	SessionGuard gin.HandlerFunc
}

// NewService requires only the configuration and HTTP capabilities it uses.
func NewService(port string, health HealthRoutes) *Service {
	engine := gin.New()
	engine.Use(gin.LoggerWithConfig(gin.LoggerConfig{SkipQueryString: true}), gin.Recovery())
	_ = engine.SetTrustedProxies(nil)
	engine.GET("/health", health.Check)
	engine.GET("/health/ready", health.Ready)
	return &Service{engine: engine, port: port}
}

func (s *Service) RegisterUserManagement(r UserRoutes) {
	s.engine.Use(r.Context, r.CORS)
	s.engine.HandleMethodNotAllowed = true
	s.engine.NoRoute(func(c *gin.Context) { response.Error(c, fault.Missing) })
	s.engine.NoMethod(response.MethodNotAllowed)

	auth := s.engine.Group("/api/v1/auth")
	auth.POST("/login", r.Sessions.Login)
	auth.POST("/refresh", r.SessionGuard, r.Sessions.Refresh)
	auth.POST("/logout", r.SessionGuard, r.Sessions.Logout)

	api := s.engine.Group("/api/v1", r.Bearer)
	api.GET("/me/profile", r.Employees.GetSelf)
	api.GET("/me/session", r.Accounts.Principal)
	api.POST("/employees", r.Employees.Create)
	api.GET("/employees", r.Employees.List)
	api.GET("/employees/:id", r.Employees.Get)
	api.PATCH("/employees/:id", r.Employees.Update)
	api.POST("/employees/:id/status", r.Employees.ChangeStatus)
	api.GET("/employees/:id/audit", r.Employees.Audit)
	api.POST("/accounts/:id/roles", r.Accounts.GrantRole)
	api.GET("/accounts/:id/roles", r.Accounts.ListRoles)
	api.DELETE("/accounts/:id/roles/:grantId", r.Accounts.RevokeRole)
	api.POST("/accounts/:id/unlock", r.Accounts.Unlock)

	internal := s.engine.Group("/internal/v1", middleware.MutualTLS)
	internal.GET("/employees/:id", r.Internal.Basic)
	internal.GET("/employees/:id/access-status", r.Internal.AccessStatus)
}

func (s *Service) RegisterQRManagement(qr QRRoutes, edge EdgeRoutes, bearer gin.HandlerFunc) {
	api := s.engine.Group("/api/v1", bearer)
	api.POST("/me/devices", qr.Register)
	api.GET("/me/qr-credential", qr.Get)
	api.POST("/me/qr-credential/rotate", qr.Rotate)
	api.POST("/me/emergency-tokens", qr.IssueEmergency)
	api.GET("/me/emergency-tokens", qr.EmergencyStatus)
	api.DELETE("/devices/:id", qr.RevokeDevice)
	api.POST("/qr-credentials/:id/revoke", qr.RevokeCredential)

	internal := s.engine.Group("/internal/v1/edge", middleware.MutualTLS)
	internal.GET("/:factory/snapshot", edge.Snapshot)
	internal.GET("/:factory/events", edge.Events)
	internal.POST("/:factory/emergency-token-usage", edge.ReportUsage)
}
