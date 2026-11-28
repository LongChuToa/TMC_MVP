package edgesync

import (
	emergencytoken "TMC_MVP/internal/domain/emergency_token"
	"TMC_MVP/internal/domain/fault"
	"TMC_MVP/internal/usecase/usermanagement/model"
	"TMC_MVP/internal/usecase/usermanagement/policy"
	"TMC_MVP/internal/usecase/usermanagement/port"
	"TMC_MVP/internal/usecase/usermanagement/workflow"
	"context"
	"encoding/hex"
	"sort"
	"time"
)

type Service struct {
	transactions port.UnitOfWork
	clock        port.Clock
	journal      *workflow.Journal
}

func New(transactions port.UnitOfWork, ids port.IDGenerator, clock port.Clock) *Service {
	return &Service{transactions, clock, workflow.NewJournal(ids, clock)}
}
func (s *Service) Snapshot(ctx context.Context, factoryCode string) (result model.EdgeSnapshot, err error) {
	if !policy.ValidFactoryCode(factoryCode) {
		return result, fault.Validation("Invalid factory code.")
	}
	err = s.transactions.Within(ctx, func(r port.Repositories) error {
		f, err := r.Factories.FindByCode(ctx, factoryCode)
		if err != nil {
			return err
		}
		result, err = r.Edge.Snapshot(ctx, f.FactoryID)
		return err
	})
	return result, err
}
func (s *Service) Events(ctx context.Context, factoryCode string, after int64) (result model.EdgeEventPage, err error) {
	if !policy.ValidFactoryCode(factoryCode) || after < 0 {
		return result, fault.Validation("Invalid factory or event cursor.")
	}
	err = s.transactions.Within(ctx, func(r port.Repositories) error {
		f, err := r.Factories.FindByCode(ctx, factoryCode)
		if err != nil {
			return err
		}
		result, err = r.Edge.Events(ctx, f.FactoryID, after, 500)
		return err
	})
	return result, err
}
func (s *Service) Publish(ctx context.Context) error {
	return s.transactions.Within(ctx, func(r port.Repositories) error { return r.Edge.Publish(ctx) })
}

func (s *Service) ReportUsage(ctx context.Context, factoryCode string, input []model.EmergencyUsage, meta model.Metadata) error {
	if !policy.ValidFactoryCode(factoryCode) || len(input) < 1 || len(input) > 500 {
		return fault.Validation("Expected a valid factory and 1 to 500 usage records.")
	}
	type usage struct {
		hash []byte
		at   time.Time
	}
	items := make([]usage, 0, len(input))
	seen := map[string]time.Time{}
	for _, item := range input {
		hash, err := policy.Decode32(item.TokenHash)
		if err != nil {
			return err
		}
		if item.UsedAt.IsZero() || item.UsedAt.After(s.clock.Now().Add(30*time.Second)) {
			return fault.Validation("Invalid token usage timestamp.")
		}
		if previous, ok := seen[item.TokenHash]; ok {
			if !previous.Equal(item.UsedAt) {
				return fault.Validation("Conflicting timestamps for the same token.")
			}
			continue
		}
		seen[item.TokenHash] = item.UsedAt
		items = append(items, usage{hash, item.UsedAt})
	}
	// Lock tokens in a stable order so overlapping reports cannot deadlock.
	sort.Slice(items, func(i, j int) bool { return hex.EncodeToString(items[i].hash) < hex.EncodeToString(items[j].hash) })
	return s.transactions.Within(ctx, func(r port.Repositories) error {
		f, err := r.Factories.FindByCode(ctx, factoryCode)
		if err != nil {
			return err
		}
		for _, item := range items {
			t, err := r.EmergencyTokens.FindByHash(ctx, item.hash)
			if err != nil {
				return err
			}
			e, err := r.Employees.FindByID(ctx, t.EmployeeID)
			if err != nil {
				return err
			}
			if e.FactoryID != f.FactoryID {
				return fault.Denied
			}
			if item.at.Before(t.ValidFrom) || !item.at.Before(t.ValidUntil) {
				return fault.Validation("Token was used outside its validity window.")
			}
			claimed, err := r.Edge.ClaimUsage(ctx, f.FactoryID, item.hash, item.at)
			if err != nil {
				return err
			}
			if !claimed {
				continue
			}
			if t.Status == emergencytoken.StatusUsed && t.UsedAt != nil && t.UsedAtFactoryID != nil && t.UsedAt.Equal(item.at) && *t.UsedAtFactoryID == f.FactoryID {
				continue
			}
			action, event := "EMERGENCY_TOKEN.USE", "EmergencyTokenUsed"
			if t.Status != emergencytoken.StatusIssued {
				// Preserve terminal state; record a conflicting offline report for audit.
				action, event = "EMERGENCY_TOKEN.REUSE", "EmergencyTokenUsageConflict"
			} else if err = r.EmergencyTokens.MarkUsed(ctx, t.TokenID, f.FactoryID, item.at); err != nil {
				return err
			}
			payload := map[string]any{"employee_id": e.EmployeeID, "token_hash_hex": hex.EncodeToString(item.hash), "used_at": item.at, "factory_code": f.Code}
			if err = s.journal.Audit(ctx, r.Audit, model.Actor{}, meta, action, "EMERGENCY_TOKEN", t.TokenID, &f.FactoryID, payload, ""); err != nil {
				return err
			}
			if err = s.journal.Event(ctx, r.Events, "EMERGENCY_TOKEN", t.TokenID, event, &f.FactoryID, payload); err != nil {
				return err
			}
		}
		return nil
	})
}
