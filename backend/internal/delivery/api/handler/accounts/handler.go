package accounts

import (
	"context"
	"net/http"

	"TMC_MVP/internal/delivery/api/dto"
	"TMC_MVP/internal/delivery/api/response"
	"TMC_MVP/internal/delivery/api/request"
	um "TMC_MVP/internal/usecase/usermanagement/model"

	"github.com/gin-gonic/gin"
)

type UseCases interface {
	GrantRole(context.Context, string, string, um.GrantRole, um.Metadata) (um.RoleGrant, error)
	RevokeRole(context.Context, string, string, string, um.Metadata) error
	Unlock(context.Context, string, string, um.Metadata) error
}
type Handler struct { useCases UseCases }
func New(useCases UseCases) *Handler { return &Handler{useCases: useCases} }
func (h *Handler) GrantRole(c *gin.Context) {
	var input dto.GrantRoleRequest
	if !request.ReadJSON(c, &input, false) { return }
	result, err := h.useCases.GrantRole(c.Request.Context(), c.GetString("account_id"), c.Param("id"),
		um.GrantRole{RoleCode: input.RoleCode, FactoryCode: input.FactoryCode}, request.Metadata(c))
	if err != nil { response.Error(c, err); return }
	c.JSON(http.StatusCreated, dto.RoleGrant{GrantID: result.GrantID, AccountID: result.AccountID,
		RoleCode: result.RoleCode, FactoryCode: result.FactoryCode, GrantedAt: &result.GrantedAt})
}
func (h *Handler) RevokeRole(c *gin.Context) {
	if err := h.useCases.RevokeRole(c.Request.Context(), c.GetString("account_id"), c.Param("id"), c.Param("grantId"), request.Metadata(c)); err != nil { response.Error(c, err); return }
	c.Status(http.StatusNoContent)
}
func (h *Handler) Unlock(c *gin.Context) {
	if !request.NoBody(c) { return }
	if err := h.useCases.Unlock(c.Request.Context(), c.GetString("account_id"), c.Param("id"), request.Metadata(c)); err != nil { response.Error(c, err); return }
	c.Status(http.StatusNoContent)
}
