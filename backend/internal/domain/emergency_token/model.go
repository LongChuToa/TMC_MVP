package emergencytoken

import "time"

type Status string

const (
	StatusIssued  Status = "ISSUED"
	StatusUsed    Status = "USED"
	StatusRevoked Status = "REVOKED"
)

type EmergencyToken struct {
	TokenID         string
	CredentialID    string
	EmployeeID      string
	TokenHash       []byte
	Status          Status
	ValidFrom       time.Time
	ValidUntil      time.Time
	IssuedAt        time.Time
	UsedAt          *time.Time
	UsedAtFactoryID *string
	RevokedAt       *time.Time
}
