package refreshtoken

import "time"

type RevokeReason string

const (
	RevokeReasonRotated         RevokeReason = "ROTATED"
	RevokeReasonLogout          RevokeReason = "LOGOUT"
	RevokeReasonReuseDetected   RevokeReason = "REUSE_DETECTED"
	RevokeReasonAccountDisabled RevokeReason = "ACCOUNT_DISABLED"
)

type RefreshToken struct {
	TokenID      string
	AccountID    string
	FamilyID     string
	TokenHash    []byte
	IssuedAt     time.Time
	ExpiresAt    time.Time
	ReplacedBy   *string
	RevokedAt    *time.Time
	RevokeReason *RevokeReason
	UserAgent    *string
	SourceIP     *string
}
