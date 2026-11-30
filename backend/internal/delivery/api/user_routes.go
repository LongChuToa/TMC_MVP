package api

import (
	"TMC_MVP/internal/delivery/api/middleware"
	"TMC_MVP/internal/delivery/api/response"
	"TMC_MVP/internal/domain/fault"

	"github.com/gin-gonic/gin"
)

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
type UserRoutes struct {
	Employees EmployeeRoutes
	Accounts AccountRoutes
	Sessions SessionRoutes
	Internal InternalEmployeeRoutes
	Context gin.HandlerFunc
	CORS gin.HandlerFunc
	Bearer gin.HandlerFunc
	SessionGuard gin.HandlerFunc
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
	api.POST("/employees", r.Employees.Create)
	api.GET("/employees", r.Employees.List)
	api.GET("/employees/:id", r.Employees.Get)
	api.PATCH("/employees/:id", r.Employees.Update)
	api.POST("/employees/:id/status", r.Employees.ChangeStatus)
	api.GET("/employees/:id/audit", r.Employees.Audit)
	api.POST("/accounts/:id/roles", r.Accounts.GrantRole)
	api.DELETE("/accounts/:id/roles/:grantId", r.Accounts.RevokeRole)
	api.POST("/accounts/:id/unlock", r.Accounts.Unlock)
	internal := s.engine.Group("/internal/v1", middleware.MutualTLS)
	internal.GET("/employees/:id", r.Internal.Basic)
	internal.GET("/employees/:id/access-status", r.Internal.AccessStatus)
}
