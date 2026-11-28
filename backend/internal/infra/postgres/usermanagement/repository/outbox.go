package repository

import (
	"context"
	"database/sql"
	um "TMC_MVP/internal/usecase/usermanagement/model"
)

type eventWriter struct { tx *sql.Tx }

func (r *eventWriter) Append(ctx context.Context, e um.Event) error {
	_, err := r.tx.ExecContext(ctx, `INSERT INTO user_qr.outbox_events
 (event_id,aggregate_type,aggregate_id,event_type,factory_id,payload,occurred_at) VALUES ($1,$2,$3,$4,$5,$6::jsonb,$7)`,
		e.EventID, e.AggregateType, e.AggregateID, e.EventType, e.FactoryID, string(e.Payload), e.OccurredAt)
	return translate(err)
}
