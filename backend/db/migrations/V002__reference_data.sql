-- =============================================================================
-- V002 — Reference data required in every environment (dev, test, prod):
-- factories, RBAC roles, permissions and the role -> permission matrix.
-- Idempotent (ON CONFLICT DO NOTHING) so it can be re-applied safely.
-- =============================================================================

-- Factories (fixed UUIDs so that Edge configuration can reference them)
INSERT INTO user_qr.factories (factory_id, code, name, timezone) VALUES
    ('f0000000-0000-4000-8000-000000000001', 'BD', 'Nhà máy Bình Dương', 'Asia/Ho_Chi_Minh'),
    ('f0000000-0000-4000-8000-000000000002', 'LA', 'Nhà máy Long An',    'Asia/Ho_Chi_Minh')
ON CONFLICT (code) DO NOTHING;

-- Roles = the six actors of the assignment brief
INSERT INTO user_qr.roles (code, name, description) VALUES
    ('EMPLOYEE',       'Employee',            'Every worker: owns a phone, shows Dynamic QR, sees own profile'),
    ('SUPERVISOR',     'Production supervisor','Views employees of the factory in scope'),
    ('SECURITY_GUARD', 'Security guard',      'Looks up an employee''s access status at the gate'),
    ('HR_STAFF',       'HR staff',            'Manages employee records and their QR credentials'),
    ('SYS_ADMIN',      'System administrator','Manages accounts, roles and devices; reads audit log'),
    ('EXECUTIVE',      'Executive management','Read-only access for monitoring')
ON CONFLICT (code) DO NOTHING;

-- Permissions: resource:action
INSERT INTO user_qr.permissions (code, description) VALUES
    ('profile:read_self',      'Read own profile and own QR credential metadata'),
    ('device:register_self',   'Register own phone and its Ed25519 public key'),
    ('qr:rotate_self',         'Rotate own QR signing key'),
    ('qr:emergency_self',      'Request own emergency offline tokens'),
    ('employee:read',          'Read employee directory (no PII)'),
    ('employee:read_pii',      'Read phone, e-mail, national ID'),
    ('employee:create',        'Create employee + account'),
    ('employee:update',        'Update employee profile'),
    ('employee:change_status', 'Suspend / reactivate / terminate an employee'),
    ('employee:access_status', 'Check whether an employee may pass the gate'),
    ('account:manage',         'Lock, unlock, disable accounts; reset passwords'),
    ('role:assign',            'Grant and revoke roles'),
    ('device:revoke',          'Revoke any employee device'),
    ('qr:revoke',              'Revoke any QR credential / emergency token'),
    ('audit:read',             'Read the M1 audit log')
ON CONFLICT (code) DO NOTHING;

-- Role -> permission matrix (see docs/database/DATABASE_DESIGN.md §7.4)
INSERT INTO user_qr.role_permissions (role_id, permission_id)
SELECT r.role_id, p.permission_id
FROM (VALUES
    ('EMPLOYEE',       'profile:read_self'),
    ('EMPLOYEE',       'device:register_self'),
    ('EMPLOYEE',       'qr:rotate_self'),
    ('EMPLOYEE',       'qr:emergency_self'),

    ('SUPERVISOR',     'employee:read'),
    ('SUPERVISOR',     'employee:access_status'),

    ('SECURITY_GUARD', 'employee:read'),
    ('SECURITY_GUARD', 'employee:access_status'),

    ('HR_STAFF',       'employee:read'),
    ('HR_STAFF',       'employee:read_pii'),
    ('HR_STAFF',       'employee:create'),
    ('HR_STAFF',       'employee:update'),
    ('HR_STAFF',       'employee:change_status'),
    ('HR_STAFF',       'employee:access_status'),
    ('HR_STAFF',       'device:revoke'),
    ('HR_STAFF',       'qr:revoke'),

    ('SYS_ADMIN',      'employee:read'),
    ('SYS_ADMIN',      'account:manage'),
    ('SYS_ADMIN',      'role:assign'),
    ('SYS_ADMIN',      'device:revoke'),
    ('SYS_ADMIN',      'qr:revoke'),
    ('SYS_ADMIN',      'audit:read'),

    ('EXECUTIVE',      'employee:read'),
    ('EXECUTIVE',      'audit:read')
) AS m (role_code, permission_code)
JOIN user_qr.roles       r ON r.code = m.role_code
JOIN user_qr.permissions p ON p.code = m.permission_code
ON CONFLICT (role_id, permission_id) DO NOTHING;
