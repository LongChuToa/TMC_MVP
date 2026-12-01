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

type QRUseCases interface {
	Register(context.Context, string, usecase.RegisterDevice, usecase.Metadata) (usecase.DeviceRegistration, error)
	Get(context.Context, string) (usecase.CredentialMetadata, error)
	Rotate(context.Context, string, string, usecase.Metadata) (usecase.CredentialMetadata, error)
	IssueEmergency(context.Context, string, int, usecase.Metadata) ([]string, error)
	EmergencyStatus(context.Context, string) (usecase.EmergencyStatus, error)
	RevokeDevice(context.Context, string, string, usecase.Metadata) error
	RevokeCredential(context.Context, string, string, usecase.Metadata) error
}
type QRHandler struct{ useCases QRUseCases }

func NewQRHandler(useCases QRUseCases) *QRHandler { return &QRHandler{useCases} }
func (h *QRHandler) Register(c *gin.Context) {
	var input dto.RegisterDeviceRequest
	if !request.ReadJSON(c, &input, false) {
		return
	}
	result, err := h.useCases.Register(c.Request.Context(), c.GetString("account_id"), usecase.RegisterDevice{Platform: string(input.Platform), PublicKey: input.PublicKey, FingerprintHash: input.FingerprintHash, Model: input.Model, AppVersion: input.AppVersion}, request.Metadata(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	c.Header("Location", "/api/v1/devices/"+result.DeviceID)
	c.JSON(http.StatusCreated, dto.RegisterDeviceResponse{DeviceID: result.DeviceID, KeyID: result.KeyID, Algorithm: result.Algorithm, TokenTTLSeconds: result.TokenTTLSeconds, NotAfter: result.NotAfter})
}
func (h *QRHandler) Get(c *gin.Context) {
	result, err := h.useCases.Get(c.Request.Context(), c.GetString("account_id"))
	if err != nil {
		response.Error(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.QRCredentialMetadata{KeyID: result.KeyID, Algorithm: result.Algorithm, TokenTTLSeconds: result.TokenTTLSeconds, NotAfter: result.NotAfter})
}
func (h *QRHandler) Rotate(c *gin.Context) {
	var input dto.RotateQRCredentialRequest
	if !request.ReadJSON(c, &input, false) {
		return
	}
	result, err := h.useCases.Rotate(c.Request.Context(), c.GetString("account_id"), input.PublicKey, request.Metadata(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.RotateQRCredentialResponse{KeyID: result.KeyID})
}
func (h *QRHandler) IssueEmergency(c *gin.Context) {
	var input dto.IssueEmergencyTokensRequest
	if !request.ReadJSON(c, &input, false) {
		return
	}
	result, err := h.useCases.IssueEmergency(c.Request.Context(), c.GetString("account_id"), input.Count, request.Metadata(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	c.JSON(http.StatusCreated, dto.IssueEmergencyTokensResponse{Tokens: result})
}
func (h *QRHandler) RevokeDevice(c *gin.Context) {
	if !request.NoBody(c) {
		return
	}
	if err := h.useCases.RevokeDevice(c.Request.Context(), c.GetString("account_id"), c.Param("id"), request.Metadata(c)); err != nil {
		response.Error(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *QRHandler) EmergencyStatus(c *gin.Context) {
	result, err := h.useCases.EmergencyStatus(c.Request.Context(), c.GetString("account_id"))
	if err != nil {
		response.Error(c, err)
		return
	}
	items := []dto.EmergencyTokenState{}
	for _, item := range result.Items {
		items = append(items, dto.EmergencyTokenState{TokenID: item.TokenID, TokenHash: item.TokenHash, Status: item.Status, ExpiresAt: item.ExpiresAt})
	}
	c.JSON(http.StatusOK, dto.EmergencyStatus{ServerTime: result.ServerTime, LiveCount: result.LiveCount, AvailableSlots: result.AvailableSlots, Items: items})
}
func (h *QRHandler) RevokeCredential(c *gin.Context) {
	if !request.NoBody(c) {
		return
	}
	if err := h.useCases.RevokeCredential(c.Request.Context(), c.GetString("account_id"), c.Param("id"), request.Metadata(c)); err != nil {
		response.Error(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
