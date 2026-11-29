package handler

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"TMC_MVP/internal/delivery/api/dto"
	"TMC_MVP/internal/delivery/api/request"
	"TMC_MVP/internal/delivery/api/response"
	"TMC_MVP/internal/usecase"
)

type AccountUseCases interface {
	GrantRole(context.Context, string, string, usecase.GrantRole, usecase.Metadata) (usecase.RoleGrant, error)
	RevokeRole(context.Context, string, string, string, usecase.Metadata) error
	Unlock(context.Context, string, string, usecase.Metadata) error
}
type AccountHandler struct{ useCases AccountUseCases }

func NewAccountHandler(useCases AccountUseCases) *AccountHandler {
	return &AccountHandler{useCases: useCases}
}
func (h *AccountHandler) GrantRole(c *gin.Context) {
	var input dto.GrantRoleRequest
	if !request.ReadJSON(c, &input, false) {
		return
	}
	result, err := h.useCases.GrantRole(c.Request.Context(), c.GetString("account_id"), c.Param("id"),
		usecase.GrantRole{RoleCode: input.RoleCode, FactoryCode: input.FactoryCode}, request.Metadata(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	c.JSON(http.StatusCreated, dto.RoleGrant{GrantID: result.GrantID, AccountID: result.AccountID,
		RoleCode: result.RoleCode, FactoryCode: result.FactoryCode, GrantedAt: &result.GrantedAt})
}
func (h *AccountHandler) RevokeRole(c *gin.Context) {
	if err := h.useCases.RevokeRole(c.Request.Context(), c.GetString("account_id"), c.Param("id"), c.Param("grantId"), request.Metadata(c)); err != nil {
		response.Error(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
func (h *AccountHandler) Unlock(c *gin.Context) {
	if !request.NoBody(c) {
		return
	}
	if err := h.useCases.Unlock(c.Request.Context(), c.GetString("account_id"), c.Param("id"), request.Metadata(c)); err != nil {
		response.Error(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
