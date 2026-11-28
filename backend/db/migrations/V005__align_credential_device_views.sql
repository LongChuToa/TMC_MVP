-- Forward-only upgrade. Existing public view columns and grants are preserved.
-- Both access decisions and Edge snapshots share this credential/device policy.
-- No employee-status filter here: ON_LEAVE retains its key for later re-entry.
CREATE VIEW user_qr.v_usable_qr_credentials AS
SELECT c.credential_id,
       c.key_id,
       c.employee_id,
       c.device_id,
       c.algorithm,
       c.public_key,
       c.token_ttl_seconds,
       c.not_after
FROM user_qr.qr_credentials c
JOIN user_qr.devices d
  ON d.device_id = c.device_id AND d.employee_id = c.employee_id
WHERE c.status = 'ACTIVE'
  AND c.not_after > now()
  AND d.status = 'ACTIVE';

CREATE OR REPLACE VIEW user_qr.v_access_status AS
SELECT e.employee_id,
       e.employee_code,
       f.code AS factory_code,
       e.status AS employee_status,
       c.key_id AS active_key_id,
       c.not_after AS key_not_after,
       (e.status = 'ACTIVE' AND c.credential_id IS NOT NULL) AS may_enter
FROM user_qr.employees e
JOIN user_qr.factories f ON f.factory_id = e.factory_id
LEFT JOIN user_qr.v_usable_qr_credentials c ON c.employee_id = e.employee_id;

CREATE OR REPLACE VIEW user_qr.v_edge_qr_verification AS
SELECT c.key_id,
       c.algorithm,
       c.public_key,
       c.token_ttl_seconds,
       c.not_after,
       e.employee_id,
       e.employee_code,
       e.status AS employee_status,
       e.version AS employee_version,
       e.shift_code,
       f.code AS factory_code
FROM user_qr.v_usable_qr_credentials c
JOIN user_qr.employees e ON e.employee_id = c.employee_id
JOIN user_qr.factories f ON f.factory_id = e.factory_id;

-- The helper is owned by M1; external consumers keep their existing view grants.
GRANT SELECT ON user_qr.v_usable_qr_credentials TO tmc_user_qr_app;
