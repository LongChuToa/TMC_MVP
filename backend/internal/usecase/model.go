package usecase

import (
	"encoding/json"
	"time"

	"TMC_MVP/internal/domain/employee"
)

type GrantRole struct {
	RoleCode    string
	FactoryCode *string
}
type RoleGrant struct {
	GrantID, AccountID, RoleCode string
	FactoryCode                  *string
	GrantedAt                    time.Time
	RevokedAt                    *time.Time
}

type Principal struct {
	AccountID, EmployeeID, Username, DisplayName string
	Permissions                                  []string
	PermissionFactories                          map[string][]string
	FactoryScope                                 *string
	Roles                                        []RoleGrant
}

type Login struct{ Username, Password string }
type SessionResult struct {
	AccessToken, RefreshToken string
	ExpiresIn                 int
}

type Metadata struct {
	RequestID, SourceIP, UserAgent, IdempotencyKey string
	Payload                                        json.RawMessage
}
type Actor struct{ AccountID, EmployeeID string }

type ResultKind uint8

const (
	Created ResultKind = iota + 1
	Updated
	NoContent
)

type CreateEmployee struct {
	EmployeeCode, FactoryCode, FullName, HiredOn, Username, Password string
	WorkEmail, PhoneNumber, NationalID                               *string
	Department, JobTitle, ShiftCode, HRExternalID                    *string
}
type EmployeeProfile struct {
	Username, AccountStatus                                    string
	LockedUntil                                                *time.Time
	AccountID, EmployeeID, EmployeeCode, FactoryCode, FullName string
	WorkEmail, PhoneNumber, NationalID                         *string
	Department, JobTitle, ShiftCode                            *string
	Status                                                     employee.Status
	HiredOn                                                    string
	TerminatedOn                                               *string
	Version                                                    int
}
type EmployeePage struct {
	Items      []EmployeeProfile
	NextCursor *string
}
type EmployeeQuery struct {
	Factory, Status, ShiftCode, Query, Cursor string
	Limit                                     int
}
type StatusChange struct {
	Status       employee.Status
	Reason       string
	TerminatedOn *string
}
type Revocations struct{ QRCredentials, EmergencyTokens int }
type StatusResult struct {
	EmployeeID string
	Status     employee.Status
	Version    int
	Revoked    Revocations
}

type BasicEmployee struct {
	EmployeeID, EmployeeCode, FullName, FactoryCode string
	Department, JobTitle, ShiftCode                 *string
	Status                                          employee.Status
	Version                                         int
}
type AccessStatus struct {
	EmployeeCode, FactoryCode string
	EmployeeStatus            employee.Status
	ActiveKeyID               *string
	MayEnter                  bool
}

type AuditEntry struct {
	AuditID                        string
	OccurredAt                     time.Time
	ActorAccountID, ActorRole      *string
	Action, EntityType, EntityID   string
	FactoryID, RequestID, SourceIP *string
	Changes                        json.RawMessage
	Reason                         *string
}
type AuditCursor struct {
	At time.Time
	ID string
}
type AuditPage struct {
	Items      []AuditEntry
	NextCursor *string
}
type Event struct {
	EventID, AggregateType, AggregateID, EventType string
	FactoryID                                      *string
	Payload                                        json.RawMessage
	OccurredAt                                     time.Time
}
type RevokedKey struct{ ID, KeyID string }
type RevokedToken struct{ ID, HashHex string }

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
