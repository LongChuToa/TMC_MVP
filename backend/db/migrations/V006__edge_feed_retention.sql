-- Durable retention watermark: sequence gaps are not evidence of lost events.
CREATE TABLE user_qr.edge_feed_state (
    singleton BOOLEAN PRIMARY KEY DEFAULT true CHECK (singleton),
    pruned_through BIGINT NOT NULL DEFAULT 0 CHECK (pruned_through >= 0)
);
INSERT INTO user_qr.edge_feed_state(singleton) VALUES (true);
GRANT SELECT, UPDATE ON user_qr.edge_feed_state TO tmc_user_qr_app;

-- Natural idempotency for internal reports: internal clients have no account_id
-- and therefore cannot use the account-scoped idempotency_keys table.
CREATE TABLE user_qr.edge_token_usage_reports (
    factory_id UUID NOT NULL REFERENCES user_qr.factories(factory_id),
    token_hash BYTEA NOT NULL REFERENCES user_qr.emergency_tokens(token_hash),
    used_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (factory_id, token_hash, used_at)
);
GRANT SELECT, INSERT ON user_qr.edge_token_usage_reports TO tmc_user_qr_app;
