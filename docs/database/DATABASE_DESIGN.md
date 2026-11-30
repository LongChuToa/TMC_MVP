# M1 — User & QR Management: Database Design

**Module:** M1 – Quản lý Người dùng và Mã QR (User & QR Management)
**Assignment:** CO3017 Milestone 2, Task 2 (Code Implementation)
**DBMS:** PostgreSQL 16 (Central Cloud DB, ADR 02). Dev runs on Docker `postgres:16`.
**Schema:** `user_qr`
**Code:** SQL paths in this document (`migrations/`, `queries/`, `tests/`) are relative to `backend/db/`. The API contract is `docs/openapi.yaml`.

---

## 1. Scope

M1 has three responsibilities, taken from the M1 report §5.1(a):

1. **Employee records.** Create, update and deactivate employee profiles: employee ID, full name, factory, shift and system role.
2. **Dynamic QR lifecycle (ADR 04).** Register each employee's phone, store the public key that the phone uses to sign the 30 s QR token, rotate and revoke keys, issue emergency offline tokens, and give the verification keys to the Edge servers.
3. **Internal interface.** Answer two questions for other modules: who an employee is, and whether that employee may pass the gate.

M1 also stores **accounts, login sessions (refresh tokens) and RBAC**. Every actor (employee, supervisor, HR, guard, admin, executive) is an employee with one login account. M5 *System Administration* manages roles through the M1 API ("phối hợp với M1").

M1 does **not** cover attendance transactions (M3), gates and kiosks (M2), reports (M4), or shift and gate configuration (M5).

---

## 2. Design drivers

| Driver (source) | Database decision |
|---|---|
| FR *User & QR management* | Separate tables for the employee, the login account, the phone and the signing key. Each has its own lifecycle (§4). |
| Static QR can be copied (issue in the brief, ADR 04) | The DB stores only an **Ed25519 public key** per phone. The Employee PWA signs each 30 s token with a non-extractable private key that never leaves the browser. A leaked database cannot be used to forge a QR code. |
| Buddy punching (ADR 04) | A partial unique index stops one phone from being active for two employees. Another stops an employee from having two active keys. |
| Phone has no Internet (ADR 04) | `emergency_tokens` table. Only the SHA-256 of each token is stored. Each token is single use and valid for at most 72 h. |
| Kiosk ≤ 2 s; the gate must work offline (ADR 01) | The Cloud DB is **not** on the scan path. The views `v_edge_qr_verification` and `v_edge_emergency_tokens` produce a small snapshot for each factory, which the Edge caches locally. |
| RBAC + comprehensive audit (NFR) | `roles`, `permissions`, `role_permissions`, and `account_roles` (which can be limited to one factory). `audit_log` is written in the same transaction as each change, and no database role has UPDATE on it. |
| Personal data protection (NFR) | The national ID is encrypted by the application and searched through a blind index. The Edge and other modules see views without PII. DB roles follow least privilege (§7). |
| No data loss (NFR) + Edge/Cloud split | Transactional **outbox**: the state change and the event that announces it commit together, so the Edge cannot miss a revocation. |
| Login sessions (MVP: JWT 15 min + refresh token 7 days) | `refresh_tokens` stores only the SHA-256 of each token. Every refresh rotates the token; presenting an old token revokes the whole family (reuse detection). |
| Retried requests (`Idempotency-Key` header) | `idempotency_keys` stores the response for 24 h, so a retry gets the same answer. This matters for emergency tokens, which are random and cannot be regenerated. |
| Data ownership principle (M1 report §5.1, Principle 1) | All objects are in schema `user_qr`. Other modules get `SELECT` on views only, never on tables (V004). |

---

## 3. Entity–Relationship Diagram

```mermaid
erDiagram
    factories ||--o{ employees : employs
    employees ||--o| user_accounts : "logs in as"
    user_accounts ||--o{ account_roles : holds
    roles ||--o{ account_roles : "granted as"
    factories |o--o{ account_roles : "limits scope"
    roles ||--o{ role_permissions : bundles
    permissions ||--o{ role_permissions : "part of"
    employees ||--o{ devices : owns
    devices ||--o{ qr_credentials : "holds key of"
    qr_credentials |o--o| qr_credentials : replaces
    qr_credentials ||--o{ emergency_tokens : backs
    factories |o--o{ emergency_tokens : "used at"
    factories |o--o{ outbox_events : "routed to"
    user_accounts ||--o{ refresh_tokens : "signs in with"
    refresh_tokens |o--o| refresh_tokens : "replaced by"
    user_accounts ||--o{ idempotency_keys : sends

    factories {
        uuid factory_id PK
        varchar code UK "BD, LA"
        varchar name
        varchar timezone
    }
    employees {
        uuid employee_id PK
        varchar employee_code UK "TMC-BD-0412"
        uuid factory_id FK
        varchar full_name
        varchar work_email UK "lower()"
        varchar phone_number
        bytea national_id_ciphertext "AES-GCM"
        bytea national_id_hash UK "HMAC blind index"
        varchar shift_code "owned by M5"
        varchar hr_external_id UK
        enum status "ACTIVE ON_LEAVE SUSPENDED TERMINATED"
        date hired_on
        date terminated_on
        int version "optimistic lock"
    }
    user_accounts {
        uuid account_id PK
        uuid employee_id FK,UK
        varchar username UK "lower()"
        varchar password_hash "argon2id"
        enum status "ACTIVE LOCKED DISABLED"
        smallint failed_login_count
        timestamptz locked_until
    }
    roles {
        uuid role_id PK
        varchar code UK
    }
    permissions {
        uuid permission_id PK
        varchar code UK "resource:action"
    }
    role_permissions {
        uuid role_id PK,FK
        uuid permission_id PK,FK
    }
    account_roles {
        uuid account_role_id PK
        uuid account_id FK
        uuid role_id FK
        uuid factory_id FK "NULL = all factories"
        timestamptz granted_at
        timestamptz revoked_at
    }
    devices {
        uuid device_id PK
        uuid employee_id FK
        bytea fingerprint_hash "optional SHA-256, 32 B"
        enum platform "WEB_PWA ANDROID IOS"
        enum status "ACTIVE REVOKED"
    }
    qr_credentials {
        uuid credential_id PK
        varchar key_id UK "kid in token"
        uuid employee_id FK
        uuid device_id FK
        enum algorithm "ED25519"
        bytea public_key UK "32 B"
        smallint token_ttl_seconds "30 (CHECK 30-60)"
        enum status "ACTIVE ROTATED REVOKED"
        timestamptz not_after
        uuid replaces_credential_id FK,UK
    }
    emergency_tokens {
        uuid token_id PK
        uuid credential_id FK
        uuid employee_id FK
        bytea token_hash UK "SHA-256"
        enum status "ISSUED USED REVOKED"
        timestamptz valid_from
        timestamptz valid_until "max 72h"
        uuid used_at_factory_id FK
    }
    audit_log {
        uuid audit_id PK
        timestamptz occurred_at
        uuid actor_account_id
        varchar action "EMPLOYEE.STATUS_CHANGE"
        varchar entity_type
        uuid entity_id
        jsonb changes "PII masked"
    }
    outbox_events {
        uuid event_id PK
        varchar aggregate_type
        uuid aggregate_id
        varchar event_type
        uuid factory_id FK
        jsonb payload
        timestamptz published_at "NULL = pending"
        bigint feed_seq UK "Edge cursor"
    }
    refresh_tokens {
        uuid token_id PK
        uuid account_id FK
        uuid family_id
        bytea token_hash UK "SHA-256"
        timestamptz expires_at "max 7 days"
        uuid replaced_by FK
        varchar revoke_reason "ROTATED LOGOUT REUSE_DETECTED ACCOUNT_DISABLED"
    }
    idempotency_keys {
        uuid account_id PK,FK
        varchar idempotency_key PK
        varchar operation
        bytea request_hash "SHA-256"
        jsonb response_body
        timestamptz expires_at "24 h"
    }
```

The tables form four groups:

| Group | Tables | Changes when … |
|---|---|---|
| Identity | `factories`, `employees` | HR hires, edits, suspends or terminates someone |
| Access control | `user_accounts`, `refresh_tokens`, `roles`, `permissions`, `role_permissions`, `account_roles` | someone logs in, refreshes or logs out, or an admin changes duties |
| QR credentials | `devices`, `qr_credentials`, `emergency_tokens` | a phone is registered or lost, a key rotates, offline tokens are issued |
| Cross-cutting | `audit_log`, `outbox_events`, `idempotency_keys` | every write above |

### 3.1 Composite foreign keys

Two foreign keys cover two columns instead of one:

* `qr_credentials (device_id, employee_id) → devices (device_id, employee_id)`
* `emergency_tokens (credential_id, employee_id) → qr_credentials (credential_id, employee_id)`

The redundant `employee_id` lets the partial unique indexes ("one active key per employee") work without a join. The composite foreign key then ensures that the copy can never disagree with its parent: a key cannot be attached to another employee's phone (see `tests/verify.sql` B3).

---

## 4. Data dictionary

Only the important columns are listed. The complete definitions, with every constraint, are in `migrations/V001__create_user_qr_schema.sql`.

### 4.1 `employees`

| Column | Type | Rule | Purpose |
|---|---|---|---|
| `employee_id` | UUID PK | `gen_random_uuid()` | Internal identity. This is the `sub` in the QR token, so the token carries no PII. |
| `employee_code` | VARCHAR(20) | UNIQUE, `^TMC-[A-Z]{2}-[0-9]{4,6}$` | Business ID that HR/Payroll uses (ADR 03 payload). |
| `factory_id` | UUID FK | NOT NULL | Home factory. The Edge snapshot is filtered by it. |
| `work_email` | VARCHAR(254) | UNIQUE on `lower()` | Login recovery and notifications. |
| `national_id_ciphertext` | BYTEA | encrypted by the app (AES-256-GCM, key in KMS) | Personal data, Cloud only. |
| `national_id_hash` | BYTEA(32) | UNIQUE; NULL together with the ciphertext | HMAC blind index: HR searches by ID number without decrypting. |
| `shift_code` | VARCHAR(20) | — | Shift belongs to M5. There is no FK across a module boundary. |
| `status` | enum | see §6.1 | Drives gate permission. |
| `terminated_on` | DATE | set **iff** status = TERMINATED | Enforced by `ck_employees_terminated`. |
| `version` | INT | +1 on every UPDATE | Optimistic locking; the API exposes it as an `ETag`. |

### 4.2 `user_accounts`

One account per employee (`UNIQUE(employee_id)`). `password_hash` must be an Argon2id PHC string, and a CHECK rejects plain text. `failed_login_count` and `locked_until` implement lockout after 5 failures for 15 minutes (UC‑11). An account is never deleted: termination sets it to `DISABLED`.

### 4.3 RBAC tables

* `roles`: the six actors of the brief: `EMPLOYEE`, `SUPERVISOR`, `SECURITY_GUARD`, `HR_STAFF`, `SYS_ADMIN`, `EXECUTIVE`.
* `permissions`: fine-grained `resource:action` codes such as `employee:read_pii` (15 seeded).
* `role_permissions`: the matrix in §7.4.
* `account_roles`: a grant with an optional **factory scope**. A supervisor at Bình Dương gets `SUPERVISOR` scoped to BD and cannot read Long An staff. Grants are revoked by setting `revoked_at`, never deleted, so the history is kept. A partial unique index allows one live grant per (account, role, scope). It uses `COALESCE(factory_id, zero-uuid)` so that the global scope (NULL) is also unique.

### 4.4 `devices`

| Column | Rule | Purpose |
|---|---|---|
| `fingerprint_hash` | optional, 32 bytes | SHA‑256 hint sent by the PWA. It is **not** proof of device identity and is not in the QR token: the device binding comes from the private key. It only helps HR notice one phone registered for two people. |
| `platform` | `WEB_PWA` (MVP), `ANDROID`, `IOS` | Native apps can be added later without a schema change. |
| `status` | ACTIVE / REVOKED; `revoked_at` set iff REVOKED | |
| *index* `uq_devices_one_active_per_employee` | partial unique (employee_id) WHERE ACTIVE | one phone per worker |
| *index* `uq_devices_active_fingerprint` | partial unique (fingerprint_hash) WHERE ACTIVE | a known fingerprint cannot be active for two workers; NULLs never collide |

### 4.5 `qr_credentials`

| Column | Rule | Purpose |
|---|---|---|
| `key_id` | UNIQUE, 8–32 URL-safe chars | `kid` printed in every token, so the Edge finds the key with one hash lookup. |
| `algorithm` | enum, currently only `ED25519` | Open for extension (§10). |
| `public_key` | UNIQUE, exactly 32 bytes for Ed25519 | Verification key. The private key is a non-extractable Web Crypto key in the PWA (IndexedDB). It is **not** hardware-backed: clearing site data deletes it, and the employee registers again. |
| `token_ttl_seconds` | default 30, CHECK 30–60 | The MVP uses a fixed 30 s. The CHECK leaves room for M5 to configure up to 60 s later. |
| `not_after` | > `issued_at` | MVP credential lifetime is exactly 90 days (90 × 24 hours), independent of the QR payload's 30-second TTL. |
| `replaces_credential_id` | UNIQUE FK to self | Rotation chain new → old. Each key is replaced at most once. |
| *index* `uq_qr_credentials_one_active` | partial unique (employee_id) WHERE ACTIVE | Exactly one valid key per employee. |

**Why the chain points from new to old.** The one‑active rule is a partial unique index, and PostgreSQL cannot defer an index (only a `UNIQUE` constraint can be `DEFERRABLE`, and a constraint cannot have a `WHERE`). During a rotation the old key must leave `ACTIVE` before the new key is inserted, otherwise the one‑active index fails. If the link pointed from old to new, the old row would need the new row's ID before that row exists. Pointing from new to old allows a simple order: (1) mark the old key `ROTATED`, (2) insert the new key with `replaces_credential_id` set to the old key (UC‑07).

### 4.6 `emergency_tokens`

The PWA receives up to 5 random tokens once and keeps them in browser storage. The DB stores only `SHA-256(token)`. Each token is valid for at most 72 h (CHECK) and single use. The Edge looks it up by hash in `v_edge_emergency_tokens`. Use is reported back by the Edge (UC‑10, idempotent), and `used_at_factory_id` records where.

### 4.7 `audit_log`

Each row is append-only and says who (`actor_account_id`, `actor_role`), did what (`action`, e.g. `QR_CREDENTIAL.REVOKE`), to what (`entity_type`, `entity_id`), where (`factory_id`, `source_ip`), how (`changes` JSONB diff with PII masked as `***masked***`), why (`reason`), and which request did it (`request_id`). There are **no foreign keys**, because an audit row must outlive anything it mentions. Three indexes support the three questions auditors ask: *history of X*, *what did user Y do*, and *what happened in this period*.

### 4.8 `outbox_events`

Each row is a state-transfer event (the payload carries the full new state and the `version`) for one `factory_id` (or NULL for all). Writers insert rows with `feed_seq` NULL. The relay (UC‑16) appends pending rows to the Edge feed: it takes one advisory lock, then sets `feed_seq` from the sequence `outbox_feed_seq` and sets `published_at`. The Edge pages the feed with `after=<last feed_seq>` (UC‑20).

**Why the relay assigns `feed_seq` instead of an IDENTITY column.** Two transactions can take numbers 41 and 42, and 42 can commit first. A reader that already saw 42 asks for `after=42` and never sees 41. Because only the locked relay assigns numbers, numbering order equals commit order and the cursor never skips an event. The partial index `ix_outbox_events_pending` keeps the relay's scan cheap.

### 4.9 `refresh_tokens`

One row per refresh token. The cookie holds a random 256-bit value; the table holds only its SHA‑256 (`token_hash`, UNIQUE). Tokens of one login share a `family_id`.

* **Refresh (UC‑18).** Insert the successor first, then mark the old token `ROTATED` with `replaced_by` pointing to it. Inserting first keeps the self-FK valid without deferred constraints.
* **Reuse detection.** If a token that is already revoked is presented, someone copied it. Every live token of the family is revoked with `REUSE_DETECTED`, and both the attacker and the real user must log in again.
* **Logout (UC‑19)** revokes the family with `LOGOUT`. Termination (UC‑05) revokes all of the account's tokens with `ACCOUNT_DISABLED`.
* CHECKs: lifetime at most 7 days; `revoke_reason` set iff `revoked_at` is set; `replaced_by` set iff the reason is `ROTATED`.

### 4.10 `idempotency_keys`

Primary key `(account_id, idempotency_key)`, so keys from different users never collide. UC‑21 inserts the row first inside the use-case transaction. A concurrent retry blocks on the primary key until the first request commits, then reads `response_status` and `response_body`. If the retry's `request_hash` differs, the API returns 422. Rows expire after 24 h. Response bodies that contain secrets (emergency tokens) are encrypted by the application like PII.

---

## 5. Interface views (the M1 "public API" inside the database)

| View | Consumer | Exposes | Hides |
|---|---|---|---|
| `v_employee_basic` | M2–M5 (role `tmc_module_reader`) | ID, code, name, factory, department, shift, status | e-mail, phone, national ID |
| `v_access_status` | M2 Gate, guard dashboard | status, active key, **`may_enter`** | everything else |
| `v_edge_qr_verification` | Edge Sync API (`tmc_edge_sync`) | `key_id`, public key, TTL, expiry, employee UUID/code/status/version, `shift_code` | name, all PII, device fingerprint |
| `v_edge_emergency_tokens` | Edge Sync API | token hash, validity window | raw tokens (never stored) |
| `v_edge_events` | Edge Sync API | `feed_seq`, event type, time, payload, factory code (published events only) | pending events, routing internals |
| `v_account_effective_permissions` | Authorization middleware | (account, permission, scope) for usable accounts only | password data |

`may_enter` is defined once, in the database:
`employee.status = 'ACTIVE' AND an ACTIVE key exists AND key.not_after > now() AND its device.status = 'ACTIVE'`.
From V005, `v_access_status` and `v_edge_qr_verification` both read
`v_usable_qr_credentials`, which applies the same credential status, expiration,
device status and employee/device ownership checks. ON_LEAVE keys remain in the
eligible-key projection; the employee status still makes `may_enter` false.
The Edge applies the same rule to its local copy.

---

## 6. Lifecycles and cascade rules

### 6.1 Employee status

```mermaid
stateDiagram-v2
    [*] --> ACTIVE : UC-01 create
    ACTIVE --> ON_LEAVE
    ON_LEAVE --> ACTIVE
    ACTIVE --> SUSPENDED : revokes key + tokens
    ON_LEAVE --> SUSPENDED : revokes key + tokens
    SUSPENDED --> ACTIVE : must re-register phone
    ACTIVE --> TERMINATED
    ON_LEAVE --> TERMINATED
    SUSPENDED --> TERMINATED
    TERMINATED --> [*]
```

`TERMINATED` is final. Every UPDATE of an employee has the guard `AND status <> 'TERMINATED'`.

### 6.2 Cascades (one transaction, UC‑05)

| New status | QR key | Emergency tokens | Phone | Account | Role grants |
|---|---|---|---|---|---|
| ON_LEAVE | kept (gate denies: `may_enter` = false) | kept | kept | kept | kept |
| SUSPENDED | **REVOKED** | **REVOKED** | kept | kept (portal access for appeal) | kept |
| TERMINATED | **REVOKED** | **REVOKED** | **REVOKED** | **DISABLED** | **revoked** |
| ACTIVE (from SUSPENDED) | none; employee re-registers (UC‑06) | — | — | — | — |

On leave the key is kept so the worker does not need to re-enroll after a holiday. The gate still refuses entry because `may_enter` checks the employee status.

### 6.3 QR credential

```mermaid
stateDiagram-v2
    [*] --> ACTIVE : UC-06 register phone
    ACTIVE --> ROTATED : UC-07 rotate (new key replaces it)
    ACTIVE --> REVOKED : UC-08 lost phone / UC-05 suspend, terminate
    ROTATED --> [*]
    REVOKED --> [*]
```

`ROTATED` and `REVOKED` are terminal. The Edge applies status changes so that the most restrictive one wins, so events that arrive out of order are still safe.

### 6.4 How the data is used at the gate

```mermaid
sequenceDiagram
    autonumber
    participant P as Employee PWA (private key)
    participant K as QR Kiosk
    participant E as Edge Server (local copy)
    participant C as Cloud DB user_qr
    C-->>E: snapshot v_edge_qr_verification (factory) + v_edge_events after feed_seq
    P->>P: payload = version, employee_id, key_id, issued_at, expires_at, nonce + Ed25519 signature, every 30 s
    P->>K: show QR
    K->>E: token
    E->>E: find public key by key_id, verify contract signing bytes, not expired, nonce unused (Edge store 120 s), employee ACTIVE
    E-->>K: open / deny (< 300 ms, no Cloud call)
```

**QR payload** (`DynamicQrPayload` in `openapi.yaml`, produced by the PWA, never stored):
`{"version":1,"employee_id":"<uuid>","key_id":"k-BD0412-01","issued_at":1795743490,"expires_at":1795743520,"nonce":"<128-bit base64url>","signature":"<base64url Ed25519>"}`.
There is no device fingerprint in the token. Used nonces are stored by the Edge validator (decision D2-A), not in M1.

The diagram describes the module integration boundary. M1 now verifies QR through `IQrVerification` and its gate-scoped mTLS adapter, and V007 persists accepted nonces in `qr_nonce_claims`. M2 remains responsible for gate hardware and M3 for attendance. The current backend uses its connected database; offline Edge replication remains separate. [QR_CONTRACT.md](../QR_CONTRACT.md) defines the exact signing bytes, encodings, lifetimes and nonce rules. [qr-v1-vector.json](../contracts/qr-v1-vector.json) provides a reproducible signed example; [QR_VERIFICATION.md](../QR_VERIFICATION.md) describes the verifier implementation and deployment.

---

## 7. Security and personal-data protection

### 7.1 PII inventory

| Data | Where | Protection |
|---|---|---|
| Full name | `employees` (Cloud) | Personal data available in the scoped employee directory with `employee:read` and in `v_employee_basic` for trusted internal consumers. Never sent to the Edge. |
| Phone, e‑mail | `employees` (Cloud) | Returned only with `employee:read_pii` for the employee's factory. Absent from module and Edge views. |
| National ID (CCCD) | `employees` | AES‑256‑GCM ciphertext and a separate HMAC‑SHA256 blind index. Returned only with scoped `employee:read_pii`; absent from module/Edge views. Keys are supplied externally, never stored in the DB; the current adapter accepts environment-provided keys and does not implement KMS integration. |
| HR external ID | `employees` (Cloud) | HR mapping retained in Cloud storage; absent from the current employee response DTO and module/Edge views. |
| Device fingerprint (optional) | `devices` | SHA‑256 only; never sent to the Edge. |
| Refresh tokens | `refresh_tokens` | SHA‑256 only; the raw value lives only in the HttpOnly cookie. |
| Password | `user_accounts` | Argon2id, enforced by a CHECK. |
| QR private key | **not stored** | Non-extractable Web Crypto key in the PWA; it never leaves the browser. |
| Emergency tokens | `emergency_tokens` | SHA‑256 only. |
| Audit diffs | `audit_log.changes` | PII values replaced with `***masked***`. |

This follows Vietnam's personal data rules (Nghị định 13/2023/NĐ‑CP and the Personal Data Protection Law, effective 01/01/2026). It applies purpose limitation (the Edge gets only what verification needs), data minimisation, encryption, access control and an audit trail of processing.

### 7.2 Database roles (V004)

| Role | Can | Cannot |
|---|---|---|
| `tmc_user_qr_app` (M1 service) | SELECT/INSERT/UPDATE on M1 tables; DELETE on old outbox rows, expired refresh tokens and idempotency keys | UPDATE/DELETE `audit_log`; DELETE business rows; change reference data |
| `tmc_module_reader` (M2–M5) | SELECT `v_employee_basic`, `v_access_status` | read any table |
| `tmc_edge_sync` | SELECT `v_edge_qr_verification`, `v_edge_emergency_tokens`, `v_edge_events` | read PII; read the raw outbox |
| `tmc_audit_reader` (M4) | SELECT `audit_log` (PII already masked) | read any other table |

Login users are created per environment and inherit one of these roles (see README §6).

### 7.3 Audit guarantees

1. **Complete.** The audit row is in the *same transaction* as the change. If one is missing, both are missing.
2. **Tamper-resistant.** No application role has UPDATE or DELETE on `audit_log`.
3. **Traceable.** `request_id` links each row to the API gateway logs.

### 7.4 Role → permission matrix

| Permission | EMPLOYEE | SUPERVISOR | SECURITY_GUARD | HR_STAFF | SYS_ADMIN | EXECUTIVE |
|---|:-:|:-:|:-:|:-:|:-:|:-:|
| profile:read_self | ✔ | | | | | |
| device:register_self | ✔ | | | | | |
| qr:rotate_self | ✔ | | | | | |
| qr:emergency_self | ✔ | | | | | |
| employee:read | | ✔ | ✔ | ✔ | ✔ | ✔ |
| employee:read_pii | | | | ✔ | | |
| employee:create / update / change_status | | | | ✔ | | |
| employee:access_status | | ✔ | ✔ | ✔ | | |
| account:manage | | | | | ✔ | |
| role:assign | | | | | ✔ | |
| device:revoke, qr:revoke | | | | ✔ | ✔ | |
| audit:read | | | | | ✔ | ✔ |

Every account also holds `EMPLOYEE`, so permissions add up across roles. Scoped grants (for example SUPERVISOR@BD) apply only to resources in that factory.

---

## 8. Consistency, concurrency and synchronisation

| Concern | Mechanism |
|---|---|
| Two HR users edit the same employee | `version` column: `UPDATE … WHERE version = $expected`. Zero rows updated returns HTTP 409. |
| Concurrent writes under READ COMMITTED | Races on business rules (two active keys, two active phones) are stopped by the partial unique indexes and return `23505`. Lost updates are stopped by the `version` check. IDs are generated by the app, so a retried request writes the same rows. |
| Revocation must reach the Edge | Transactional outbox. The relay appends events to the feed under an advisory lock (§4.8); the Edge pulls `after=<feed_seq>` and stores its cursor only after applying the page (at-least-once delivery). |
| Duplicate or out-of-order events at the Edge | The Edge applies an event only if `version` is greater than its local copy (employees), or if the event is more restrictive (credentials: ACTIVE → ROTATED/REVOKED only). The Edge deduplicates by `event_id`. |
| Edge offline for a long time | Events are kept 30 days. If the Edge's cursor is older, the API returns 410 and the Edge downloads a full snapshot from `v_edge_qr_verification`. It also does this nightly as a safety net. |
| Emergency token used twice while both factories are offline | It cannot be prevented offline. UC‑10 returns 0 rows for the second report, and M4 flags it as an anomaly. The risk is small: 72 h window and at most 5 tokens. |

---

## 9. PostgreSQL notes

### 9.1 Design choices

| Choice | Reason |
|---|---|
| `UUID DEFAULT gen_random_uuid()` keys (built into PG13+) | The app can create IDs before writing, so retries are idempotent and the outbox payload can name the row before the INSERT runs. IDs do not reveal how many employees exist. |
| No triggers; the app sets `updated_at = now(), version = version + 1` | All write logic stays in the repository code, where it is reviewed and unit-tested. No behaviour is hidden in the database. |
| Partial unique indexes instead of `DEFERRABLE` constraints | Rules such as "one active key per employee" need a `WHERE`, which only an index allows. The repository orders statements inside the transaction instead (§4.5). |
| `COALESCE(factory_id, zero-uuid)` in `uq_account_roles_active` | Makes a NULL scope (global role) count as a value. PG15+ `NULLS NOT DISTINCT` would also work; the expression keeps the intent visible in the index. |
| Native enums (`CREATE TYPE … AS ENUM`) | Invalid states are rejected by the type. A new value needs `ALTER TYPE … ADD VALUE` in a new migration. |
| Forward-only migrations | PG has no `CREATE TYPE IF NOT EXISTS`, so each file runs exactly once (Flyway / golang-migrate record it). |

### 9.2 Cloud→Edge synchronisation

PostgreSQL 16 supports logical replication, so the report's original plan (publication on the Central DB, subscription on each Edge DB) is technically possible. The design still uses the **transactional outbox and the Edge Sync API** (`/internal/v1/edge/{factory}/snapshot` and `/events`), because:

* Logical replication copies whole rows, PII included. Row filters (`WHERE factory_id = …`) cannot drop columns per subscriber, and a column list applies to every subscriber of the publication.
* Each Edge DB would have to keep the Central table schema, so every Central migration would also become an Edge migration.
* The `v_edge_*` views are the one reviewed place where filtering by factory and removing PII happen. Other modules reuse the same event feed.

### 9.3 Optional PostgreSQL-only extras (not in the scripts)

```sql
-- The application relay prunes published outbox rows after 30 days and updates
-- V006 edge_feed_state.pruned_through in the same transaction. Do not delete
-- published history independently; it would bypass cursor-expiration tracking.
-- Partition audit_log by month once it grows past a few million rows
-- (CREATE TABLE … PARTITION BY RANGE (occurred_at)).
```

---

## 10. How SOLID shows up in the data layer

| Principle | Where |
|---|---|
| **S**ingle Responsibility | Identity (`employees`), authentication (`user_accounts`), authorization (`account_roles`), possession (`devices`) and cryptographic proof (`qr_credentials`) are separate tables. Each has one reason to change: changing the password policy does not touch employee rows, and a lost phone does not touch the account. |
| **O**pen/Closed | Adding a new QR algorithm such as ML‑DSA means adding one enum value, one CHECK and one verifier class. No existing column or query changes. Roles and permissions are data, so a new duty (for example a canteen manager) is an `INSERT`, not a schema change. |
| **L**iskov Substitution | Each `qr_credentials` row satisfies the same contract (`kid`, `public_key`, `token_ttl`, `not_after`, `status`) whatever its algorithm, so the Edge verifier can use any credential through one interface. |
| **I**nterface Segregation | Each consumer gets its own narrow view (§5): the Edge never receives HR fields, and M4 never receives keys. |
| **D**ependency Inversion | Other modules depend on the **view contract** (an abstraction), not on the tables (details). The tables can be refactored freely as long as the views keep their columns. The DB grants in V004 enforce this. |

---

## 11. Indexing and capacity

| Table | Rows (year 1) | Main access path | Index |
|---|---|---|---|
| employees | ~1 500 | by code; by factory + status | UNIQUE code; `ix_employees_factory_status` |
| user_accounts | ~1 500 | login by username | UNIQUE `lower(username)` |
| devices | ~2 000 | active phone of an employee | partial unique indexes |
| qr_credentials | ~6 000 (rotation every 90 days) | by `kid` (Edge); active key of an employee | UNIQUE `key_id`; partial unique on active |
| emergency_tokens | < 20 000 | by hash | UNIQUE `token_hash` |
| audit_log | ~50 000 | by entity, actor or time | 3 indexes |
| outbox_events | < 5 000 live (purged after 30 days) | pending rows; feed by `feed_seq` | partial `ix_outbox_events_pending`; UNIQUE `feed_seq` |
| refresh_tokens | ~3 000 live (purged 1 day after expiry) | by hash; live tokens of a family | UNIQUE `token_hash`; 2 partial indexes |
| idempotency_keys | ~2 000 (24 h) | by (account, key) | PK; `ix_idempotency_keys_expires` for the purge |

The whole M1 schema stays well under 100 MB. Performance at the gate does not depend on this database (ADR 01), so the indexes are chosen for HR and admin queries and for the Edge snapshot, which takes less than a second for 1 400 rows.

---

## 12. Limitations and future work

* `factories` is kept in M1 until M5 is implemented. After that it should move to M5 and be read through a view.
* The cascade rules (§6.2) run in the application. A PL/pgSQL trigger could enforce them in the database, but that would move business logic out of the reviewed repository code.
* Key rotation is triggered by the app or a scheduled job. The DB only enforces `not_after`.
* Retention (for example deleting `audit_log` rows older than 5 years) is not automated yet.
