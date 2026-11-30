# M1 — User & QR Management: API Brief

This brief covers the REST API that the M1 service exposes on top of the `user_qr` schema. Every endpoint maps to a use case (UC‑xx) in `backend/db/queries/repository_queries.sql`.

The backend implements all 24 operations below: 15 User Management operations and 9 Device/QR/Edge operations, plus the UC-16 outbox relay. The detailed request/response contract is [OpenAPI](../openapi.yaml).

## Conventions

| Item | Rule |
|---|---|
| Base path | `/api/v1` for public endpoints; `/internal/v1` for module and Edge interfaces (mTLS, not reachable from the Internet) |
| Auth | `Authorization: Bearer <JWT>`. The JWT `sub` is the `account_id`. Each request is checked with UC‑12 against `v_account_effective_permissions`. |
| Concurrency | `GET` returns `ETag: "<version>"`. `PATCH` and status changes require `If-Match`; a stale version returns **409**. |
| Idempotency | Public mutations accept `Idempotency-Key`. The service claims the key and stores the response for 24 h in `idempotency_keys` (UC‑21); QR mutations create random row UUIDs inside that claimed transaction. A retry gets the stored response; the same key with a different body gets **422**. |
| Tracing | `X-Request-Id` is a UUID, returned in the response and stored unchanged in `audit_log.request_id` when an audit entry is written. Omitted IDs are generated. A malformed, empty or repeated supplied header returns 400 with a newly generated correlation UUID. |
| Errors | `{"error": {"code": "DEVICE_ALREADY_BOUND", "message": "...", "request_id": "..."}}` |
| PII | Fields such as `phone_number`, `work_email` and `national_id` appear only for callers with `employee:read_pii`; otherwise they are omitted. |
| Directory | `full_name` is available through scoped `employee:read` and the trusted internal `v_employee_basic` projection; it is absent from Edge views. See DATABASE_DESIGN §7.1. |
| Session CSRF | Origin is optional and must match `CORS_ALLOWED_ORIGINS` exactly when supplied. A 43-character refresh cookie requires matching `X-CSRF-Token` and `csrf_token` values signed by the server and bound to the refresh token. Login/refresh issue the proof in a Secure cookie and response header. Missing refresh cookies result in 401 on refresh and an idempotent 204 on logout. |

## Endpoints

### Employees

| Method & path | Permission | UC | Notes |
|---|---|---|---|
| `POST /api/v1/employees` | `employee:create` | 01 | Requires employee_code, factory_code, full_name, hired_on, username and password. Creates ACTIVE employee/account and a global `EMPLOYEE` grant in one transaction. Returns 201 with `Location` and `ETag`. |
| `GET /api/v1/employees?factory=BD&status=ACTIVE&q=cuong&cursor=TMC-BD-0400&limit=50` | `employee:read` (scoped) | 02 | Keyset pagination; the response includes `next_cursor`. |
| `GET /api/v1/employees/{id}` | `employee:read` / `employee:read_pii` | 03 | PII only with `read_pii`. Includes `ETag`. |
| `PATCH /api/v1/employees/{id}` | `employee:update` | 04 | `If-Match` required. Only full_name, work_email, phone_number, national_id, department, job_title, shift_code and hr_external_id are mutable. Omitted fields are preserved; null clears nullable fields. Rejects unknown fields and updates to TERMINATED employees. |
| `POST /api/v1/employees/{id}/status` | `employee:change_status` | 05 | Body `{status, reason, terminated_on?}`. Reason is required, max 255 characters. terminated_on is required only for TERMINATED and cannot precede hired_on. Applies the cascades in DATABASE_DESIGN §6.2. |
| `GET /api/v1/employees/{id}/audit?cursor=&limit=` | `audit:read` | 17 | |
| `GET /api/v1/me/profile` | `profile:read_self` | — | Resolves the employee from the JWT account; no directory permission is required. Returns the Employee representation and ETag. PII still requires scoped `employee:read_pii`. ACTIVE accounts with ACTIVE or ON_LEAVE employees may read their profile. |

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
| `POST /api/v1/accounts/{id}/unlock` | `account:manage` | — | Sets `status=ACTIVE`, counter 0. DISABLED accounts and TERMINATED employees return 409. |
| `POST /api/v1/auth/login` | public | 11 | Returns a 15-min JWT and sets a 7-day refresh-token cookie. Lockout after 5 failures for 15 minutes. |
| `POST /api/v1/auth/refresh` | public (cookie) | 18 | Rotates the refresh token. An already-used token revokes the whole family. |
| `POST /api/v1/auth/logout` | public (cookie) | 19 | Revokes the token family and clears the cookie. |

### Internal interfaces

| Method & path | Caller | UC | Returns |
|---|---|---|---|
| `GET /internal/v1/employees/{code}/access-status` | M2 Gate, guard dashboard | 14 | `{employee_code, factory_code, employee_status, active_key_id, may_enter}` |
| `GET /internal/v1/employees/{id}` | M3, M4 | — | Row of `v_employee_basic`: directory full_name, no phone/email/national ID/HR external ID |
| `GET /internal/v1/edge/{factory}/snapshot` | Edge Sync Agent | 15 | All verification keys and emergency-token hashes for that factory, plus `as_of` |
| `GET /internal/v1/edge/{factory}/events?after={feed_seq}` | Edge Sync Agent | 20 | Published events for the factory, ordered by `feed_seq` (at-least-once delivery). 410 if the cursor is older than 30 days. |
| `POST /internal/v1/qr/verify` | M2 Gate (allowlisted mTLS URI SAN) | — | Original `qr_payload` string; explicit allow/deny decision. Gate/factory come from certificate configuration. |
| `POST /internal/v1/emergency-tokens/verify` | M2 Gate (same mTLS URI binding) | — | Original `token`; check hash/state/window/employee/factory and atomically consume with audit/outbox before granting. |
| `POST /internal/v1/edge/{factory}/emergency-token-usage` | Edge Sync Agent | 10 | Body `[{token_hash, used_at}]`. Idempotent. |

V005 makes `v_access_status` and `v_edge_qr_verification` share `v_usable_qr_credentials`: credential ACTIVE and unexpired, corresponding device ACTIVE and owned by the same employee. `may_enter` additionally requires employee ACTIVE. The helper is internal to M1; external view columns and grants stay compatible.

Internal endpoint middleware requires a client certificate in a transport-verified TLS chain; plain HTTP receives 403. Set `TLS_CERT_FILE`, `TLS_KEY_FILE` and `TLS_CLIENT_CA_FILE` together to enable the HTTPS listener. Public requests may omit a client certificate; internal requests must present one signed by the configured CA. No forwarded certificate header is trusted. SUSPENDED accounts receive no effective business permissions from `v_account_effective_permissions`.

Employee list queries also accept optional `shift_code` (exact case-sensitive match, at most 20 characters). It intersects factory/status/search, caller factory scope and keyset cursor. Omitted/empty means no shift filter; repeated or invalid values return 400.

## QR and Edge implementation

- M1 now includes QR verification through `usecase.IQrVerification` and a gate-scoped mTLS HTTP adapter. V007 persists atomic nonce claims for at least 120 seconds; validation checks current key/device/employee state, factory, Ed25519 signature and strict 30-second payload lifetime. See [QR_CONTRACT.md](../QR_CONTRACT.md), [verification setup](../QR_VERIFICATION.md) and the signed fixture. Offline Edge state replication, gate hardware and attendance processing are separate integrations.
- The QR and Edge services live in `usecase/qr.go` and `usecase/edgesync.go`, alongside their models, ports, permission, audit and encrypted replay workflows. HTTP adapters are `delivery/api/handler/qr.go` and `edgesync.go`. SQL adapters, the connection and the transaction boundary share `infra/postgres/`; Wire constructs the server dependencies in `cmd/server/wire.go`.
- Device enrollment, replacement, rotation, emergency issuance and administrative revocation serialize on the employee row, alongside suspension/termination. An ACTIVE employee is required for self-service mutations; ON_LEAVE may still read existing usable credential metadata. Each employee has at most one ACTIVE device and credential.
- Public keys and optional fingerprints are canonical standard-base64 encodings of exactly 32 bytes. Enrollment creates a 90-day credential with fixed QR TTL 30 seconds. Rotation accepts an expired ACTIVE credential if its device remains ACTIVE, revokes the old key's emergency tokens and registers a fresh public key. The PWA creates and retains the private key.
- At most five unexpired ISSUED emergency tokens may exist per employee. Their validity ends at the earlier of 72 hours or the credential expiry. Raw secrets appear only in the issuance/replay response; the database stores SHA-256 hashes and an encrypted replay envelope. Events contain hashes, never raw tokens.
- Internal usage reports accept 1–500 records and validate the factory and the original usage time against the token's validity window. Reports deduplicate by `(factory_id, token_hash, used_at)`; this natural idempotency also covers conflict reports. The optional request `Idempotency-Key` is not an account-scoped replay key on this internal interface. A conflicting use or a report for a revoked token preserves the terminal state and records an audit/outbox anomaly.
- The relay starts with the server, runs every two seconds and publishes batches of at most 500 under the shared advisory lock. State changes, audit and outbox inserts commit together. Each snapshot includes `next_after`, read with both projections in one database statement; the Edge resumes the feed from that cursor. Feed pages include factory-specific and global events in increasing `feed_seq` order and contain at most 500 events.
- Migration V006 adds the durable pruning watermark and usage-report deduplication table. Relay cleanup retains 30 days of published events and updates the watermark transactionally. A positive cursor below that watermark returns 410; ordinary sequence gaps do not. On 410, replace the local cache with a fresh snapshot and resume at its `next_after`. Consumers must tolerate repeated state-transfer events, including events that were pending publication when a snapshot was taken.
- SIGINT/SIGTERM cancels the relay and nonce cleanup worker and gracefully shuts down HTTP before closing the database pool.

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
| 401 | `UNAUTHORIZED` | Invalid login credentials, missing/invalid Bearer token, or unusable account |
| 403 | `FORBIDDEN` | UC‑12 returned false |
| 403 | `EMPLOYEE_NOT_ACTIVE` | UC‑06 status guard returned 0 rows |
| 404 | `NOT_FOUND` | 0 rows |
| 409 | `VERSION_CONFLICT` | `WHERE version = $n` updated 0 rows |
| 409 | `DEVICE_ALREADY_BOUND` | 23505 on `uq_devices_active_fingerprint` |
| 409 | `ROLE_ALREADY_GRANTED` | 23505 on `uq_account_roles_active` |
| 401 | `SESSION_EXPIRED` | UC‑18: refresh token not found, expired, or revoked (reuse also revokes the family) |
| 410 | `CURSOR_EXPIRED` | UC‑20: a positive `after` is below the durable pruning watermark |
| 422 | `IDEMPOTENCY_KEY_REUSED` | UC‑21: same key, different `request_hash` |
| 409 | `DUPLICATE_EMPLOYEE` | 23505 on `uq_employees_code`, `uq_employees_work_email`, `uq_employees_national_id`, `uq_employees_hr_external` |
| 409 | `DUPLICATE_USERNAME` | 23505 on the case-insensitive username index |
| 409 | `INVALID_ACCOUNT_STATE` | Role grant/unlock for a DISABLED account or TERMINATED employee |
| 409 | `INVALID_STATUS_TRANSITION` | Invalid lifecycle transition or profile update of a TERMINATED employee |
| 409 | `CONCURRENT_UPDATE` | Serialization failure, deadlock or lock conflict |
| 423 | `ACCOUNT_LOCKED` | `status = LOCKED AND locked_until > now()` |
| 429 | `TOO_MANY_TOKENS` | UC‑09 limit of 5 |
| 503 | `DB_UNAVAILABLE` | Database connection failed or timed out |
| 503 | `PII_CONFIGURATION_ERROR`, `PII_DATA_UNAVAILABLE`, `IDEMPOTENCY_DATA_UNAVAILABLE` | Missing/invalid cryptographic configuration or unreadable encrypted personal data/stored response |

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

The implemented services live in `backend/internal/usecase/`, with one feature file for employees, accounts, authentication, internal employee reads, seeding, QR and Edge sync. They depend on application ports and domain types. PostgreSQL implementations live in `backend/internal/infra/postgres/`, grouped into employee, account, QR and Edge adapters. Wire supplies concrete adapters to server services and handlers. The separate `backend/cmd/seed-users` command uses the same UnitOfWork and security adapters without introducing SQL or framework dependencies into the use case.
