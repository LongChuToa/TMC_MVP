package dto

import "time"

type EdgeSnapshot struct {
	AsOf                 time.Time `json:"as_of"`
	VerificationKeys     []Object  `json:"verification_keys,omitempty"`
	EmergencyTokenHashes []Object  `json:"emergency_token_hashes,omitempty"`
}

type EdgeEvent struct {
	FeedSeq    int64     `json:"feed_seq"`
	EventID    string    `json:"event_id"`
	EventType  string    `json:"event_type"`
	OccurredAt time.Time `json:"occurred_at"`
	Payload    Object    `json:"payload"`
}

type EdgeEventPage struct {
	Events    []EdgeEvent `json:"events"`
	NextAfter *int64      `json:"next_after,omitempty"`
}
