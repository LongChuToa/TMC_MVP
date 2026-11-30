package dto

import "time"

type QRCredentialMetadata struct {
	KeyID           string    `json:"key_id"`
	TokenTTLSeconds int       `json:"token_ttl_seconds"`
	NotAfter        time.Time `json:"not_after"`
	Algorithm       string    `json:"algorithm,omitempty"`
}

type RotateQRCredentialRequest struct {
	PublicKey string `json:"public_key" binding:"required,base64"`
}

type RotateQRCredentialResponse struct {
	KeyID string `json:"key_id"`
}

type DynamicQRPayload struct {
	Version    int    `json:"version" binding:"required,oneof=1"`
	EmployeeID string `json:"employee_id" binding:"required,uuid"`
	KeyID      string `json:"key_id" binding:"required"`
	IssuedAt   int64  `json:"issued_at" binding:"required"`
	ExpiresAt  int64  `json:"expires_at" binding:"required"`
	Nonce      string `json:"nonce" binding:"required"`
	Signature  string `json:"signature" binding:"required"`
}
