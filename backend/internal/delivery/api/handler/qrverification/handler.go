package qrverification

import (
	"TMC_MVP/internal/delivery/api/middleware"
	"TMC_MVP/internal/delivery/api/request"
	"TMC_MVP/internal/delivery/api/response"
	"TMC_MVP/internal/domain/fault"
	"TMC_MVP/internal/usecase"
	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
	"net/http"
)

type Handler struct{ verifier usecase.IQrVerification }

func New(verifier usecase.IQrVerification) *Handler { return &Handler{verifier: verifier} }

func (h *Handler) Verify(c *gin.Context) {
	value, exists := c.Get(middleware.QRGateContext)
	gate, ok := value.(usecase.QRGate)
	if !exists || !ok {
		response.Error(c, fault.Denied)
		return
	}
	var input struct {
		RawQR *string `json:"qr_payload"`
	}
	if !request.ReadJSON(c, &input, false) {
		return
	}
	if input.RawQR == nil {
		response.Error(c, fault.Validation("qr_payload must be a string."))
		return
	}
	decision, err := h.verifier.Verify(c.Request.Context(), usecase.QRVerificationRequest{QRGate: gate, RawQR: *input.RawQR, RequestID: request.Metadata(c).RequestID})
	if err != nil {
		response.Error(c, err)
		return
	}
	writeDecision(c, gate, decision)
}

func (h *Handler) VerifyEmergency(c *gin.Context) {
	value, exists := c.Get(middleware.QRGateContext)
	gate, ok := value.(usecase.QRGate)
	if !exists || !ok {
		response.Error(c, fault.Denied)
		return
	}
	var input struct {
		Token *string `json:"token"`
	}
	if !request.ReadJSON(c, &input, false) {
		return
	}
	if input.Token == nil {
		response.Error(c, fault.Validation("token must be a string."))
		return
	}
	decision, err := h.verifier.VerifyEmergency(c.Request.Context(), usecase.EmergencyVerificationRequest{QRGate: gate, RawToken: *input.Token, RequestID: request.Metadata(c).RequestID})
	if err != nil {
		response.Error(c, err)
		return
	}
	writeDecision(c, gate, decision)
}

func writeDecision(c *gin.Context, gate usecase.QRGate, decision usecase.QRVerificationDecision) {
	c.Header("Cache-Control", "no-store")
	log.Info().Str("verification_id", decision.VerificationID).Str("request_id", decision.RequestID).
		Str("factory", gate.FactoryCode).Str("gate", gate.GateID).Bool("allowed", decision.Allowed).
		Str("reason", decision.Reason).Msg("QR verification decision")
	c.JSON(http.StatusOK, decision)
}
