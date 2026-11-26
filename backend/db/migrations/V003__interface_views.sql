-- =============================================================================
-- V003 — Interface views (Interface Segregation at the data layer)
-- Each consumer gets a narrow, read-only projection instead of table access:
--   v_employee_basic             -> other modules M2..M5 (no PII)
--   v_access_status              -> M2 Gate / security guard lookups
--   v_edge_qr_verification       -> Edge Sync (per-factory snapshot, no PII)
--   v_edge_emergency_tokens      -> Edge Sync (offline tokens, hashes only)
--   v_edge_events                -> Edge Sync (event feed, paged by feed_seq)
--   v_account_effective_permissions -> authorization middleware (RBAC check)
-- Changing a table never breaks a consumer as long as the view keeps its shape.
-- =============================================================================

CREATE VIEW user_qr.v_employee_basic AS
SELECT e.employee_id,
       e.employee_code,
       e.full_name,
       f.code        AS factory_code,
       e.department,
       e.job_title,
       e.shift_code,
       e.status,
       e.version
FROM user_qr.employees e
JOIN user_qr.factories f ON f.factory_id = e.factory_id;

-- "May this person pass the gate?" — one row per employee.
CREATE VIEW user_qr.v_access_status AS
SELECT e.employee_id,
       e.employee_code,
       f.code                                   AS factory_code,
       e.status                                 AS employee_status,
       c.key_id                                 AS active_key_id,
       c.not_after                              AS key_not_after,
       (e.status = 'ACTIVE'
        AND c.credential_id IS NOT NULL
        AND c.not_after > now())                AS may_enter
FROM user_qr.employees e
JOIN user_qr.factories f      ON f.factory_id = e.factory_id
LEFT JOIN user_qr.qr_credentials c
       ON c.employee_id = e.employee_id AND c.status = 'ACTIVE';

-- Snapshot pulled by each Local Edge Server (filter: WHERE factory_code = $1).
-- Data minimisation: no name, e-mail, phone or national ID leaves the Cloud.
CREATE VIEW user_qr.v_edge_qr_verification AS
SELECT c.key_id,
       c.algorithm,
       c.public_key,
       c.token_ttl_seconds,
       c.not_after,
       e.employee_id,
       e.employee_code,
       e.status       AS employee_status,
       e.version      AS employee_version,
       e.shift_code,
       f.code         AS factory_code
FROM user_qr.qr_credentials c
JOIN user_qr.employees e ON e.employee_id = c.employee_id
JOIN user_qr.factories f ON f.factory_id  = e.factory_id
JOIN user_qr.devices   d ON d.device_id   = c.device_id
WHERE c.status = 'ACTIVE'
  AND d.status = 'ACTIVE';

CREATE VIEW user_qr.v_edge_emergency_tokens AS
SELECT t.token_hash,
       t.employee_id,
       e.employee_code,
       f.code AS factory_code,
       t.valid_from,
       t.valid_until
FROM user_qr.emergency_tokens t
JOIN user_qr.employees e ON e.employee_id = t.employee_id
JOIN user_qr.factories f ON f.factory_id  = e.factory_id
WHERE t.status = 'ISSUED'
  AND t.valid_until > now();

-- Effective permissions of every usable account (used for each API request).
-- scope_factory_id NULL means the grant applies to all factories.
CREATE VIEW user_qr.v_account_effective_permissions AS
SELECT a.account_id,
       a.employee_id,
       r.code        AS role_code,
       p.code        AS permission_code,
       ar.factory_id AS scope_factory_id
FROM user_qr.user_accounts    a
JOIN user_qr.employees        e  ON e.employee_id  = a.employee_id
JOIN user_qr.account_roles    ar ON ar.account_id  = a.account_id AND ar.revoked_at IS NULL
JOIN user_qr.roles            r  ON r.role_id      = ar.role_id
JOIN user_qr.role_permissions rp ON rp.role_id     = r.role_id
JOIN user_qr.permissions      p  ON p.permission_id = rp.permission_id
WHERE a.status = 'ACTIVE'
  AND e.status IN ('ACTIVE', 'ON_LEAVE');

-- Edge event feed. Only events the relay has appended (feed_seq set).
-- factory_code NULL = event for every factory.
CREATE VIEW user_qr.v_edge_events AS
SELECT o.feed_seq,
       o.event_id,
       o.event_type,
       o.occurred_at,
       o.payload,
       f.code AS factory_code
FROM user_qr.outbox_events o
LEFT JOIN user_qr.factories f ON f.factory_id = o.factory_id
WHERE o.feed_seq IS NOT NULL;
