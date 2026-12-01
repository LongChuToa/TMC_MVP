# M1 User & QR Management — Database (PostgreSQL 16)

Database implementation for module **M1 – Quản lý Người dùng và Mã QR** of the TMC QR Attendance & Access Control System (CO3017, Milestone 2).

| Read this | For |
|---|---|
| [docs/database/DATABASE_DESIGN.md](../../docs/database/DATABASE_DESIGN.md) | ERD, data dictionary, lifecycles, security, PostgreSQL notes, SOLID mapping (for the report) |
| [docs/database/API_DB.md](../../docs/database/API_DB.md) | REST endpoints, error codes, repository interfaces |
| this file | How to create, seed, test and reset the database |

## 1. Layout

```
backend/db/
├── compose.yaml                        PostgreSQL 16 container (dev)
├── migrations/                         run once each, in order
│   ├── V001__create_user_qr_schema.sql   schema, enums, 14 tables, indexes, comments
│   ├── V002__reference_data.sql          factories, 6 roles, 15 permissions, matrix (idempotent)
│   ├── V003__interface_views.sql         6 views = the only things other modules may read
│   ├── V004__db_roles_and_grants.sql     least-privilege DB roles
│   ├── V005__align_credential_device_views.sql shared credential/device eligibility
│   ├── V006__edge_feed_retention.sql     Edge retention watermark and usage-report deduplication
│   └── V007__qr_verification_nonces.sql  durable atomic QR nonce claims
├── seed/sample_data.sql                10 employees covering every status/edge case (dev/test only)
├── queries/repository_queries.sql      parameterised SQL per use case UC-01..UC-21
├── tests/verify.sql                    expected results + statements that MUST fail
├── scripts/setup.sh                    start container, migrate, seed, verify (one command)
└── scripts/reset_dev.sql               drop everything (dev only)
```

## 2. Requirements

* Docker with the `postgres:16` image.
* No local `psql` is needed: every command runs the client inside the container.
* Port **5432** must be free. If another Postgres container uses it, stop that container or change the left side of `ports` in `compose.yaml` (for example `"5433:5432"`).

## 3. Quick start

From the `backend/db/` folder:

```bash
./scripts/setup.sh
```

The script does the following:

1. Starts the `tmc-pg` container and waits until it is healthy.
2. Applies V001–V007 and the legacy SQL fixture, and stops at the first error.
3. Runs `tests/verify.sql`.

The same steps by hand:

```bash
docker compose up -d --wait postgres

for f in migrations/V001__create_user_qr_schema.sql \
         migrations/V002__reference_data.sql \
         migrations/V003__interface_views.sql \
         migrations/V004__db_roles_and_grants.sql \
         migrations/V005__align_credential_device_views.sql \
         migrations/V006__edge_feed_retention.sql \
         migrations/V007__qr_verification_nonces.sql \
         seed/sample_data.sql; do
  echo ">> $f"
  docker exec -i tmc-pg psql -U postgres -d tmc -v ON_ERROR_STOP=1 -q -f "/work/$f" || break
done

# verification (continues on error on purpose — Part B/C must show ERROR lines)
docker exec -i tmc-pg psql -U postgres -d tmc -e -f /work/tests/verify.sql
```

Open an interactive shell:

```bash
docker exec -it tmc-pg psql -U postgres -d tmc
tmc=# SET search_path = user_qr;
tmc=# \dt          -- tables
tmc=# \dv          -- views
```

GUI clients (DBeaver, pgAdmin, DataGrip) connect with `postgresql://postgres:postgres@localhost:5432/tmc`.

## 4. What a successful run looks like

`tests/verify.sql` has three parts. Run it with `-e` so that each error appears under its statement. Its exact counts describe the legacy SQL fixture, before running the application seed below. Application seeding changes audit/outbox counts, versions and session states.

| Part | Expect |
|---|---|
| A — positive | Each result matches the comment above its query. Row counts: factories 2, employees 10, user_accounts 10, roles 6, permissions 15, role_permissions 24, account_roles 16, devices 7, qr_credentials 8, emergency_tokens 4, audit_log 8, outbox_events 5, refresh_tokens 3, idempotency_keys 1. The Edge snapshot has 3 rows for BD and 2 for LA, all with TTL 30 and a shift code. `may_enter` is true only for the 4 ACTIVE employees that have a key. The RBAC checks return `t, f, t, f, f`. The LA feed after cursor 2 returns feed_seq 3 and 4. |
| B — integrity | **15 errors**, one per statement (B1–B15). Each error names the constraint given in the comment, for example `uq_qr_credentials_one_active`, `fk_qr_credentials_device` or `ck_emergency_tokens_window`. |
| C — privileges | C1, C4, C6, C8 and C10 return counts (10, 10, 5, 4, 8). C2, C3, C5, C7, C9 and C11 fail with *permission denied*. |

If a B statement **succeeds**, a rule is missing. Run `scripts/reset_dev.sql` afterwards, because a passing B statement leaves test data behind.

The V001–V004 SQL fixture was last verified on **2026-11-26** with `postgres:16`: every Part A result matched, all 15 B statements failed with the expected constraint, and all C results were as expected. V005 and the application seed have not been executed or tested in this change.

### Application seed with real adapters

The SQL fixture deliberately contains placeholder password hashes and synthetic national-ID ciphertext. To prepare usable User Management accounts, use the separate command in `backend/cmd/seed-users` after all migrations V001–V007 have been applied. The command also works without loading `sample_data.sql`: apply V001–V007, including the V002 reference data, then run the application seed. V006 creates the retention watermark and usage-report tables required by the Edge APIs and relay.

Before invoking the command, supply the existing database connection settings (`DATABASE_URL` or `DB_*`) and `PII_ENCRYPTION_KEY` / `PII_INDEX_KEY` from the environment or the existing `backend/.env` mechanism. Each PII key must be a base64-encoded 32-byte value, and the two keys must differ. Supply `SEED_PASSWORD` externally: 12–1024 characters, with no built-in default. It is used for the ten development accounts and is never printed. The seed does not generate keys or require a JWT; API login later requires a valid `JWT_SECRET_KEY` of at least 32 bytes. Keep using the existing `.env.example` for configuration names.

When explicitly requested, invoke from `backend/`:

```bash
go run ./cmd/seed-users
```

The command composes the existing PostgreSQL UnitOfWork, Argon2id password adapter, AES-GCM national-ID adapter with HMAC blind index, UUID adapter and clock. The use case depends only on application ports and domain types. Fixture values belong to the command; there is no SQL or framework dependency in the use case.

It prepares the same ten employee codes/usernames as the SQL fixture, with global EMPLOYEE grants and the listed administrative/scoped roles. The ON_LEAVE account is LOCKED for 15 minutes with five failures; SUSPENDED retains its existing permission mechanism; TERMINATED remains DISABLED with grants, sessions, devices, credentials and emergency tokens revoked. Synthetic national-ID values for the two fixture identities are encrypted with the real adapter. Employee/account IDs are preserved when matching existing fixture rows; new identities receive application-generated UUIDs. A conflicting employee factory, HR identity, hire date or account username aborts the transaction instead of replacing an unrelated identity. An existing TERMINATED employee is never rewritten or reactivated.

Each invocation resets fixture passwords, re-encrypts mutable fixture national IDs, updates mutable profile/account versions and revokes old refresh sessions. Live matching role grants are reused; historical revoked grants are retained. All writes, masked audit entries and outbox events commit in one transaction or roll back together. This is repeatable fixture preparation, not a no-op on subsequent runs.

The command does not migrate the database, start a server, create devices/QR keypairs, or seed the remaining QR/Edge scenarios. Use the legacy SQL fixture for those database-only scenarios. The command is not wired into API startup or `setup.sh` and has not been run as part of this change.

### QR verification nonce storage (V007)

`user_qr.qr_nonce_claims` has a unique `(key_id, nonce)` namespace per database, plus decision/request/gate correlation and a fixed 120-second retention window. The application role can SELECT, INSERT and DELETE, not UPDATE. The verifier inserts with conflict rejection; status/credential mutations and verification serialize on the employee row. A cancellable maintenance worker prunes at most 1000 expired claims per minute per instance. No business rows are deleted. All validators within an authority must share this durable store; a DB outage fails closed.

For an existing integration volume apply V007 manually as the admin, or let the standalone Compose migration ledger apply it at next startup. Never reset an existing volume to add a migration.

## 5. Application users

The V004 roles are NOLOGIN groups. Create one login user per environment, and never put passwords in git:

```sql
CREATE USER m1_service WITH PASSWORD '<from secret manager>';
GRANT tmc_user_qr_app TO m1_service;

CREATE USER edge_sync_api WITH PASSWORD '<…>';
GRANT tmc_edge_sync TO edge_sync_api;

CREATE USER reporting_module WITH PASSWORD '<…>';
GRANT tmc_module_reader, tmc_audit_reader TO reporting_module;
```

Connection string for the service:

```
postgresql://m1_service:<pwd>@localhost:5432/tmc?options=-csearch_path%3Duser_qr
```

## 6. Rules for application code

1. **One transaction per use case.** Employee/credential mutations contain the change, an `audit_log` row and an `outbox_events` row (see `queries/repository_queries.sql`). QR verification uses its own transaction: lock current employee state, validate credential/device, and insert a durable nonce claim/acceptance record. It emits an operational decision log, not an attendance or employee-change event.
2. **Optimistic locking.** Every UPDATE of a versioned row has the form `… WHERE id = $1 AND version = $expected`. If 0 rows change, return HTTP 409. This catches lost updates under PostgreSQL's default READ COMMITTED isolation.
3. **Maintain `updated_at` and `version` in every UPDATE** (`SET …, version = version + 1, updated_at = now()`). The schema has no triggers, so all write logic stays in the repository code.
4. **Generate UUIDs in the app.** A retried request then writes the same rows, which keeps it idempotent.
5. **Use the Idempotency-Key pattern (UC-21) for POST requests**, and the refresh-token rotation in UC-18 for `/auth/refresh`.
6. **Never DELETE business rows.** Change their status instead. DELETE is granted only for approved housekeeping tables, including expired QR nonce claims.
7. **Encrypt PII in the app** (`national_id`). Never write raw values into `audit_log.changes`; write `***masked***`.
8. **Map SQLSTATEs to API errors.** `23505` means conflict, `23514` means validation failed, and `23503` means a missing reference (see the API doc).

## 7. Adding a migration

* V007 already exists. Name the next migration `V008__short_description.sql`. Never edit a migration that has already been applied anywhere.
* Add the new file to the ordered migration list in `scripts/setup.sh` and the manual instructions above. The integration Compose workflow initializes migrations only on a new PostgreSQL volume; apply new migrations explicitly to an existing database.
* Keep migrations forward-only. PostgreSQL has no `CREATE TYPE IF NOT EXISTS`, so each file runs exactly once.
* For a real deployment, use a migration tool that records which versions ran. Flyway already matches the `V001__…` naming; golang-migrate also works.

## 8. Reset

Drop the schema and roles, then run `./scripts/setup.sh` again:

```bash
docker exec -i tmc-pg psql -U postgres -d tmc -f /work/scripts/reset_dev.sql
```

To remove the container and its data volume completely, run `docker compose down -v`.

## 9. Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `Bind for 0.0.0.0:5432 failed: port is already allocated` | Another Postgres is running. Stop it, or map another host port (§2). |
| `type "employee_status" already exists` / `schema "user_qr" already exists` | V001 was already applied. Run the reset (§8) first. |
| `role "tmc_user_qr_app" already exists` | Roles belong to the whole server, so they survive dropping the schema. `scripts/reset_dev.sql` drops them too. |
| Times show in UTC | Columns are `TIMESTAMPTZ`. Set the session time zone: `SET TIME ZONE 'Asia/Ho_Chi_Minh';` (the container already sets `TZ`). |

## 10. Diagrams for the LaTeX report

The diagrams in the design doc are Mermaid: an ERD, two state machines and a sequence diagram. GitHub and the VS Code *Markdown Preview Mermaid* extension render them directly. To get PNG or SVG files for the report, paste each block into <https://mermaid.live> and export it, or use `npx @mermaid-js/mermaid-cli -i in.mmd -o out.png`.
