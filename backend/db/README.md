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
│   └── V004__db_roles_and_grants.sql     least-privilege DB roles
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
2. Applies V001–V004 and the seed, and stops at the first error.
3. Runs `tests/verify.sql`.

The same steps by hand:

```bash
docker compose up -d --wait postgres

for f in migrations/V001__create_user_qr_schema.sql \
         migrations/V002__reference_data.sql \
         migrations/V003__interface_views.sql \
         migrations/V004__db_roles_and_grants.sql \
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

`tests/verify.sql` has three parts. Run it with `-e` so that each error appears under its statement.

| Part | Expect |
|---|---|
| A — positive | Each result matches the comment above its query. Row counts: factories 2, employees 10, user_accounts 10, roles 6, permissions 15, role_permissions 24, account_roles 16, devices 7, qr_credentials 8, emergency_tokens 4, audit_log 8, outbox_events 5, refresh_tokens 3, idempotency_keys 1. The Edge snapshot has 3 rows for BD and 2 for LA, all with TTL 30 and a shift code. `may_enter` is true only for the 4 ACTIVE employees that have a key. The RBAC checks return `t, f, t, f, f`. The LA feed after cursor 2 returns feed_seq 3 and 4. |
| B — integrity | **15 errors**, one per statement (B1–B15). Each error names the constraint given in the comment, for example `uq_qr_credentials_one_active`, `fk_qr_credentials_device` or `ck_emergency_tokens_window`. |
| C — privileges | C1, C4, C6, C8 and C10 return counts (10, 10, 5, 4, 8). C2, C3, C5, C7, C9 and C11 fail with *permission denied*. |

If a B statement **succeeds**, a rule is missing. Run `scripts/reset_dev.sql` afterwards, because a passing B statement leaves test data behind.

Last verified on **2026-11-26** with `postgres:16`: every Part A result matched, all 15 B statements failed with the expected constraint, and all C results were as expected.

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

1. **One transaction per use case.** Each one contains the change, an `audit_log` row and an `outbox_events` row (see `queries/repository_queries.sql`).
2. **Optimistic locking.** Every UPDATE of a versioned row has the form `… WHERE id = $1 AND version = $expected`. If 0 rows change, return HTTP 409. This catches lost updates under PostgreSQL's default READ COMMITTED isolation.
3. **Maintain `updated_at` and `version` in every UPDATE** (`SET …, version = version + 1, updated_at = now()`). The schema has no triggers, so all write logic stays in the repository code.
4. **Generate UUIDs in the app.** A retried request then writes the same rows, which keeps it idempotent.
5. **Use the Idempotency-Key pattern (UC-21) for POST requests**, and the refresh-token rotation in UC-18 for `/auth/refresh`.
6. **Never DELETE business rows.** Change their status instead. The DB role does not allow DELETE anyway.
7. **Encrypt PII in the app** (`national_id`). Never write raw values into `audit_log.changes`; write `***masked***`.
8. **Map SQLSTATEs to API errors.** `23505` means conflict, `23514` means validation failed, and `23503` means a missing reference (see the API doc).

## 7. Adding a migration

* Name it `V005__short_description.sql`. Never edit a migration that has already been applied anywhere.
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
