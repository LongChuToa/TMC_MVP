package handler

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"TMC_MVP/internal/delivery/api/dto"
	"TMC_MVP/internal/delivery/api/response"
	"TMC_MVP/internal/usecase"
)

type InternalEmployeeUseCases interface {
	Basic(context.Context, string) (usecase.BasicEmployee, error)
	AccessStatus(context.Context, string) (usecase.AccessStatus, error)
}
type InternalEmployeeHandler struct{ useCases InternalEmployeeUseCases }

func NewInternalEmployeeHandler(useCases InternalEmployeeUseCases) *InternalEmployeeHandler {
	return &InternalEmployeeHandler{useCases: useCases}
}
func (h *InternalEmployeeHandler) Basic(c *gin.Context) {
	result, err := h.useCases.Basic(c.Request.Context(), c.Param("id"))
	if err != nil {
		response.Error(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.EmployeeBasic{"employee_id": result.EmployeeID, "employee_code": result.EmployeeCode,
		"full_name": result.FullName, "factory_code": result.FactoryCode, "department": result.Department,
		"job_title": result.JobTitle, "shift_code": result.ShiftCode, "status": result.Status, "version": result.Version})
}
func (h *InternalEmployeeHandler) AccessStatus(c *gin.Context) {
	result, err := h.useCases.AccessStatus(c.Request.Context(), c.Param("id"))
	if err != nil {
		response.Error(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.EmployeeAccessStatus{EmployeeCode: result.EmployeeCode, FactoryCode: result.FactoryCode,
		EmployeeStatus: dto.EmployeeStatus(result.EmployeeStatus), ActiveKeyID: result.ActiveKeyID, MayEnter: result.MayEnter})
}
