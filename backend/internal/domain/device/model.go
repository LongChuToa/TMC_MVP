package device

import "time"

type Platform string

const (
	PlatformWebPWA  Platform = "WEB_PWA"
	PlatformAndroid Platform = "ANDROID"
	PlatformIOS     Platform = "IOS"
)

type Status string

const (
	StatusActive  Status = "ACTIVE"
	StatusRevoked Status = "REVOKED"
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
