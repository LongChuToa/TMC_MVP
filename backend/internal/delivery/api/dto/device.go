package dto

import "time"

type DevicePlatform string

const DevicePlatformWebPWA DevicePlatform = "WEB_PWA"

type RegisterDeviceRequest struct {
	FingerprintHash *string        `json:"fingerprint_hash,omitempty"`
	Platform        DevicePlatform `json:"platform" binding:"required,oneof=WEB_PWA"`
	Model           *string        `json:"model,omitempty"`
	AppVersion      *string        `json:"app_version,omitempty"`
	PublicKey       string         `json:"public_key" binding:"required,base64"`
}

type RegisterDeviceResponse struct {
	DeviceID        string    `json:"device_id"`
	KeyID           string    `json:"key_id"`
	Algorithm       string    `json:"algorithm"`
	TokenTTLSeconds int       `json:"token_ttl_seconds"`
	NotAfter        time.Time `json:"not_after"`
}
