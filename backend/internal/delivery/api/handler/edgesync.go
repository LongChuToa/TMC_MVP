package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"

	"TMC_MVP/internal/delivery/api/dto"
	"TMC_MVP/internal/delivery/api/request"
	"TMC_MVP/internal/delivery/api/response"
	"TMC_MVP/internal/domain/fault"
	"TMC_MVP/internal/usecase"
)

type EdgeUseCases interface {
	Snapshot(context.Context, string) (usecase.EdgeSnapshot, error)
	Events(context.Context, string, int64) (usecase.EdgeEventPage, error)
	ReportUsage(context.Context, string, []usecase.EmergencyUsage, usecase.Metadata) error
}
type EdgeHandler struct{ useCases EdgeUseCases }

func NewEdgeHandler(useCases EdgeUseCases) *EdgeHandler { return &EdgeHandler{useCases} }
func (h *EdgeHandler) Snapshot(c *gin.Context) {
	result, err := h.useCases.Snapshot(c.Request.Context(), c.Param("factory"))
	if err != nil {
		response.Error(c, err)
		return
	}
	keys := make([]dto.Object, 0, len(result.VerificationKeys))
	tokens := make([]dto.Object, 0, len(result.EmergencyTokenHashes))
	for _, k := range result.VerificationKeys {
		keys = append(keys, dto.Object{"key_id": k.KeyID, "algorithm": k.Algorithm, "public_key": k.PublicKey, "token_ttl_seconds": k.TokenTTLSeconds, "not_after": k.NotAfter, "employee_id": k.EmployeeID, "employee_code": k.EmployeeCode, "employee_status": k.EmployeeStatus, "employee_version": k.EmployeeVersion, "shift_code": k.ShiftCode})
	}
	for _, t := range result.EmergencyTokenHashes {
		tokens = append(tokens, dto.Object{"token_hash": t.TokenHash, "employee_id": t.EmployeeID, "employee_code": t.EmployeeCode, "valid_from": t.ValidFrom, "valid_until": t.ValidUntil})
	}
	c.JSON(http.StatusOK, dto.EdgeSnapshot{AsOf: result.AsOf, NextAfter: result.NextAfter, VerificationKeys: keys, EmergencyTokenHashes: tokens})
}
func (h *EdgeHandler) Events(c *gin.Context) {
	query, err := url.ParseQuery(c.Request.URL.RawQuery)
	if err != nil {
		response.Error(c, fault.Validation("Invalid query parameters."))
		return
	}
	var after int64
	for name, values := range query {
		if name != "after" || len(values) != 1 {
			response.Error(c, fault.Validation("Expected a single after query parameter."))
			return
		}
	}
	if values, present := query["after"]; present {
		after, err = strconv.ParseInt(values[0], 10, 64)
		if err != nil || after < 0 {
			response.Error(c, fault.Validation("after must be a non-negative integer."))
			return
		}
	}
	result, err := h.useCases.Events(c.Request.Context(), c.Param("factory"), after)
	if err != nil {
		response.Error(c, err)
		return
	}
	items := make([]dto.EdgeEvent, 0, len(result.Events))
	for _, e := range result.Events {
		var payload dto.Object
		if err = json.Unmarshal(e.Payload, &payload); err != nil {
			response.Error(c, err)
			return
		}
		items = append(items, dto.EdgeEvent{FeedSeq: e.FeedSeq, EventID: e.EventID, EventType: e.EventType, OccurredAt: e.OccurredAt, Payload: payload})
	}
	c.JSON(http.StatusOK, dto.EdgeEventPage{Events: items, NextAfter: result.NextAfter})
}
func (h *EdgeHandler) ReportUsage(c *gin.Context) {
	var input []dto.EmergencyTokenUsageItem
	if !request.ReadJSONArray(c, &input, 500) {
		return
	}
	command := make([]usecase.EmergencyUsage, 0, len(input))
	for _, item := range input {
		command = append(command, usecase.EmergencyUsage{TokenHash: item.TokenHash, UsedAt: item.UsedAt})
	}
	if err := h.useCases.ReportUsage(c.Request.Context(), c.Param("factory"), command, request.Metadata(c)); err != nil {
		response.Error(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
