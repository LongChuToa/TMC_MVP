package repository

import (
	"context"
	"database/sql"
	"time"

	refreshtoken "TMC_MVP/internal/domain/refresh_token"
)

type sessionRepository struct { tx *sql.Tx }

func (r *sessionRepository) Create(ctx context.Context, t *refreshtoken.RefreshToken) error {
	_, err := r.tx.ExecContext(ctx, `INSERT INTO user_qr.refresh_tokens
 (token_id,account_id,family_id,token_hash,issued_at,expires_at,user_agent,source_ip)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8::inet)`, t.TokenID, t.AccountID, t.FamilyID, t.TokenHash,
		t.IssuedAt, t.ExpiresAt, t.UserAgent, t.SourceIP)
	return translate(err)
}
func (r *sessionRepository) FindByHash(ctx context.Context, hash []byte) (*refreshtoken.RefreshToken, error) {
	// Account-before-session locking serializes login, refresh, logout and disable.
	var accountID string
	if err := r.tx.QueryRowContext(ctx, `SELECT account_id FROM user_qr.refresh_tokens WHERE token_hash=$1`, hash).Scan(&accountID); err != nil { return nil, translate(err) }
	if _, err := (&accountRepository{r.tx}).LockByID(ctx, accountID); err != nil { return nil, err }
	t := &refreshtoken.RefreshToken{}
	err := r.tx.QueryRowContext(ctx, `SELECT token_id,account_id,family_id,token_hash,issued_at,expires_at,
 replaced_by,revoked_at,revoke_reason,user_agent,source_ip::text FROM user_qr.refresh_tokens WHERE token_hash=$1 FOR UPDATE`, hash).
		Scan(&t.TokenID, &t.AccountID, &t.FamilyID, &t.TokenHash, &t.IssuedAt, &t.ExpiresAt,
			&t.ReplacedBy, &t.RevokedAt, &t.RevokeReason, &t.UserAgent, &t.SourceIP)
	return t, translate(err)
}
func (r *sessionRepository) MarkRotated(ctx context.Context, id, replacement string, at time.Time) error {
	_, err := r.tx.ExecContext(ctx, `UPDATE user_qr.refresh_tokens SET replaced_by=$2,revoked_at=$3,
 revoke_reason='ROTATED' WHERE token_id=$1 AND revoked_at IS NULL`, id, replacement, at)
	return translate(err)
}
func (r *sessionRepository) RevokeFamily(ctx context.Context, familyID string, reason refreshtoken.RevokeReason, at time.Time) error {
	// Keep ROTATED rows and their replaced_by evidence intact to satisfy the CHECK.
	_, err := r.tx.ExecContext(ctx, `UPDATE user_qr.refresh_tokens SET revoked_at=$3,revoke_reason=$2 WHERE family_id=$1 AND revoked_at IS NULL`, familyID, reason, at)
	return translate(err)
}
func (r *sessionRepository) RevokeByAccountID(ctx context.Context, accountID string, reason refreshtoken.RevokeReason, at time.Time) error {
	_, err := r.tx.ExecContext(ctx, `UPDATE user_qr.refresh_tokens SET revoked_at=$3,revoke_reason=$2 WHERE account_id=$1 AND revoked_at IS NULL`, accountID, reason, at)
	return translate(err)
}
