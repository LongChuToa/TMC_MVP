# M1 — User & QR Management: API Brief

This brief covers the REST API that the M1 service exposes on top of the `user_qr` schema. Every endpoint maps to a use case (UC‑xx) in `backend/db/queries/repository_queries.sql`.

## Conventions

| Item | Rule |
|---|---|
| Base path | `/api/v1` for public endpoints; `/internal/v1` for module and Edge interfaces (mTLS, not reachable from the Internet) |
| Auth | `Authorization: Bearer <JWT>`. The JWT `sub` is the `account_id`. Each request is checked with UC‑12 against `v_account_effective_permissions`. |
| Concurrency | `GET` returns `ETag: "<version>"`. `PATCH` and status changes require `If-Match`; a stale version returns **409**. |
| Idempotency | `POST` requests accept `Idempotency-Key`. The service derives the new row UUIDs from it and stores the response for 24 h in `idempotency_keys` (UC‑21). A retry gets the stored response; the same key with a different body gets **422**. |
| Tracing | `X-Request-Id`, stored in `audit_log.request_id`. |
| Errors | `{"error": {"code": "DEVICE_ALREADY_BOUND", "message": "...", "request_id": "..."}}` |
| PII | Fields such as `phone_number`, `work_email` and `national_id` appear only for callers with `employee:read_pii`; otherwise they are omitted. |

## Endpoints

### Employees

| Method & path | Permission | UC | Notes |
|---|---|---|---|
| `POST /api/v1/employees` | `employee:create` | 01 | Creates the employee, the account and the `EMPLOYEE` role in one transaction. Returns 201 with `Location`. |
| `GET /api/v1/employees?factory=BD&status=ACTIVE&q=cuong&cursor=TMC-BD-0400&limit=50` | `employee:read` (scoped) | 02 | Keyset pagination; the response includes `next_cursor`. |
| `GET /api/v1/employees/{id}` | `employee:read` / `employee:read_pii` | 03 | PII only with `read_pii`. Includes `ETag`. |
| `PATCH /api/v1/employees/{id}` | `employee:update` | 04 | `If-Match` required. |
| `POST /api/v1/employees/{id}/status` | `employee:change_status` | 05 | Body `{status, reason, terminated_on?}`. Applies the cascades in DATABASE_DESIGN §6.2. |
| `GET /api/v1/employees/{id}/audit?cursor=&limit=` | `audit:read` | 17 | |

### Phone and QR (self-service from the Employee PWA)

| Method & path | Permission | UC | Notes |
|---|---|---|---|
| `POST /api/v1/me/devices` | `device:register_self` | 06 | The PWA creates a non-extractable Ed25519 key pair with Web Crypto and sends `{platform: WEB_PWA, public_key, fingerprint_hash?, model?, app_version?}`. Returns `{device_id, key_id, token_ttl_seconds, not_after}`. Replaces the previous phone. |
| `GET /api/v1/me/qr-credential` | `profile:read_self` | — | Metadata of the active key: `key_id`, TTL, expiry. |
| `POST /api/v1/me/qr-credential/rotate` | `qr:rotate_self` | 07 | Body `{public_key}`; returns the new `key_id`. |
| `POST /api/v1/me/emergency-tokens` | `qr:emergency_self` | 09 | Body `{count ≤ 5}`. Returns the raw tokens **once**; only their hashes are stored. |

### Administration

| Method & path | Permission | UC | Notes |
|---|---|---|---|
| `DELETE /api/v1/devices/{id}` | `device:revoke` | 08 | Marks the phone REVOKED (no hard delete) and cascades to its key and tokens. |
| `POST /api/v1/qr-credentials/{id}/revoke` | `qr:revoke` | 08 | |
| `POST /api/v1/accounts/{id}/roles` | `role:assign` | 13 | Body `{role_code, factory_code?}`. |
| `DELETE /api/v1/accounts/{id}/roles/{grantId}` | `role:assign` | 13 | Sets `revoked_at`. |
| `POST /api/v1/accounts/{id}/unlock` | `account:manage` | — | Sets `status=ACTIVE`, counter 0. |
| `POST /api/v1/auth/login` | public | 11 | Returns a 15-min JWT and sets a 7-day refresh-token cookie. Lockout after 5 failures for 15 minutes. |
| `POST /api/v1/auth/refresh` | public (cookie) | 18 | Rotates the refresh token. An already-used token revokes the whole family. |
| `POST /api/v1/auth/logout` | public (cookie) | 19 | Revokes the token family and clears the cookie. |

### Internal interfaces

| Method & path | Caller | UC | Returns |
|---|---|---|---|
| `GET /internal/v1/employees/{code}/access-status` | M2 Gate, guard dashboard | 14 | `{employee_code, factory_code, employee_status, active_key_id, may_enter}` |
| `GET /internal/v1/employees/{id}` | M3, M4 | — | Row of `v_employee_basic` (no PII) |
| `GET /internal/v1/edge/{factory}/snapshot` | Edge Sync Agent | 15 | All verification keys and emergency-token hashes for that factory, plus `as_of` |
| `GET /internal/v1/edge/{factory}/events?after={feed_seq}` | Edge Sync Agent | 20 | Published events for the factory, ordered by `feed_seq` (at-least-once delivery). 410 if the cursor is older than 30 days. |
| `POST /internal/v1/edge/{factory}/emergency-token-usage` | Edge Sync Agent | 10 | Body `[{token_hash, used_at}]`. Idempotent. |

## Examples

**Register a phone**

```http
POST /api/v1/me/devices
Authorization: Bearer eyJ...            (account a…06, employee TMC-BD-0412)
Idempotency-Key: 4b8f6c1e-...
Content-Type: application/json

{
  "fingerprint_hash": "8Gqgr...base64 of 32 bytes",
  "platform": "WEB_PWA",
  "model": "OPPO A78",
  "app_version": "1.4.0",
  "public_key": "mwbA3psGwN6b...base64 of 32 bytes"
}
```
```http
201 Created
{
  "device_id": "d0000000-0000-4000-8000-000000000006",
  "key_id": "k-BD0412-01",
  "algorithm": "ED25519",
  "token_ttl_seconds": 30,
  "not_after": "2027-03-17T00:00:00Z"
}
```

**Fingerprint already active for another employee.** The insert violates `uq_devices_active_fingerprint` (SQLSTATE 23505). This only happens when the PWA sends a fingerprint:

```http
409 Conflict
{"error": {"code": "DEVICE_ALREADY_BOUND", "message": "This phone is registered to another employee. Contact HR."}}
```

**Suspend an employee**

```http
POST /api/v1/employees/e0000000-0000-4000-8000-000000000009/status
If-Match: "1"
{"status": "SUSPENDED", "reason": "Disciplinary review #DR-2026-118"}
```
```http
200 OK   ETag: "2"
{"employee_id": "e0000000-...-09", "status": "SUSPENDED", "revoked": {"qr_credentials": 1, "emergency_tokens": 1}}
```

**Edge event feed**

```http
GET /internal/v1/edge/LA/events?after=3
200 OK
{
  "events": [
    {"feed_seq": 4, "event_id": "…", "event_type": "QrCredentialRevoked", "occurred_at": "2026-11-23T08:02:11Z",
     "payload": {"key_id": "k-LA0003-01", "employee_id": "e0000000-…-09", "status": "REVOKED"}}
  ],
  "next_after": 4
}
```

## Error codes

| HTTP | Code | DB cause |
|---|---|---|
| 400 | `VALIDATION_FAILED` | CHECK violation (23514), e.g. `ck_employees_code` |
| 403 | `FORBIDDEN` | UC‑12 returned false |
| 403 | `EMPLOYEE_NOT_ACTIVE` | UC‑06 status guard returned 0 rows |
| 404 | `NOT_FOUND` | 0 rows |
| 409 | `VERSION_CONFLICT` | `WHERE version = $n` updated 0 rows |
| 409 | `DEVICE_ALREADY_BOUND` | 23505 on `uq_devices_active_fingerprint` |
| 409 | `ROLE_ALREADY_GRANTED` | 23505 on `uq_account_roles_active` |
| 401 | `SESSION_EXPIRED` | UC‑18: refresh token not found, expired, or revoked (reuse also revokes the family) |
| 410 | `CURSOR_EXPIRED` | UC‑20: `after` is older than the oldest kept `feed_seq` |
| 422 | `IDEMPOTENCY_KEY_REUSED` | UC‑21: same key, different `request_hash` |
| 409 | `DUPLICATE_EMPLOYEE` | 23505 on `uq_employees_code`, `uq_employees_work_email`, `uq_employees_national_id` |
| 423 | `ACCOUNT_LOCKED` | `status = LOCKED AND locked_until > now()` |
| 429 | `TOO_MANY_TOKENS` | UC‑09 limit of 5 |
| 503 | `DB_UNAVAILABLE` | Database connection failed or timed out |

## Repository interfaces (SOLID view of the code that runs this SQL)

```text
EmployeeRepository        create, findById, search, updateProfile(expectedVersion), changeStatus
AccountRepository         findByUsername, recordFailedLogin, recordSuccessfulLogin
RefreshTokenRepository    startFamily, rotate, revokeFamily(reason)
IdempotencyStore          claim(key, requestHash), saveResponse, findResponse
RoleGrantRepository       grant, revoke, hasPermission(account, permission, factory)
DeviceRepository          registerReplacingCurrent, revoke
QrCredentialRepository    rotate, revoke, findActiveByEmployee
EmergencyTokenRepository  issue, markUsed
AuditWriter               append(entry)                 ← one narrow interface used by all services
OutboxWriter              enqueue(event)
EdgeFeedReader            eventsAfter(factory, feedSeq, limit)
UnitOfWork                run(tx -> ...) in one transaction
```

The services (`EmployeeService`, `DeviceEnrollmentService`, `QrCredentialService`, `AuthorizationService`) depend on these interfaces, not on SQL. The PostgreSQL implementations live in one adapter package, so changing the database, or using an in-memory fake in unit tests, does not touch any service.
