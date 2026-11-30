package postgres

import (
	"context"
	"database/sql"

	accountrole "TMC_MVP/internal/domain/account_role"
	"TMC_MVP/internal/usecase"
)

type auditRepository struct{ tx *sql.Tx }

func (r *auditRepository) Append(ctx context.Context, a usecase.AuditEntry) error {
	_, err := r.tx.ExecContext(ctx, `INSERT INTO user_qr.audit_log
 (audit_id,occurred_at,actor_account_id,actor_role,action,entity_type,entity_id,factory_id,request_id,source_ip,changes,reason)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::inet,$11::jsonb,$12)`, a.AuditID, a.OccurredAt, a.ActorAccountID,
		a.ActorRole, a.Action, a.EntityType, a.EntityID, a.FactoryID, a.RequestID, a.SourceIP, string(a.Changes), a.Reason)
	return translate(err)
}

func (r *auditRepository) History(ctx context.Context, id string, scope accountrole.PermissionScope, cursor *usecase.AuditCursor, limit int) ([]usecase.AuditEntry, error) {
	p := &parameters{}
	entity := p.add(id) + "::uuid"
	query := `SELECT a.audit_id,a.occurred_at,a.actor_account_id,a.actor_role,a.action,a.entity_type,a.entity_id,
 a.factory_id,a.request_id,a.source_ip::text,a.changes,a.reason FROM user_qr.audit_log a WHERE (` +
		`(a.entity_type='EMPLOYEE' AND a.entity_id=` + entity + `) OR ` +
		`(a.entity_type='ACCOUNT' AND a.entity_id IN (SELECT account_id FROM user_qr.user_accounts WHERE employee_id=` + entity + `)) OR ` +
		`(a.entity_type='DEVICE' AND a.entity_id IN (SELECT device_id FROM user_qr.devices WHERE employee_id=` + entity + `)) OR ` +
		`(a.entity_type='QR_CREDENTIAL' AND a.entity_id IN (SELECT credential_id FROM user_qr.qr_credentials WHERE employee_id=` + entity + `)) OR ` +
		`(a.entity_type='EMERGENCY_TOKEN' AND a.entity_id IN (SELECT token_id FROM user_qr.emergency_tokens WHERE employee_id=` + entity + `))) AND ` +
		p.scope("a.factory_id", scope.AllFactories, scope.FactoryIDs)
	if cursor != nil {
		query += " AND (a.occurred_at,a.audit_id)<(" + p.add(cursor.At) + "," + p.add(cursor.ID) + "::uuid)"
	}
	query += " ORDER BY a.occurred_at DESC,a.audit_id DESC LIMIT " + p.add(limit)
	rows, err := r.tx.QueryContext(ctx, query, p.values...)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()
	items := []usecase.AuditEntry{}
	for rows.Next() {
		var a usecase.AuditEntry
		if err = rows.Scan(&a.AuditID, &a.OccurredAt, &a.ActorAccountID, &a.ActorRole, &a.Action, &a.EntityType,
			&a.EntityID, &a.FactoryID, &a.RequestID, &a.SourceIP, &a.Changes, &a.Reason); err != nil {
			return nil, translate(err)
		}
		items = append(items, a)
	}
	return items, translate(rows.Err())
}
