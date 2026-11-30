package employees

import (
	"context"
	"net/http"

	"TMC_MVP/internal/delivery/api/dto"
	"TMC_MVP/internal/delivery/api/response"
	"TMC_MVP/internal/delivery/api/request"
	"TMC_MVP/internal/domain/employee"
	um "TMC_MVP/internal/usecase/usermanagement/model"

	"github.com/gin-gonic/gin"
)

type UseCases interface {
	GetSelf(context.Context, string) (um.EmployeeProfile, error)
	Create(context.Context, string, um.CreateEmployee, um.Metadata) (um.EmployeeProfile, error)
	Get(context.Context, string, string) (um.EmployeeProfile, error)
	List(context.Context, string, um.EmployeeQuery) (um.EmployeePage, error)
	Update(context.Context, string, string, int, map[string]*string, um.Metadata) (um.EmployeeProfile, error)
	ChangeStatus(context.Context, string, string, int, um.StatusChange, um.Metadata) (um.StatusResult, error)
	Audit(context.Context, string, string, string, int) (um.AuditPage, error)
}
type Handler struct { useCases UseCases }
func New(useCases UseCases) *Handler { return &Handler{useCases: useCases} }

func employeeDTO(p um.EmployeeProfile) dto.Employee {
	version := p.Version
	return dto.Employee{AccountID: p.AccountID, EmployeeID: p.EmployeeID, EmployeeCode: p.EmployeeCode,
		FactoryCode: p.FactoryCode, FullName: p.FullName, Department: p.Department, JobTitle: p.JobTitle,
		ShiftCode: p.ShiftCode, HiredOn: p.HiredOn, TerminatedOn: p.TerminatedOn, Status: dto.EmployeeStatus(p.Status),
		PhoneNumber: p.PhoneNumber, WorkEmail: p.WorkEmail, NationalID: p.NationalID, Version: &version}
}
func (h *Handler) Create(c *gin.Context) {
	var input dto.EmployeeCreateRequest
	if !request.ReadJSON(c, &input, true) { return }
	command := um.CreateEmployee{EmployeeCode: input.EmployeeCode, FactoryCode: input.FactoryCode,
		FullName: input.FullName, HiredOn: input.HiredOn, Username: input.Username, Password: input.Password,
		WorkEmail: input.WorkEmail, PhoneNumber: input.PhoneNumber, NationalID: input.NationalID,
		Department: input.Department, JobTitle: input.JobTitle, ShiftCode: input.ShiftCode, HRExternalID: input.HRExternalID}
	result, err := h.useCases.Create(c.Request.Context(), c.GetString("account_id"), command, request.Metadata(c))
	if err != nil { response.Error(c, err); return }
	c.Header("Location", "/api/v1/employees/"+result.EmployeeID)
	c.Header("ETag", response.ETag(result.Version))
	c.JSON(http.StatusCreated, employeeDTO(result))
}
func (h *Handler) Get(c *gin.Context) {
	result, err := h.useCases.Get(c.Request.Context(), c.GetString("account_id"), c.Param("id"))
	if err != nil { response.Error(c, err); return }
	c.Header("ETag", response.ETag(result.Version))
	c.JSON(http.StatusOK, employeeDTO(result))
}
func (h *Handler) List(c *gin.Context) {
	limit, ok := request.PageLimit(c)
	if !ok { return }
	query := um.EmployeeQuery{Factory: c.Query("factory"), Status: c.Query("status"), Query: c.Query("q"), Cursor: c.Query("cursor"), Limit: limit}
	result, err := h.useCases.List(c.Request.Context(), c.GetString("account_id"), query)
	if err != nil { response.Error(c, err); return }
	page := dto.EmployeePage{Items: []dto.Employee{}, NextCursor: result.NextCursor}
	for _, item := range result.Items { page.Items = append(page.Items, employeeDTO(item)) }
	c.JSON(http.StatusOK, page)
}
func (h *Handler) Update(c *gin.Context) {
	version, ok := request.ExpectedVersion(c)
	if !ok { return }
	var input dto.EmployeeUpdateRequest
	if !request.ReadJSON(c, &input, true) { return }
	result, err := h.useCases.Update(c.Request.Context(), c.GetString("account_id"), c.Param("id"), version, map[string]*string(input), request.Metadata(c))
	if err != nil { response.Error(c, err); return }
	c.Header("ETag", response.ETag(result.Version))
	c.JSON(http.StatusOK, employeeDTO(result))
}
func (h *Handler) ChangeStatus(c *gin.Context) {
	version, ok := request.ExpectedVersion(c)
	if !ok { return }
	var input dto.ChangeEmployeeStatusRequest
	if !request.ReadJSON(c, &input, true) { return }
	result, err := h.useCases.ChangeStatus(c.Request.Context(), c.GetString("account_id"), c.Param("id"), version,
		um.StatusChange{Status: employee.Status(input.Status), Reason: input.Reason, TerminatedOn: input.TerminatedOn}, request.Metadata(c))
	if err != nil { response.Error(c, err); return }
	c.Header("ETag", response.ETag(result.Version))
	c.JSON(http.StatusOK, dto.ChangeEmployeeStatusResponse{EmployeeID: result.EmployeeID,
		Status: dto.EmployeeStatus(result.Status), Revoked: dto.RevokedResources{
			QRCredentials: result.Revoked.QRCredentials, EmergencyTokens: result.Revoked.EmergencyTokens}})
}
func (h *Handler) Audit(c *gin.Context) {
	limit, ok := request.PageLimit(c)
	if !ok { return }
	result, err := h.useCases.Audit(c.Request.Context(), c.GetString("account_id"), c.Param("id"), c.Query("cursor"), limit)
	if err != nil { response.Error(c, err); return }
	items := []dto.Object{}
	for _, item := range result.Items {
		items = append(items, dto.Object{"audit_id": item.AuditID, "occurred_at": item.OccurredAt,
			"actor_account_id": item.ActorAccountID, "actor_role": item.ActorRole, "action": item.Action,
			"entity_type": item.EntityType, "entity_id": item.EntityID, "factory_id": item.FactoryID,
			"request_id": item.RequestID, "changes": item.Changes, "reason": item.Reason})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "next_cursor": result.NextCursor})
}
