package qr

import (
	"TMC_MVP/internal/delivery/api/dto"
	"TMC_MVP/internal/delivery/api/request"
	"TMC_MVP/internal/delivery/api/response"
	"TMC_MVP/internal/usecase/usermanagement/model"
	"context"
	"github.com/gin-gonic/gin"
	"net/http"
)

type UseCases interface {
	Register(context.Context, string, model.RegisterDevice, model.Metadata) (model.DeviceRegistration, error)
	Get(context.Context, string) (model.CredentialMetadata, error)
	Rotate(context.Context, string, string, model.Metadata) (model.CredentialMetadata, error)
	IssueEmergency(context.Context, string, int, model.Metadata) ([]string, error)
	RevokeDevice(context.Context, string, string, model.Metadata) error
	RevokeCredential(context.Context, string, string, model.Metadata) error
}
type Handler struct{ useCases UseCases }

func New(useCases UseCases) *Handler { return &Handler{useCases} }
func (h *Handler) Register(c *gin.Context) {
	var input dto.RegisterDeviceRequest
	if !request.ReadJSON(c, &input, false) {
		return
	}
	result, err := h.useCases.Register(c.Request.Context(), c.GetString("account_id"), model.RegisterDevice{Platform: string(input.Platform), PublicKey: input.PublicKey, FingerprintHash: input.FingerprintHash, Model: input.Model, AppVersion: input.AppVersion}, request.Metadata(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	c.Header("Location", "/api/v1/devices/"+result.DeviceID)
	c.JSON(http.StatusCreated, dto.RegisterDeviceResponse{DeviceID: result.DeviceID, KeyID: result.KeyID, Algorithm: result.Algorithm, TokenTTLSeconds: result.TokenTTLSeconds, NotAfter: result.NotAfter})
}
func (h *Handler) Get(c *gin.Context) {
	result, err := h.useCases.Get(c.Request.Context(), c.GetString("account_id"))
	if err != nil {
		response.Error(c, err)
		return
	}
	c.JSON(http.StatusOK, dto.QRCredentialMetadata{KeyID: result.KeyID, Algorithm: result.Algorithm, TokenTTLSeconds: result.TokenTTLSeconds, NotAfter: result.NotAfter})
}
func (h *Handler) Rotate(c *gin.Context) {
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
func (h *Handler) IssueEmergency(c *gin.Context) {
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
func (h *Handler) RevokeDevice(c *gin.Context) {
	if !request.NoBody(c) {
		return
	}
	if err := h.useCases.RevokeDevice(c.Request.Context(), c.GetString("account_id"), c.Param("id"), request.Metadata(c)); err != nil {
		response.Error(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
func (h *Handler) RevokeCredential(c *gin.Context) {
	if !request.NoBody(c) {
		return
	}
	if err := h.useCases.RevokeCredential(c.Request.Context(), c.GetString("account_id"), c.Param("id"), request.Metadata(c)); err != nil {
		response.Error(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
