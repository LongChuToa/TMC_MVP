package workflow

import (
	"TMC_MVP/internal/domain/fault"
	"TMC_MVP/internal/usecase/usermanagement/model"
	"TMC_MVP/internal/usecase/usermanagement/policy"
	"TMC_MVP/internal/usecase/usermanagement/port"
	"context"
	"encoding/json"
)

type Journal struct {
	ids   port.IDGenerator
	clock port.Clock
}

func NewJournal(ids port.IDGenerator, clock port.Clock) *Journal {
	return &Journal{ids: ids, clock: clock}
}
func (j *Journal) Audit(ctx context.Context, writer port.AuditWriter, actor model.Actor, meta model.Metadata, action, entity, id string, factoryID *string, changes any, reason string) error {
	auditID, err := j.ids.New()
	if err != nil {
		return err
	}
	data, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	entry := model.AuditEntry{AuditID: auditID, OccurredAt: j.clock.Now(), ActorAccountID: &actor.AccountID,
		Action: action, EntityType: entity, EntityID: id, FactoryID: factoryID, Changes: data}
	if actor.AccountID == "" {
		entry.ActorAccountID = nil
	}
	if meta.RequestID != "" {
		if !policy.ValidUUID(meta.RequestID) {
			return fault.Validation("Request ID must be a UUID.")
		}
		entry.RequestID = &meta.RequestID
	}
	if meta.SourceIP != "" {
		entry.SourceIP = &meta.SourceIP
	}
	if reason != "" {
		entry.Reason = &reason
	}
	return writer.Append(ctx, entry)
}
func (j *Journal) Event(ctx context.Context, writer port.EventWriter, aggregate, id, eventType string, factoryID *string, payload any) error {
	eventID, err := j.ids.New()
	if err != nil {
		return err
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return writer.Append(ctx, model.Event{EventID: eventID, AggregateType: aggregate, AggregateID: id,
		EventType: eventType, FactoryID: factoryID, Payload: data, OccurredAt: j.clock.Now()})
}
