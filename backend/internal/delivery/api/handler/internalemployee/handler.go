package internalemployee

import (
	"context"
	"net/http"

	"TMC_MVP/internal/delivery/api/dto"
	"TMC_MVP/internal/delivery/api/response"
	um "TMC_MVP/internal/usecase/usermanagement/model"

	"github.com/gin-gonic/gin"
)

type UseCases interface {
	Basic(context.Context, string) (um.BasicEmployee, error)
	AccessStatus(context.Context, string) (um.AccessStatus, error)
}
type Handler struct { useCases UseCases }
func New(useCases UseCases) *Handler {
	return &Handler{useCases: useCases}
}
func (h *Handler) Basic(c *gin.Context) {
	result, err := h.useCases.Basic(c.Request.Context(), c.Param("id"))
	if err != nil { response.Error(c, err); return }
	c.JSON(http.StatusOK, dto.EmployeeBasic{"employee_id": result.EmployeeID, "employee_code": result.EmployeeCode,
		"full_name": result.FullName, "factory_code": result.FactoryCode, "department": result.Department,
		"job_title": result.JobTitle, "shift_code": result.ShiftCode, "status": result.Status, "version": result.Version})
}
func (h *Handler) AccessStatus(c *gin.Context) {
	result, err := h.useCases.AccessStatus(c.Request.Context(), c.Param("id"))
	if err != nil { response.Error(c, err); return }
	c.JSON(http.StatusOK, dto.EmployeeAccessStatus{EmployeeCode: result.EmployeeCode, FactoryCode: result.FactoryCode,
		EmployeeStatus: dto.EmployeeStatus(result.EmployeeStatus), ActiveKeyID: result.ActiveKeyID, MayEnter: result.MayEnter})
}
