-- =============================================================================
-- Sample data for demo / test environments. NEVER load into production.
--
-- UUID convention (readable on purpose):
--   e0000000-...-0000000000NN  employee NN       a0000000-...-0000000000NN  account of employee NN
--   d0000000-...-0000000000NN  device of emp NN  c0000000-...-0000000000NN  QR credential NN
--   b0000000-...-0000000000NN  emergency token
-- Byte values (public keys, hashes) are synthetic: decode(repeat('8 hex',8),'hex')
-- yields exactly 32 bytes. Password hashes are placeholders, not real Argon2id.
-- For usable User Management passwords and national-ID ciphertext, explicitly
-- invoke backend/cmd/seed-users after migrations; see backend/db/README.md.
-- That command uses real adapters and does not seed QR/device scenarios.
--
-- Scenario covered:
--   01 Admin, 02 HR, 03 Executive, 04 Supervisor (BD), 05 Guard (BD)
--   06 Normal worker with emergency tokens (one already used)
--   07 Worker whose key was ROTATED (c07 -> c08)
--   08 Worker ON_LEAVE, account LOCKED after 5 failed logins
--   09 Worker SUSPENDED: device + credential + token revoked
--   10 Worker TERMINATED: account DISABLED, everything revoked
-- =============================================================================

-- ---------------------------------------------------------------- employees --
INSERT INTO user_qr.employees
    (employee_id, employee_code, factory_id, full_name, work_email, phone_number,
     national_id_ciphertext, national_id_hash,
     department, job_title, shift_code, hr_external_id, status, hired_on, terminated_on, created_by, updated_by)
VALUES
    ('e0000000-0000-4000-8000-000000000001', 'TMC-BD-0001', 'f0000000-0000-4000-8000-000000000001',
     'Nguyễn Văn An',  'an.nguyen@tmc.vn',   '0901000001', NULL, NULL,
     'IT', 'System Administrator', 'OFFICE', 'HR-000001', 'ACTIVE', '2019-03-01', NULL, NULL, NULL),

    ('e0000000-0000-4000-8000-000000000002', 'TMC-BD-0002', 'f0000000-0000-4000-8000-000000000001',
     'Trần Thị Bình',  'binh.tran@tmc.vn',   '0901000002',
     decode('a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f6071829', 'hex'), decode(repeat('5eed0002', 8), 'hex'),
     'Human Resources', 'HR Specialist', 'OFFICE', 'HR-000002', 'ACTIVE', '2020-06-15', NULL,
     'a0000000-0000-4000-8000-000000000001', 'a0000000-0000-4000-8000-000000000001'),

    ('e0000000-0000-4000-8000-000000000003', 'TMC-BD-0003', 'f0000000-0000-4000-8000-000000000001',
     'Ngô Thị Kim',    'kim.ngo@tmc.vn',     '0901000003', NULL, NULL,
     'Board', 'Deputy Director', 'OFFICE', 'HR-000003', 'ACTIVE', '2015-01-05', NULL,
     'a0000000-0000-4000-8000-000000000002', 'a0000000-0000-4000-8000-000000000002'),

    ('e0000000-0000-4000-8000-000000000004', 'TMC-BD-0413', 'f0000000-0000-4000-8000-000000000001',
     'Phạm Thị Dung',  'dung.pham@tmc.vn',   '0901000413', NULL, NULL,
     'Production', 'Line Supervisor', 'SHIFT_A', 'HR-000413', 'ACTIVE', '2018-09-10', NULL,
     'a0000000-0000-4000-8000-000000000002', 'a0000000-0000-4000-8000-000000000002'),

    ('e0000000-0000-4000-8000-000000000005', 'TMC-BD-0050', 'f0000000-0000-4000-8000-000000000001',
     'Hoàng Văn Em',   NULL,                 '0901000050', NULL, NULL,
     'Security', 'Security Guard', 'SHIFT_B', 'HR-000050', 'ACTIVE', '2021-02-01', NULL,
     'a0000000-0000-4000-8000-000000000002', 'a0000000-0000-4000-8000-000000000002'),

    ('e0000000-0000-4000-8000-000000000006', 'TMC-BD-0412', 'f0000000-0000-4000-8000-000000000001',
     'Lê Văn Cường',   NULL,                 '0901000412',
     decode('0f1e2d3c4b5a69788796a5b4c3d2e1f00f1e2d3c4b5a697887', 'hex'), decode(repeat('5eed0006', 8), 'hex'),
     'Production', 'Machine Operator', 'SHIFT_A', 'HR-000412', 'ACTIVE', '2022-04-18', NULL,
     'a0000000-0000-4000-8000-000000000002', 'a0000000-0000-4000-8000-000000000002'),

    ('e0000000-0000-4000-8000-000000000007', 'TMC-LA-0001', 'f0000000-0000-4000-8000-000000000002',
     'Võ Thị Phương',  NULL,                 '0902000001', NULL, NULL,
     'Packaging', 'Packaging Operator', 'SHIFT_A', 'HR-100001', 'ACTIVE', '2023-01-09', NULL,
     'a0000000-0000-4000-8000-000000000002', 'a0000000-0000-4000-8000-000000000002'),

    ('e0000000-0000-4000-8000-000000000008', 'TMC-LA-0002', 'f0000000-0000-4000-8000-000000000002',
     'Đặng Văn Giang', NULL,                 '0902000002', NULL, NULL,
     'Warehouse', 'Forklift Driver', 'SHIFT_C', 'HR-100002', 'ON_LEAVE', '2021-11-22', NULL,
     'a0000000-0000-4000-8000-000000000002', 'a0000000-0000-4000-8000-000000000002'),

    ('e0000000-0000-4000-8000-000000000009', 'TMC-LA-0003', 'f0000000-0000-4000-8000-000000000002',
     'Bùi Thị Hà',     NULL,                 '0902000003', NULL, NULL,
     'Packaging', 'Quality Inspector', 'SHIFT_B', 'HR-100003', 'SUSPENDED', '2024-05-06', NULL,
     'a0000000-0000-4000-8000-000000000002', 'a0000000-0000-4000-8000-000000000002'),

    ('e0000000-0000-4000-8000-000000000010', 'TMC-BD-0099', 'f0000000-0000-4000-8000-000000000001',
     'Đỗ Văn Inh',     NULL,                 '0901000099', NULL, NULL,
     'Production', 'Machine Operator', 'SHIFT_B', 'HR-000099', 'TERMINATED', '2020-08-03', '2026-10-31',
     'a0000000-0000-4000-8000-000000000002', 'a0000000-0000-4000-8000-000000000002');

-- version > 1 for rows that were changed after creation
UPDATE user_qr.employees SET version = 2 WHERE employee_id IN
    ('e0000000-0000-4000-8000-000000000008', 'e0000000-0000-4000-8000-000000000009', 'e0000000-0000-4000-8000-000000000010');

-- ----------------------------------------------------------- user_accounts --
INSERT INTO user_qr.user_accounts
    (account_id, employee_id, username, password_hash, status, failed_login_count, locked_until, mfa_enabled, last_login_at)
VALUES
    ('a0000000-0000-4000-8000-000000000001', 'e0000000-0000-4000-8000-000000000001', 'an.nguyen',
     '$argon2id$v=19$m=65536,t=3,p=4$U0FNUExFU0FMVDAx$PLACEHOLDER_HASH_01', 'ACTIVE',   0, NULL, true,  now() - INTERVAL '2 hours'),
    ('a0000000-0000-4000-8000-000000000002', 'e0000000-0000-4000-8000-000000000002', 'binh.tran',
     '$argon2id$v=19$m=65536,t=3,p=4$U0FNUExFU0FMVDAy$PLACEHOLDER_HASH_02', 'ACTIVE',   0, NULL, true,  now() - INTERVAL '1 hour'),
    ('a0000000-0000-4000-8000-000000000003', 'e0000000-0000-4000-8000-000000000003', 'kim.ngo',
     '$argon2id$v=19$m=65536,t=3,p=4$U0FNUExFU0FMVDAz$PLACEHOLDER_HASH_03', 'ACTIVE',   0, NULL, true,  now() - INTERVAL '3 days'),
    ('a0000000-0000-4000-8000-000000000004', 'e0000000-0000-4000-8000-000000000004', 'tmc-bd-0413',
     '$argon2id$v=19$m=65536,t=3,p=4$U0FNUExFU0FMVDA0$PLACEHOLDER_HASH_04', 'ACTIVE',   0, NULL, false, now() - INTERVAL '8 hours'),
    ('a0000000-0000-4000-8000-000000000005', 'e0000000-0000-4000-8000-000000000005', 'tmc-bd-0050',
     '$argon2id$v=19$m=65536,t=3,p=4$U0FNUExFU0FMVDA1$PLACEHOLDER_HASH_05', 'ACTIVE',   0, NULL, false, now() - INTERVAL '5 hours'),
    ('a0000000-0000-4000-8000-000000000006', 'e0000000-0000-4000-8000-000000000006', 'tmc-bd-0412',
     '$argon2id$v=19$m=65536,t=3,p=4$U0FNUExFU0FMVDA2$PLACEHOLDER_HASH_06', 'ACTIVE',   1, NULL, false, now() - INTERVAL '1 day'),
    ('a0000000-0000-4000-8000-000000000007', 'e0000000-0000-4000-8000-000000000007', 'tmc-la-0001',
     '$argon2id$v=19$m=65536,t=3,p=4$U0FNUExFU0FMVDA3$PLACEHOLDER_HASH_07', 'ACTIVE',   0, NULL, false, now() - INTERVAL '10 days'),
    ('a0000000-0000-4000-8000-000000000008', 'e0000000-0000-4000-8000-000000000008', 'tmc-la-0002',
     '$argon2id$v=19$m=65536,t=3,p=4$U0FNUExFU0FMVDA4$PLACEHOLDER_HASH_08', 'LOCKED',   5, now() + INTERVAL '15 minutes', false, now() - INTERVAL '20 days'),
    ('a0000000-0000-4000-8000-000000000009', 'e0000000-0000-4000-8000-000000000009', 'tmc-la-0003',
     '$argon2id$v=19$m=65536,t=3,p=4$U0FNUExFU0FMVDA5$PLACEHOLDER_HASH_09', 'ACTIVE',   0, NULL, false, now() - INTERVAL '4 days'),
    ('a0000000-0000-4000-8000-000000000010', 'e0000000-0000-4000-8000-000000000010', 'tmc-bd-0099',
     '$argon2id$v=19$m=65536,t=3,p=4$U0FNUExFU0FMVDEw$PLACEHOLDER_HASH_10', 'DISABLED', 0, NULL, false, now() - INTERVAL '18 days');

-- ----------------------------------------------------------- account_roles --
-- Everybody is an EMPLOYEE (global scope)
INSERT INTO user_qr.account_roles (account_id, role_id, factory_id, granted_by)
SELECT a.account_id, r.role_id, NULL, 'a0000000-0000-4000-8000-000000000001'
FROM user_qr.user_accounts a
CROSS JOIN user_qr.roles r
WHERE r.code = 'EMPLOYEE';

-- Additional duties
INSERT INTO user_qr.account_roles (account_id, role_id, factory_id, granted_by)
SELECT m.account_id::UUID, r.role_id, m.factory_id::UUID, 'a0000000-0000-4000-8000-000000000001'
FROM (VALUES
    ('a0000000-0000-4000-8000-000000000001', 'SYS_ADMIN',      NULL),
    ('a0000000-0000-4000-8000-000000000002', 'HR_STAFF',       NULL),
    ('a0000000-0000-4000-8000-000000000003', 'EXECUTIVE',      NULL),
    ('a0000000-0000-4000-8000-000000000004', 'SUPERVISOR',     'f0000000-0000-4000-8000-000000000001'),
    ('a0000000-0000-4000-8000-000000000005', 'SECURITY_GUARD', 'f0000000-0000-4000-8000-000000000001')
) AS m (account_id, role_code, factory_id)
JOIN user_qr.roles r ON r.code = m.role_code;

-- A revoked grant, kept for history: employee 06 was a temporary guard last year
INSERT INTO user_qr.account_roles (account_id, role_id, factory_id, granted_by, granted_at, revoked_by, revoked_at)
SELECT 'a0000000-0000-4000-8000-000000000006', r.role_id, 'f0000000-0000-4000-8000-000000000001',
       'a0000000-0000-4000-8000-000000000001', now() - INTERVAL '400 days',
       'a0000000-0000-4000-8000-000000000001', now() - INTERVAL '300 days'
FROM user_qr.roles r WHERE r.code = 'SECURITY_GUARD';

-- ----------------------------------------------------------------- devices --
INSERT INTO user_qr.devices
    (device_id, employee_id, fingerprint_hash, platform, model, app_version, status, registered_at, last_seen_at, revoked_at, revoke_reason)
VALUES
    ('d0000000-0000-4000-8000-000000000004', 'e0000000-0000-4000-8000-000000000004', decode(repeat('f04a0001', 8), 'hex'),
     'WEB_PWA', 'Samsung Galaxy A54', '1.4.0', 'ACTIVE',  now() - INTERVAL '120 days', now() - INTERVAL '8 hours', NULL, NULL),
    ('d0000000-0000-4000-8000-000000000005', 'e0000000-0000-4000-8000-000000000005', NULL,  -- fingerprint is optional
     'WEB_PWA', 'Xiaomi Redmi Note 13', '1.4.0', 'ACTIVE', now() - INTERVAL '90 days', now() - INTERVAL '5 hours', NULL, NULL),
    ('d0000000-0000-4000-8000-000000000006', 'e0000000-0000-4000-8000-000000000006', decode(repeat('f06a0001', 8), 'hex'),
     'WEB_PWA', 'OPPO A78', '1.4.0', 'ACTIVE',             now() - INTERVAL '60 days', now() - INTERVAL '1 day', NULL, NULL),
    ('d0000000-0000-4000-8000-000000000007', 'e0000000-0000-4000-8000-000000000007', decode(repeat('f07a0001', 8), 'hex'),
     'WEB_PWA', 'iPhone 13', '1.4.0', 'ACTIVE',                now() - INTERVAL '200 days', now() - INTERVAL '10 days', NULL, NULL),
    ('d0000000-0000-4000-8000-000000000008', 'e0000000-0000-4000-8000-000000000008', decode(repeat('f08a0001', 8), 'hex'),
     'WEB_PWA', 'Vsmart Joy 4', '1.3.2', 'ACTIVE',         now() - INTERVAL '300 days', now() - INTERVAL '20 days', NULL, NULL),
    ('d0000000-0000-4000-8000-000000000009', 'e0000000-0000-4000-8000-000000000009', decode(repeat('f09a0001', 8), 'hex'),
     'WEB_PWA', 'Samsung Galaxy A15', '1.4.0', 'REVOKED',  now() - INTERVAL '150 days', now() - INTERVAL '4 days',
     now() - INTERVAL '3 days', 'Employee suspended'),
    ('d0000000-0000-4000-8000-000000000010', 'e0000000-0000-4000-8000-000000000010', decode(repeat('f10a0001', 8), 'hex'),
     'WEB_PWA', 'iPhone 11', '1.3.2', 'REVOKED',               now() - INTERVAL '500 days', now() - INTERVAL '18 days',
     now() - INTERVAL '17 days', 'Employee terminated');

-- ---------------------------------------------------------- qr_credentials --
-- c07 must exist (as ROTATED) before c08 replaces it.
INSERT INTO user_qr.qr_credentials
    (credential_id, key_id, employee_id, device_id, algorithm, public_key, token_ttl_seconds, status,
     issued_at, not_after, replaces_credential_id, rotated_at, revoked_at, revoke_reason)
VALUES
    ('c0000000-0000-4000-8000-000000000004', 'k-BD0413-01', 'e0000000-0000-4000-8000-000000000004', 'd0000000-0000-4000-8000-000000000004',
     'ED25519', decode(repeat('9b04c0de', 8), 'hex'), 30, 'ACTIVE',
     now() - INTERVAL '120 days', now() + INTERVAL '60 days', NULL, NULL, NULL, NULL),
    ('c0000000-0000-4000-8000-000000000005', 'k-BD0050-01', 'e0000000-0000-4000-8000-000000000005', 'd0000000-0000-4000-8000-000000000005',
     'ED25519', decode(repeat('9b05c0de', 8), 'hex'), 30, 'ACTIVE',
     now() - INTERVAL '90 days',  now() + INTERVAL '90 days', NULL, NULL, NULL, NULL),
    ('c0000000-0000-4000-8000-000000000006', 'k-BD0412-01', 'e0000000-0000-4000-8000-000000000006', 'd0000000-0000-4000-8000-000000000006',
     'ED25519', decode(repeat('9b06c0de', 8), 'hex'), 30, 'ACTIVE',
     now() - INTERVAL '60 days',  now() + INTERVAL '120 days', NULL, NULL, NULL, NULL),
    ('c0000000-0000-4000-8000-000000000007', 'k-LA0001-01', 'e0000000-0000-4000-8000-000000000007', 'd0000000-0000-4000-8000-000000000007',
     'ED25519', decode(repeat('9b07c0de', 8), 'hex'), 30, 'ROTATED',
     now() - INTERVAL '200 days', now() - INTERVAL '20 days', NULL, now() - INTERVAL '10 days', NULL, NULL),
    ('c0000000-0000-4000-8000-000000000008', 'k-LA0001-02', 'e0000000-0000-4000-8000-000000000007', 'd0000000-0000-4000-8000-000000000007',
     'ED25519', decode(repeat('9b08c0de', 8), 'hex'), 30, 'ACTIVE',
     now() - INTERVAL '10 days',  now() + INTERVAL '170 days', 'c0000000-0000-4000-8000-000000000007', NULL, NULL, NULL),
    ('c0000000-0000-4000-8000-000000000009', 'k-LA0002-01', 'e0000000-0000-4000-8000-000000000008', 'd0000000-0000-4000-8000-000000000008',
     'ED25519', decode(repeat('9b09c0de', 8), 'hex'), 30, 'ACTIVE',
     now() - INTERVAL '100 days', now() + INTERVAL '80 days', NULL, NULL, NULL, NULL),
    ('c0000000-0000-4000-8000-000000000010', 'k-LA0003-01', 'e0000000-0000-4000-8000-000000000009', 'd0000000-0000-4000-8000-000000000009',
     'ED25519', decode(repeat('9b10c0de', 8), 'hex'), 30, 'REVOKED',
     now() - INTERVAL '150 days', now() + INTERVAL '30 days', NULL, NULL, now() - INTERVAL '3 days', 'Employee suspended'),
    ('c0000000-0000-4000-8000-000000000011', 'k-BD0099-01', 'e0000000-0000-4000-8000-000000000010', 'd0000000-0000-4000-8000-000000000010',
     'ED25519', decode(repeat('9b11c0de', 8), 'hex'), 30, 'REVOKED',
     now() - INTERVAL '170 days', now() + INTERVAL '10 days', NULL, NULL, now() - INTERVAL '17 days', 'Employee terminated');

-- -------------------------------------------------------- emergency_tokens --
INSERT INTO user_qr.emergency_tokens
    (token_id, credential_id, employee_id, token_hash, status, valid_from, valid_until, used_at, used_at_factory_id, revoked_at)
VALUES
    ('b0000000-0000-4000-8000-000000000001', 'c0000000-0000-4000-8000-000000000006', 'e0000000-0000-4000-8000-000000000006',
     decode(repeat('e7b01aaa', 8), 'hex'), 'USED',    now() - INTERVAL '1 day', now() + INTERVAL '1 day',
     now() - INTERVAL '20 hours', 'f0000000-0000-4000-8000-000000000001', NULL),
    ('b0000000-0000-4000-8000-000000000002', 'c0000000-0000-4000-8000-000000000006', 'e0000000-0000-4000-8000-000000000006',
     decode(repeat('e7b02aaa', 8), 'hex'), 'ISSUED',  now(), now() + INTERVAL '48 hours', NULL, NULL, NULL),
    ('b0000000-0000-4000-8000-000000000003', 'c0000000-0000-4000-8000-000000000006', 'e0000000-0000-4000-8000-000000000006',
     decode(repeat('e7b03aaa', 8), 'hex'), 'ISSUED',  now(), now() + INTERVAL '48 hours', NULL, NULL, NULL),
    ('b0000000-0000-4000-8000-000000000004', 'c0000000-0000-4000-8000-000000000010', 'e0000000-0000-4000-8000-000000000009',
     decode(repeat('e7b04aaa', 8), 'hex'), 'REVOKED', now() - INTERVAL '4 days', now() - INTERVAL '2 days',
     NULL, NULL, now() - INTERVAL '3 days');

-- --------------------------------------------------------------- audit_log --
INSERT INTO user_qr.audit_log
    (occurred_at, actor_account_id, actor_role, action, entity_type, entity_id, factory_id, request_id, source_ip, changes, reason)
VALUES
    (now() - INTERVAL '60 days', 'a0000000-0000-4000-8000-000000000002', 'HR_STAFF', 'EMPLOYEE.CREATE', 'EMPLOYEE',
     'e0000000-0000-4000-8000-000000000006', 'f0000000-0000-4000-8000-000000000001',
     '11111111-0000-4000-8000-000000000001', '10.10.1.25',
     '{"employee_code": {"from": null, "to": "TMC-BD-0412"}, "national_id": {"from": null, "to": "***masked***"}}', NULL),

    (now() - INTERVAL '60 days', 'a0000000-0000-4000-8000-000000000006', 'EMPLOYEE', 'DEVICE.REGISTER', 'DEVICE',
     'd0000000-0000-4000-8000-000000000006', 'f0000000-0000-4000-8000-000000000001',
     '11111111-0000-4000-8000-000000000002', '172.16.4.9',
     '{"platform": {"from": null, "to": "WEB_PWA"}, "key_id": {"from": null, "to": "k-BD0412-01"}}', NULL),

    (now() - INTERVAL '10 days', 'a0000000-0000-4000-8000-000000000007', 'EMPLOYEE', 'QR_CREDENTIAL.ROTATE', 'QR_CREDENTIAL',
     'c0000000-0000-4000-8000-000000000007', 'f0000000-0000-4000-8000-000000000002',
     '11111111-0000-4000-8000-000000000003', '172.16.9.40',
     '{"status": {"from": "ACTIVE", "to": "ROTATED"}, "replaced_by": {"from": null, "to": "k-LA0001-02"}}', 'Scheduled key expiry'),

    (now() - INTERVAL '3 days',  'a0000000-0000-4000-8000-000000000002', 'HR_STAFF', 'EMPLOYEE.STATUS_CHANGE', 'EMPLOYEE',
     'e0000000-0000-4000-8000-000000000009', 'f0000000-0000-4000-8000-000000000002',
     '11111111-0000-4000-8000-000000000004', '10.10.1.25',
     '{"status": {"from": "ACTIVE", "to": "SUSPENDED"}}', 'Disciplinary review #DR-2026-118'),

    (now() - INTERVAL '3 days',  'a0000000-0000-4000-8000-000000000002', 'HR_STAFF', 'QR_CREDENTIAL.REVOKE', 'QR_CREDENTIAL',
     'c0000000-0000-4000-8000-000000000010', 'f0000000-0000-4000-8000-000000000002',
     '11111111-0000-4000-8000-000000000004', '10.10.1.25',
     '{"status": {"from": "ACTIVE", "to": "REVOKED"}}', 'Cascade from employee suspension'),

    (now() - INTERVAL '17 days', 'a0000000-0000-4000-8000-000000000002', 'HR_STAFF', 'EMPLOYEE.STATUS_CHANGE', 'EMPLOYEE',
     'e0000000-0000-4000-8000-000000000010', 'f0000000-0000-4000-8000-000000000001',
     '11111111-0000-4000-8000-000000000005', '10.10.1.25',
     '{"status": {"from": "ACTIVE", "to": "TERMINATED"}, "terminated_on": {"from": null, "to": "2026-10-31"}}', 'Resignation'),

    (now() - INTERVAL '20 minutes', NULL, NULL, 'ACCOUNT.LOCK', 'ACCOUNT',
     'a0000000-0000-4000-8000-000000000008', 'f0000000-0000-4000-8000-000000000002',
     NULL, '113.161.20.7',
     '{"status": {"from": "ACTIVE", "to": "LOCKED"}, "failed_login_count": {"from": 4, "to": 5}}', 'Too many failed logins'),

    (now() - INTERVAL '300 days', 'a0000000-0000-4000-8000-000000000001', 'SYS_ADMIN', 'ROLE.REVOKE', 'ACCOUNT',
     'a0000000-0000-4000-8000-000000000006', 'f0000000-0000-4000-8000-000000000001',
     '11111111-0000-4000-8000-000000000006', '10.10.1.10',
     '{"role": {"from": "SECURITY_GUARD", "to": null}}', 'Temporary assignment ended');

-- ----------------------------------------------------------- outbox_events --
-- Published rows are listed oldest first so feed_seq follows time, as the
-- relay (UC-16) would number them. The last row is still pending.
INSERT INTO user_qr.outbox_events
    (aggregate_type, aggregate_id, event_type, factory_id, payload, occurred_at, published_at, feed_seq, publish_attempts)
VALUES
    ('EMPLOYEE', 'e0000000-0000-4000-8000-000000000010', 'EmployeeStatusChanged', 'f0000000-0000-4000-8000-000000000001',
     '{"employee_id": "e0000000-0000-4000-8000-000000000010", "employee_code": "TMC-BD-0099", "status": "TERMINATED", "version": 2}',
     now() - INTERVAL '17 days', now() - INTERVAL '17 days' + INTERVAL '3 seconds', nextval('user_qr.outbox_feed_seq'), 1),

    ('QR_CREDENTIAL', 'c0000000-0000-4000-8000-000000000008', 'QrCredentialRotated', 'f0000000-0000-4000-8000-000000000002',
     '{"old_key_id": "k-LA0001-01", "new_key_id": "k-LA0001-02", "employee_id": "e0000000-0000-4000-8000-000000000007", "algorithm": "ED25519", "public_key_b64": "mwjA3psIwN6bCMDemwjA3psIwN6bCMDemwjA3psIwN4=", "token_ttl_seconds": 30}',
     now() - INTERVAL '10 days', now() - INTERVAL '10 days' + INTERVAL '1 second', nextval('user_qr.outbox_feed_seq'), 1),

    ('EMPLOYEE', 'e0000000-0000-4000-8000-000000000009', 'EmployeeStatusChanged', 'f0000000-0000-4000-8000-000000000002',
     '{"employee_id": "e0000000-0000-4000-8000-000000000009", "employee_code": "TMC-LA-0003", "status": "SUSPENDED", "version": 2}',
     now() - INTERVAL '3 days', now() - INTERVAL '3 days' + INTERVAL '2 seconds', nextval('user_qr.outbox_feed_seq'), 1),

    ('QR_CREDENTIAL', 'c0000000-0000-4000-8000-000000000010', 'QrCredentialRevoked', 'f0000000-0000-4000-8000-000000000002',
     '{"key_id": "k-LA0003-01", "employee_id": "e0000000-0000-4000-8000-000000000009", "status": "REVOKED"}',
     now() - INTERVAL '3 days', now() - INTERVAL '3 days' + INTERVAL '2 seconds', nextval('user_qr.outbox_feed_seq'), 1),

    -- Not yet published: the relay has not appended it to the feed yet
    ('EMERGENCY_TOKEN', 'b0000000-0000-4000-8000-000000000002', 'EmergencyTokensIssued', 'f0000000-0000-4000-8000-000000000001',
     jsonb_build_object(
         'employee_id',      'e0000000-0000-4000-8000-000000000006',
         'token_hashes_hex', jsonb_build_array(repeat('e7b02aaa', 8), repeat('e7b03aaa', 8)),
         'valid_until',      (now() + INTERVAL '48 hours')::TEXT),
     now() - INTERVAL '5 minutes', NULL, NULL, 3);

-- ---------------------------------------------------------- refresh_tokens --
-- Worker 0412: logged in 2 days ago (r01), refreshed once (r01 -> r02); r02 is live.
-- HR 0002: family r03 was revoked because an old token was presented again.
INSERT INTO user_qr.refresh_tokens
    (token_id, account_id, family_id, token_hash, issued_at, expires_at, replaced_by, revoked_at, revoke_reason, user_agent, source_ip)
VALUES
    ('70000000-0000-4000-8000-000000000002', 'a0000000-0000-4000-8000-000000000006', '70000000-0000-4000-8000-000000000001',
     decode(repeat('7f020002', 8), 'hex'), now() - INTERVAL '1 day', now() + INTERVAL '6 days', NULL, NULL, NULL,
     'Mozilla/5.0 (Linux; Android 14) Chrome/131 Mobile', '10.10.2.41'),
    ('70000000-0000-4000-8000-000000000001', 'a0000000-0000-4000-8000-000000000006', '70000000-0000-4000-8000-000000000001',
     decode(repeat('7f010001', 8), 'hex'), now() - INTERVAL '2 days', now() + INTERVAL '5 days',
     '70000000-0000-4000-8000-000000000002', now() - INTERVAL '1 day', 'ROTATED',
     'Mozilla/5.0 (Linux; Android 14) Chrome/131 Mobile', '10.10.2.41'),
    ('70000000-0000-4000-8000-000000000003', 'a0000000-0000-4000-8000-000000000002', '70000000-0000-4000-8000-000000000003',
     decode(repeat('7f030003', 8), 'hex'), now() - INTERVAL '3 days', now() + INTERVAL '4 days', NULL,
     now() - INTERVAL '2 days', 'REUSE_DETECTED', 'Mozilla/5.0 (Windows NT 10.0) Chrome/131', '10.10.1.20');

-- -------------------------------------------------------- idempotency_keys --
-- A completed device registration; a retry with the same key returns this response.
INSERT INTO user_qr.idempotency_keys
    (account_id, idempotency_key, operation, request_hash, response_status, response_body, created_at, expires_at)
VALUES
    ('a0000000-0000-4000-8000-000000000006', '0b1c2d3e-4f50-4617-8829-3a4b5c6d7e8f', 'POST /api/v1/me/devices',
     decode(repeat('1d000001', 8), 'hex'), 201,
     '{"device_id": "d0000000-0000-4000-8000-000000000006", "key_id": "k-BD0412-01"}',
     now() - INTERVAL '2 hours', now() + INTERVAL '22 hours');
