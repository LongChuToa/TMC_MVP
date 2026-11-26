-- =============================================================================
-- V004 — Database roles and least-privilege grants
-- Run as an admin (the postgres superuser).
-- These are group roles (NOLOGIN). Login users are created per environment,
-- see README.md §6 — passwords never live in migration files.
--
--   tmc_user_qr_app   : the M1 service. DML on its own tables; audit_log is
--                       INSERT-only; no DELETE except on outbox cleanup.
--   tmc_module_reader : other modules of the monolith (M2..M5). Views only.
--   tmc_edge_sync     : Sync API that serves Edge snapshots. Edge views only.
--   tmc_audit_reader  : M4 Reporting & Audit. Reads audit_log (PII already masked).
-- =============================================================================

CREATE ROLE tmc_user_qr_app;
CREATE ROLE tmc_module_reader;
CREATE ROLE tmc_edge_sync;
CREATE ROLE tmc_audit_reader;

GRANT USAGE ON SCHEMA user_qr TO tmc_user_qr_app, tmc_module_reader, tmc_edge_sync, tmc_audit_reader;

-- M1 service: read + insert + update; no DELETE (soft-delete by status)
GRANT SELECT, INSERT, UPDATE ON ALL TABLES IN SCHEMA user_qr TO tmc_user_qr_app;

-- Audit trail is append-only, even for M1 itself
REVOKE UPDATE ON user_qr.audit_log FROM tmc_user_qr_app;

-- Reference data is changed by migrations only
REVOKE INSERT, UPDATE ON user_qr.factories, user_qr.roles, user_qr.permissions, user_qr.role_permissions
    FROM tmc_user_qr_app;

-- Housekeeping jobs delete expired rows: published outbox events (> 30 days),
-- expired refresh tokens and idempotency keys
GRANT DELETE ON user_qr.outbox_events, user_qr.refresh_tokens, user_qr.idempotency_keys TO tmc_user_qr_app;

-- The relay assigns feed_seq (UC-16)
GRANT USAGE ON SEQUENCE user_qr.outbox_feed_seq TO tmc_user_qr_app;

-- Other modules: the no-PII projections only
GRANT SELECT ON user_qr.v_employee_basic, user_qr.v_access_status TO tmc_module_reader;

-- Edge Sync API: per-factory snapshots + the event feed
GRANT SELECT ON user_qr.v_edge_qr_verification, user_qr.v_edge_emergency_tokens, user_qr.v_edge_events TO tmc_edge_sync;

-- M4 Reporting & Audit: the audit trail only
GRANT SELECT ON user_qr.audit_log TO tmc_audit_reader;
