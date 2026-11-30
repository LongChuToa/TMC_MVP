package model

import (
	"encoding/json"
	"time"
)

type RegisterDevice struct {
	Platform, PublicKey                string
	FingerprintHash, Model, AppVersion *string
}

type DeviceRegistration struct {
	DeviceID string
	CredentialMetadata
}

type CredentialMetadata struct {
	KeyID           string
	Algorithm       string
	TokenTTLSeconds int
	NotAfter        time.Time
}

type EdgeKey struct {
	KeyID           string    `json:"key_id"`
	Algorithm       string    `json:"algorithm"`
	PublicKey       string    `json:"public_key"`
	TokenTTLSeconds int       `json:"token_ttl_seconds"`
	NotAfter        time.Time `json:"not_after"`
	EmployeeID      string    `json:"employee_id"`
	EmployeeCode    string    `json:"employee_code"`
	EmployeeStatus  string    `json:"employee_status"`
	EmployeeVersion int       `json:"employee_version"`
	ShiftCode       *string   `json:"shift_code"`
}

type EdgeEmergencyToken struct {
	TokenHash    string    `json:"token_hash"`
	EmployeeID   string    `json:"employee_id"`
	EmployeeCode string    `json:"employee_code"`
	ValidFrom    time.Time `json:"valid_from"`
	ValidUntil   time.Time `json:"valid_until"`
}

type EdgeSnapshot struct {
	AsOf                 time.Time            `json:"as_of"`
	NextAfter            int64                `json:"next_after"`
	VerificationKeys     []EdgeKey            `json:"verification_keys"`
	EmergencyTokenHashes []EdgeEmergencyToken `json:"emergency_token_hashes"`
}

type EdgeEvent struct {
	FeedSeq    int64           `json:"feed_seq"`
	EventID    string          `json:"event_id"`
	EventType  string          `json:"event_type"`
	OccurredAt time.Time       `json:"occurred_at"`
	Payload    json.RawMessage `json:"payload"`
}

type EdgeEventPage struct {
	Events    []EdgeEvent `json:"events"`
	NextAfter *int64      `json:"next_after"`
}

type EmergencyUsage struct {
	TokenHash string    `json:"token_hash"`
	UsedAt    time.Time `json:"used_at"`
}
