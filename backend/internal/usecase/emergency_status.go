package usecase

import (
	"context"
	"encoding/hex"
	"time"

	"TMC_MVP/internal/domain/employee"
)

type EmergencyTokenState struct {
	TokenID   string
	TokenHash string
	Status    string
	ExpiresAt time.Time
}
type EmergencyStatus struct {
	ServerTime     time.Time
	LiveCount      int
	AvailableSlots int
	Items          []EmergencyTokenState
}

// Read status independently of issuance. This preserves existing []string
// issuance responses and encrypted idempotency replays without a migration.
func (s *QRService) EmergencyStatus(ctx context.Context, accountID string) (result EmergencyStatus, err error) {
	err = s.self(ctx, accountID, "profile:read_self", false, func(r Repositories, _ Actor, e *employee.Employee) error {
		now := s.clock.Now()
		items, err := r.EmergencyTokens.RecentByEmployeeID(ctx, e.EmployeeID, now)
		if err != nil {
			return err
		}
		result = EmergencyStatus{ServerTime: now, Items: []EmergencyTokenState{}}
		for _, item := range items {
			status := string(item.Status)
			if status == "ISSUED" {
				if item.ValidUntil.After(now) {
					result.LiveCount++
				} else {
					status = "EXPIRED"
				}
			}
			result.Items = append(result.Items, EmergencyTokenState{TokenID: item.TokenID, TokenHash: hex.EncodeToString(item.TokenHash), Status: status, ExpiresAt: item.ValidUntil})
		}
		result.AvailableSlots = 5 - result.LiveCount
		return nil
	})
	return result, err
}
