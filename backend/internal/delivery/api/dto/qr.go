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
