package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"TMC_MVP/internal/domain/fault"
	"TMC_MVP/internal/usecase"
)

type edgeRepository struct{ tx *sql.Tx }

func (r *edgeRepository) ClaimUsage(ctx context.Context, factoryID string, hash []byte, at time.Time) (bool, error) {
	result, err := r.tx.ExecContext(ctx, `INSERT INTO user_qr.edge_token_usage_reports(factory_id,token_hash,used_at) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`, factoryID, hash, at)
	if err != nil {
		return false, translate(err)
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

func (r *edgeRepository) Snapshot(ctx context.Context, factoryID string) (result usecase.EdgeSnapshot, err error) {
	// One statement gives the timestamp, cursor and both projections the same
	// PostgreSQL MVCC snapshot, even though the unit of work is READ COMMITTED.
	var data []byte
	err = r.tx.QueryRowContext(ctx, `SELECT jsonb_build_object(
 'as_of',statement_timestamp(),
 'next_after',GREATEST(COALESCE((SELECT max(feed_seq) FROM user_qr.outbox_events),0),(SELECT pruned_through FROM user_qr.edge_feed_state WHERE singleton)),
 'verification_keys',COALESCE((SELECT jsonb_agg(k ORDER BY k.key_id) FROM (
  SELECT key_id,algorithm,encode(public_key,'base64') AS public_key,token_ttl_seconds,not_after,
   employee_id,employee_code,employee_status,employee_version,shift_code
  FROM user_qr.v_edge_qr_verification WHERE factory_code=(SELECT code FROM user_qr.factories WHERE factory_id=$1)) k),'[]'::jsonb),
 'emergency_token_hashes',COALESCE((SELECT jsonb_agg(t ORDER BY t.token_hash) FROM (
  SELECT encode(token_hash,'base64') AS token_hash,employee_id,employee_code,valid_from,valid_until
  FROM user_qr.v_edge_emergency_tokens WHERE factory_code=(SELECT code FROM user_qr.factories WHERE factory_id=$1)) t),'[]'::jsonb))`, factoryID).Scan(&data)
	if err != nil {
		return result, translate(err)
	}
	err = json.Unmarshal(data, &result)
	return result, err
}

func (r *edgeRepository) Events(ctx context.Context, factoryID string, after int64, limit int) (result usecase.EdgeEventPage, err error) {
	var data []byte
	err = r.tx.QueryRowContext(ctx, `SELECT jsonb_build_object(
 'pruned_through',(SELECT pruned_through FROM user_qr.edge_feed_state WHERE singleton),
 'latest',GREATEST(COALESCE((SELECT max(feed_seq) FROM user_qr.outbox_events),0),(SELECT pruned_through FROM user_qr.edge_feed_state WHERE singleton)),
 'events',COALESCE((SELECT jsonb_agg(e ORDER BY e.feed_seq) FROM (
  SELECT feed_seq,event_id,event_type,occurred_at,payload FROM user_qr.outbox_events
  WHERE feed_seq>$2 AND (factory_id=$1::uuid OR factory_id IS NULL) ORDER BY feed_seq LIMIT $3) e),'[]'::jsonb))`, factoryID, after, limit).Scan(&data)
	if err != nil {
		return result, translate(err)
	}
	var envelope struct {
		PrunedThrough int64               `json:"pruned_through"`
		Latest        int64               `json:"latest"`
		Events        []usecase.EdgeEvent `json:"events"`
	}
	if err = json.Unmarshal(data, &envelope); err != nil {
		return result, err
	}
	if after > 0 && after < envelope.PrunedThrough {
		return result, fault.New(fault.Gone, "CURSOR_EXPIRED", "Event cursor has expired; reload the factory snapshot.")
	}
	if after > envelope.Latest {
		return result, fault.Validation("Event cursor is ahead of the published feed.")
	}
	result.Events = envelope.Events
	if len(result.Events) > 0 {
		cursor := result.Events[len(result.Events)-1].FeedSeq
		result.NextAfter = &cursor
	}
	return result, nil
}

func (r *edgeRepository) Publish(ctx context.Context) error {
	if _, err := r.tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('user_qr.outbox_feed'))`); err != nil {
		return translate(err)
	}
	_, err := r.tx.ExecContext(ctx, `WITH pending AS MATERIALIZED (
 SELECT event_id,occurred_at FROM user_qr.outbox_events WHERE published_at IS NULL
 ORDER BY occurred_at,event_id LIMIT 500 FOR UPDATE
), numbered AS MATERIALIZED (
 SELECT event_id,nextval('user_qr.outbox_feed_seq') AS position FROM pending ORDER BY occurred_at,event_id
)
UPDATE user_qr.outbox_events o SET feed_seq=n.position,published_at=clock_timestamp(),publish_attempts=o.publish_attempts+1
FROM numbered n WHERE o.event_id=n.event_id`)
	if err != nil {
		return translate(err)
	}
	// Persist the exact deleted prefix; sequence gaps (including rollbacks) and
	// quiet factory feeds must never be mistaken for cursor expiration.
	_, err = r.tx.ExecContext(ctx, `UPDATE user_qr.edge_feed_state SET pruned_through=GREATEST(pruned_through,
 COALESCE((SELECT max(feed_seq) FROM user_qr.outbox_events WHERE published_at<clock_timestamp()-INTERVAL '30 days'),0)) WHERE singleton`)
	if err != nil {
		return translate(err)
	}
	_, err = r.tx.ExecContext(ctx, `DELETE FROM user_qr.outbox_events WHERE feed_seq<=(SELECT pruned_through FROM user_qr.edge_feed_state WHERE singleton)`)
	return translate(err)
}

type eventWriter struct{ tx *sql.Tx }

func (r *eventWriter) Append(ctx context.Context, e usecase.Event) error {
	_, err := r.tx.ExecContext(ctx, `INSERT INTO user_qr.outbox_events
 (event_id,aggregate_type,aggregate_id,event_type,factory_id,payload,occurred_at) VALUES ($1,$2,$3,$4,$5,$6::jsonb,$7)`,
		e.EventID, e.AggregateType, e.AggregateID, e.EventType, e.FactoryID, string(e.Payload), e.OccurredAt)
	return translate(err)
}
