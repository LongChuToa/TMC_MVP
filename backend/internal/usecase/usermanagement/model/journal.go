package model

import (
	"encoding/json"
	"time"
)

type AuditEntry struct {
	AuditID string
	OccurredAt time.Time
	ActorAccountID, ActorRole *string
	Action, EntityType, EntityID string
	FactoryID, RequestID, SourceIP *string
	Changes json.RawMessage
	Reason *string
}
type AuditCursor struct { At time.Time; ID string }
type AuditPage struct { Items []AuditEntry; NextCursor *string }
type Event struct {
	EventID, AggregateType, AggregateID, EventType string
	FactoryID *string
	Payload json.RawMessage
	OccurredAt time.Time
}
type RevokedKey struct { ID, KeyID string }
type RevokedToken struct { ID, HashHex string }
