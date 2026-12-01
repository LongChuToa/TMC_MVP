package dto

import "time"

type IssueEmergencyTokensRequest struct {
	Count int `json:"count" binding:"required,min=1,max=5"`
}

type IssueEmergencyTokensResponse struct {
	Tokens []string `json:"tokens,omitempty"`
}

type EmergencyTokenState struct {
	TokenID   string    `json:"token_id"`
	TokenHash string    `json:"token_hash"`
	Status    string    `json:"status"`
	ExpiresAt time.Time `json:"expires_at"`
}
type EmergencyStatus struct {
	ServerTime     time.Time             `json:"server_time"`
	LiveCount      int                   `json:"live_count"`
	AvailableSlots int                   `json:"available_slots"`
	Items          []EmergencyTokenState `json:"items"`
}

type EmergencyTokenUsageItem struct {
	TokenHash string    `json:"token_hash" binding:"required"`
	UsedAt    time.Time `json:"used_at" binding:"required"`
}
