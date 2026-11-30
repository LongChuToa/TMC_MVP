package model

import (
	"encoding/json"
)

type Metadata struct {
	RequestID, SourceIP, UserAgent, IdempotencyKey string
	Payload json.RawMessage
}
type Actor struct { AccountID, EmployeeID string }

type ResultKind uint8
const (
	Created ResultKind = iota + 1
	Updated
	NoContent
)
