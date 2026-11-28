package qrcredential

import "time"

type Algorithm string

const AlgorithmEd25519 Algorithm = "ED25519"

type Status string

const (
	StatusActive  Status = "ACTIVE"
	StatusRotated Status = "ROTATED"
	StatusRevoked Status = "REVOKED"
)

// TokenTTLSeconds is fixed at 30 for the MVP described in the README.
const TokenTTLSeconds = 30

type QRCredential struct {
	CredentialID         string
	KeyID                string
	EmployeeID           string
	DeviceID             string
	Algorithm            Algorithm
	PublicKey            []byte
	TokenTTLSeconds      int
	Status               Status
	IssuedAt             time.Time
	NotAfter             time.Time
	ReplacesCredentialID *string
	RotatedAt            *time.Time
	RevokedAt            *time.Time
	RevokeReason         *string
}
