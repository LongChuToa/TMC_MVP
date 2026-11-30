package device

import "time"

type Platform string

const (
	PlatformWebPWA Platform = "WEB_PWA"
)

type Status string

const (
	StatusActive Status = "ACTIVE"
)

type Device struct {
	DeviceID        string
	EmployeeID      string
	FingerprintHash []byte
	Platform        Platform
	Model           *string
	AppVersion      *string
	Status          Status
	RegisteredAt    time.Time
	LastSeenAt      *time.Time
	RevokedAt       *time.Time
	RevokeReason    *string
}
