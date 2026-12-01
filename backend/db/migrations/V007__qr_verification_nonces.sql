-- M1 verification decisions share one durable nonce namespace per database.
-- Retain claims for 120 seconds after acceptance, independently of QR expiry.
CREATE TABLE user_qr.qr_nonce_claims (
    key_id VARCHAR(32) NOT NULL REFERENCES user_qr.qr_credentials(key_id),
    nonce BYTEA NOT NULL CHECK (octet_length(nonce) = 16),
    employee_id UUID NOT NULL REFERENCES user_qr.employees(employee_id),
    factory_id UUID NOT NULL REFERENCES user_qr.factories(factory_id),
    gate_id VARCHAR(64) NOT NULL CHECK (gate_id ~ '^[A-Za-z0-9_-]{1,64}$'),
    verification_id UUID NOT NULL UNIQUE,
    request_id UUID NOT NULL,
    claimed_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (key_id, nonce),
    CHECK (expires_at = claimed_at + INTERVAL '120 seconds')
);
CREATE INDEX ix_qr_nonce_claims_expiry ON user_qr.qr_nonce_claims(expires_at);
GRANT SELECT, INSERT, DELETE ON user_qr.qr_nonce_claims TO tmc_user_qr_app;
