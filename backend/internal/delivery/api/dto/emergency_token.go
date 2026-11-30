package dto

import "time"

type IssueEmergencyTokensRequest struct {
	Count int `json:"count" binding:"required,min=1,max=5"`
}

type IssueEmergencyTokensResponse struct {
	Tokens []string `json:"tokens,omitempty"`
}

type EmergencyTokenUsageItem struct {
	TokenHash string    `json:"token_hash" binding:"required"`
	UsedAt    time.Time `json:"used_at" binding:"required"`
}
