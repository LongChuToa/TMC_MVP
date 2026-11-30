-- =============================================================================
-- verify.sql — run AFTER migrations V001..V004 and seed/sample_data.sql.
-- Run WITHOUT stop-on-error: Part B statements are SUPPOSED to fail.
--   psql:        psql "$DB_URL" -f tests/verify.sql            (default continues)
-- Every statement states its expected result in the comment above it.
-- =============================================================================

\echo '===== PART A — positive checks ====='

-- A1 Row counts. Expected:
-- factories 2 | employees 10 | user_accounts 10 | roles 6 | permissions 15 | role_permissions 24
-- account_roles 16 | devices 7 | qr_credentials 8 | emergency_tokens 4 | audit_log 8 | outbox_events 5
-- refresh_tokens 3 | idempotency_keys 1
SELECT 'factories' AS t, count(*) FROM user_qr.factories
UNION ALL SELECT 'employees',        count(*) FROM user_qr.employees
UNION ALL SELECT 'user_accounts',    count(*) FROM user_qr.user_accounts
UNION ALL SELECT 'roles',            count(*) FROM user_qr.roles
UNION ALL SELECT 'permissions',      count(*) FROM user_qr.permissions
UNION ALL SELECT 'role_permissions', count(*) FROM user_qr.role_permissions
UNION ALL SELECT 'account_roles',    count(*) FROM user_qr.account_roles
UNION ALL SELECT 'devices',          count(*) FROM user_qr.devices
UNION ALL SELECT 'qr_credentials',   count(*) FROM user_qr.qr_credentials
UNION ALL SELECT 'emergency_tokens', count(*) FROM user_qr.emergency_tokens
UNION ALL SELECT 'audit_log',        count(*) FROM user_qr.audit_log
UNION ALL SELECT 'outbox_events',    count(*) FROM user_qr.outbox_events
UNION ALL SELECT 'refresh_tokens',   count(*) FROM user_qr.refresh_tokens
UNION ALL SELECT 'idempotency_keys', count(*) FROM user_qr.idempotency_keys;

-- A2 Edge snapshot. Expected: BD = TMC-BD-0050, TMC-BD-0412, TMC-BD-0413 (3 rows)
--                             LA = TMC-LA-0001 (key k-LA0001-02, TTL 30), TMC-LA-0002 (2 rows)
--    Every row has a shift_code; there is no fingerprint column.
SELECT factory_code, employee_code, key_id, token_ttl_seconds, shift_code, employee_status, octet_length(public_key) AS pk_bytes
FROM user_qr.v_edge_qr_verification
ORDER BY factory_code, employee_code;

-- A3 Gate decision. Expected may_enter: 0412 true, LA-0001 true, LA-0002 false (ON_LEAVE),
--    LA-0003 false (SUSPENDED), BD-0099 false (TERMINATED), BD-0001 false (no phone registered)
SELECT employee_code, employee_status, active_key_id, may_enter
FROM user_qr.v_access_status
ORDER BY employee_code;

-- A4 Offline tokens pushed to the BD Edge. Expected: 2 rows, both TMC-BD-0412
SELECT factory_code, employee_code, encode(token_hash, 'hex') AS token_hash_hex, valid_until
FROM user_qr.v_edge_emergency_tokens
ORDER BY token_hash;

-- A5 RBAC checks. Expected: t, f, t, f, f
SELECT
  -- guard (scope BD) checks a BD employee          -> true
  EXISTS (SELECT 1 FROM user_qr.v_account_effective_permissions
          WHERE account_id = 'a0000000-0000-4000-8000-000000000005' AND permission_code = 'employee:access_status'
            AND (scope_factory_id IS NULL OR scope_factory_id = 'f0000000-0000-4000-8000-000000000001')) AS guard_bd,
  -- same guard checks an LA employee               -> false (out of scope)
  EXISTS (SELECT 1 FROM user_qr.v_account_effective_permissions
          WHERE account_id = 'a0000000-0000-4000-8000-000000000005' AND permission_code = 'employee:access_status'
            AND (scope_factory_id IS NULL OR scope_factory_id = 'f0000000-0000-4000-8000-000000000002')) AS guard_la,
  -- HR reads PII in LA (global grant)              -> true
  EXISTS (SELECT 1 FROM user_qr.v_account_effective_permissions
          WHERE account_id = 'a0000000-0000-4000-8000-000000000002' AND permission_code = 'employee:read_pii'
            AND (scope_factory_id IS NULL OR scope_factory_id = 'f0000000-0000-4000-8000-000000000002')) AS hr_pii,
  -- worker 0412 whose guard role was revoked       -> false
  EXISTS (SELECT 1 FROM user_qr.v_account_effective_permissions
          WHERE account_id = 'a0000000-0000-4000-8000-000000000006' AND permission_code = 'employee:access_status') AS ex_guard,
  -- terminated employee (account DISABLED)         -> false
  EXISTS (SELECT 1 FROM user_qr.v_account_effective_permissions
          WHERE account_id = 'a0000000-0000-4000-8000-000000000010') AS terminated_any;

-- A6 Key rotation chain. Expected: k-LA0001-02 (ACTIVE) replaces k-LA0001-01 (ROTATED)
SELECT n.key_id AS new_key, n.status AS new_status, o.key_id AS old_key, o.status AS old_status
FROM user_qr.qr_credentials n
JOIN user_qr.qr_credentials o ON o.credential_id = n.replaces_credential_id;

-- A7 Pending outbox (store-and-forward demo). Expected: 1 row EmergencyTokensIssued, attempts 3
SELECT event_type, factory_id, publish_attempts FROM user_qr.outbox_events WHERE published_at IS NULL;

-- A8 Edge feed for LA after cursor 2. Expected: feed_seq 3 EmployeeStatusChanged, 4 QrCredentialRevoked
SELECT feed_seq, event_type, factory_code
FROM user_qr.v_edge_events
WHERE feed_seq > 2 AND (factory_code = 'LA' OR factory_code IS NULL)
ORDER BY feed_seq;

-- A9 Refresh token families. Expected: family ...0001 -> 2 tokens, 1 live; family ...0003 -> 1 token, 0 live (REUSE_DETECTED)
SELECT family_id, count(*) AS tokens, count(*) FILTER (WHERE revoked_at IS NULL) AS live
FROM user_qr.refresh_tokens
GROUP BY family_id
ORDER BY family_id;


\echo '===== PART B — integrity checks: EVERY statement below MUST FAIL ====='

-- B1 Second ACTIVE key for the same employee      -> unique violation uq_qr_credentials_one_active
INSERT INTO user_qr.qr_credentials (key_id, employee_id, device_id, public_key, not_after)
VALUES ('k-TEST-B1xx', 'e0000000-0000-4000-8000-000000000006', 'd0000000-0000-4000-8000-000000000006',
        decode(repeat('0b100001', 8), 'hex'), now() + INTERVAL '30 days');

-- B2 Same phone activated for a second employee   -> unique violation uq_devices_active_fingerprint
INSERT INTO user_qr.devices (employee_id, fingerprint_hash, platform)
VALUES ('e0000000-0000-4000-8000-000000000001', decode(repeat('f06a0001', 8), 'hex'), 'WEB_PWA');

-- B3 Key bound to somebody else's phone           -> FK violation fk_qr_credentials_device
INSERT INTO user_qr.qr_credentials (key_id, employee_id, device_id, public_key, not_after)
VALUES ('k-TEST-B3xx', 'e0000000-0000-4000-8000-000000000001', 'd0000000-0000-4000-8000-000000000006',
        decode(repeat('0b300001', 8), 'hex'), now() + INTERVAL '30 days');

-- B4 Malformed employee code                      -> check violation ck_employees_code
INSERT INTO user_qr.employees (employee_code, factory_id, full_name, hired_on)
VALUES ('BD-12', 'f0000000-0000-4000-8000-000000000001', 'Test B4', '2026-01-01');

-- B5 TERMINATED without terminated_on             -> check violation ck_employees_terminated
UPDATE user_qr.employees SET status = 'TERMINATED' WHERE employee_code = 'TMC-BD-0412';

-- B6 Ed25519 key that is not 32 bytes             -> check violation ck_qr_credentials_ed25519
INSERT INTO user_qr.qr_credentials (key_id, employee_id, device_id, public_key, not_after, status, revoked_at)
VALUES ('k-TEST-B6xx', 'e0000000-0000-4000-8000-000000000006', 'd0000000-0000-4000-8000-000000000006',
        decode(repeat('0b600001', 4), 'hex'), now() + INTERVAL '30 days', 'REVOKED', now());

-- B7 QR refresh period outside 30–60 s (ADR 04)   -> check violation ck_qr_credentials_ttl
INSERT INTO user_qr.qr_credentials (key_id, employee_id, device_id, public_key, not_after, token_ttl_seconds, status, revoked_at)
VALUES ('k-TEST-B7xx', 'e0000000-0000-4000-8000-000000000006', 'd0000000-0000-4000-8000-000000000006',
        decode(repeat('0b700001', 8), 'hex'), now() + INTERVAL '30 days', 120, 'REVOKED', now());

-- B8 Emergency token valid for 5 days (> 72 h)    -> check violation ck_emergency_tokens_window
INSERT INTO user_qr.emergency_tokens (credential_id, employee_id, token_hash, valid_from, valid_until)
VALUES ('c0000000-0000-4000-8000-000000000006', 'e0000000-0000-4000-8000-000000000006',
        decode(repeat('0b800001', 8), 'hex'), now(), now() + INTERVAL '5 days');

-- B9 Duplicate e-mail differing only in case      -> unique violation uq_employees_work_email
INSERT INTO user_qr.employees (employee_code, factory_id, full_name, work_email, hired_on)
VALUES ('TMC-BD-9001', 'f0000000-0000-4000-8000-000000000001', 'Test B9', 'AN.NGUYEN@tmc.vn', '2026-01-01');

-- B10 Granting a role the account already holds   -> unique violation uq_account_roles_active
INSERT INTO user_qr.account_roles (account_id, role_id)
SELECT 'a0000000-0000-4000-8000-000000000002', role_id FROM user_qr.roles WHERE code = 'HR_STAFF';

-- B11 ROTATED without rotated_at                  -> check violation ck_qr_credentials_rotated
UPDATE user_qr.qr_credentials SET status = 'ROTATED' WHERE key_id = 'k-BD0412-01';

-- B12 Plain-text password                         -> check violation ck_user_accounts_hash
UPDATE user_qr.user_accounts SET password_hash = 'P@ssw0rd' WHERE username = 'tmc-bd-0412';

-- B13 Refresh token valid for 30 days (> 7 days)  -> check violation ck_refresh_tokens_ttl
INSERT INTO user_qr.refresh_tokens (account_id, family_id, token_hash, expires_at)
VALUES ('a0000000-0000-4000-8000-000000000006', gen_random_uuid(), decode(repeat('0b130001', 8), 'hex'), now() + INTERVAL '30 days');

-- B14 Token marked ROTATED with no successor      -> check violation ck_refresh_tokens_rotated
UPDATE user_qr.refresh_tokens SET revoked_at = now(), revoke_reason = 'ROTATED'
WHERE token_id = '70000000-0000-4000-8000-000000000002';

-- B15 Event published without a feed position     -> check violation ck_outbox_events_feed
UPDATE user_qr.outbox_events SET published_at = now() WHERE published_at IS NULL;


\echo '===== PART C — least privilege: statements marked DENIED must fail ====='

SET ROLE tmc_user_qr_app;
-- C1 allowed: M1 service reads its own table
SELECT count(*) AS c1_allowed FROM user_qr.employees;
-- C2 DENIED: audit log is append-only
UPDATE user_qr.audit_log SET reason = 'tampered';
-- C3 DENIED: no hard delete of employees
DELETE FROM user_qr.employees WHERE employee_code = 'TMC-BD-0099';
RESET ROLE;

SET ROLE tmc_module_reader;
-- C4 allowed: other modules use the no-PII view
SELECT count(*) AS c4_allowed FROM user_qr.v_employee_basic;
-- C5 DENIED: other modules cannot touch M1 tables (Data Ownership principle)
SELECT phone_number FROM user_qr.employees LIMIT 1;
RESET ROLE;

SET ROLE tmc_edge_sync;
-- C6 allowed: Edge snapshot view
SELECT count(*) AS c6_allowed FROM user_qr.v_edge_qr_verification;
-- C7 DENIED: Edge sync cannot read PII
SELECT full_name FROM user_qr.employees LIMIT 1;
-- C8 allowed: Edge event feed view
SELECT count(*) AS c8_allowed FROM user_qr.v_edge_events;
-- C9 DENIED: Edge sync cannot read the raw outbox (unpublished rows, all factories)
SELECT count(*) FROM user_qr.outbox_events;
RESET ROLE;

SET ROLE tmc_audit_reader;
-- C10 allowed: M4 reads the audit trail
SELECT count(*) AS c10_allowed FROM user_qr.audit_log;
-- C11 DENIED: M4 cannot read employee PII
SELECT national_id_ciphertext FROM user_qr.employees LIMIT 1;
RESET ROLE;

\echo '===== done: Part A matches comments, every B and DENIED statement failed ====='
