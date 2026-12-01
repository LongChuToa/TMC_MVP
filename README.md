# User and QR Management Module

This repository contains the **Minimum Viable Product (MVP)** for the User and QR Management Module. It provides core functionalities for managing employees, user accounts, access permissions, devices, and QR credentials.

## Overview

The module is designed to support employee identity and QR-based access management. It provides administrative tools for managing employee information and account permissions, while allowing employees to manage their own information and QR credentials.

The system follows a modular architecture with a RESTful API and PostgreSQL database.

## Key Features

### 1. Employee Management
- Create, view, update, and manage employee records.
- Retrieve employee information with appropriate access permissions.
- Support employee self-service operations.

### 2. Account Management
- Manage user accounts and authentication.
- Support account activation, deactivation, locking, and unlocking.
- Handle login, token refresh, and logout operations.

### 3. Role-Based Access Control (RBAC)
- Assign roles to user accounts.
- Manage effective permissions.
- Restrict access to resources and operations based on permissions.
- Control access to sensitive employee information.

### 4. QR Credential Management
- Register employee devices.
- Generate and manage dynamic QR credentials.
- Register Ed25519 public keys for downstream QR signature verification.
- Support QR credential revocation.
- Apply a fixed 30-second QR validity period.
- Verify scanned QR payloads through M1's gate-scoped interface and atomically reject nonce replay.

### 5. Device Management
- Register and manage employee devices.
- Store device metadata and public keys.
- Support device revocation.

### 6. Security and Auditing
- JWT-based access authentication.
- Refresh token rotation and session management.
- Secure handling of refresh tokens.
- Audit important administrative and account operations.
- Protect sensitive employee information through permission checks.

## Technology Stack

- **Backend:** Go 1.26, Gin
- **Database:** PostgreSQL 16, GORM, pgx
- **Dependency Injection:** Google Wire
- **Logging:** Zerolog
- **Security:** JWT, Argon2id, AES-GCM; Ed25519 public keys for QR
- **API:** REST, OpenAPI 3.0
- **Deployment:** Docker, Docker Compose

## Run the backend locally

`backend/.env` is required and must be prepared manually. If it does not exist, create it using `backend/.env.example` as the template and fill all six secrets: POSTGRES_PASSWORD, DB_PASSWORD, JWT_SECRET_KEY, PII_ENCRYPTION_KEY, PII_INDEX_KEY and SEED_PASSWORD. Keep an existing `.env` with its database instead of replacing its credentials or encryption keys.

The application and database admin passwords must differ and contain 12–1024 characters without surrounding whitespace or line breaks. JWT_SECRET_KEY must contain at least 32 random bytes; the two PII keys must be independent base64-encoded 32-byte values. SEED_PASSWORD must contain 12–1024 characters. The managed database uses the fixed internal connection settings shown in the example. No script generates `.env` for this workflow.

Then start the stack from the repository root:

```powershell
docker compose --env-file backend/.env -f backend/compose.yaml up -d --build --wait
```

The API is available at [http://localhost:5000](http://localhost:5000), or the APP_PORT in `.env`. The stack creates PostgreSQL and its network, applies V001–V007, and seeds the development accounts. It requires no local Go installation or external database. Missing `.env` stops Compose, even with existing configuration volumes or environment variables; invalid/missing secrets stop initialization. Startup never generates replacement secrets.

Log in as `an.nguyen` (SYS_ADMIN), `binh.tran` (HR_STAFF), or `tmc-bd-0412` (EMPLOYEE), using SEED_PASSWORD from `backend/.env`. Secret values are not printed in startup logs. The API connects as limited role `tmc_app`; init derives separate service files from `.env` so the API does not receive the admin password, and PostgreSQL does not receive JWT/PII keys. PostgreSQL is not published to the host. The default CORS origins are localhost and 127.0.0.1 on port 5173.

Keep `backend/.env` and all four project volumes (`pgdata`, `app-config`, `database-config`, `postgres-config`) together. Every startup validates `.env` against the persisted credentials/keys, applies pending migrations and skips completed initial seeding. Replacing secrets without explicit rotation is rejected. `docker compose --env-file backend/.env -f backend/compose.yaml down` preserves the volumes; adding `-v` resets this stack's data, while `.env` remains on the host. Existing manually prepared databases and the integration stack are separate environments; this command does not import them.

The Compose startup order is configuration → PostgreSQL TCP readiness → migration → initial seed → API. Migration filenames and checksums are recorded in `tmc_bootstrap.migrations`; changing an applied migration stops startup. If initialization fails after the seed transaction commits but before its completion marker is saved, the next attempt can rerun that repeatable development seed. The container healthcheck calls `/health/ready` and detects database outages.

## Try the API with Swagger

From the repository root with Docker running:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File backend/integration/prepare.ps1
docker compose --env-file backend/integration/.env -f backend/integration/compose.yaml up -d --build --wait backend swagger
```

Open [Swagger UI](http://localhost:8080) and use the local API server at `http://localhost:5100`. The isolated environment migrates and seeds its own database. Follow [the admin and employee walkthrough](docs/SWAGGER_FLOW.md) for login, permissions, registration and QR credential metadata. Creating a QR image or implementing a validator is outside this backend workflow.

Keep the generated, git-ignored `backend/integration/.env` for later starts; preparation is only needed once.

## Architecture

The module consists of the following components:

### Frontend

The admin portal in `admin/` defaults to the real API, with a same-origin Vite proxy for development and an optional Docker Compose `admin` profile for the built SPA. See [admin setup and validation](admin/README.md) and [the integration log](LOG.md) before starting it.

### Backend

The backend is a Go/Gin modular monolith that exposes REST APIs for employees, accounts, roles, devices and QR credentials. JWT authentication and factory-scoped RBAC protect business operations; changes, audit records and outbox events are committed together.

Code is organized into domain, use case, API delivery and infrastructure layers under `backend/internal/`. `backend/cmd/server/` starts the API and Edge event relay; `backend/cmd/seed-users/` prepares development accounts.

```text
backend/internal/
  config/                    environment configuration
  delivery/api/
    dto/                     public JSON contracts
    handler/                 one handler file per feature
    middleware/              Bearer, CORS, CSRF, mTLS and request context
    request/, response/      shared HTTP parsing and error handling
  domain/                    entities and repository contracts
  usecase/                   feature services, models, ports and shared workflows
  infra/
    postgres/                database connection, transaction and SQL adapters
    security/                password, JWT, opaque token and encryption adapters
    clock/, identifier/      time and UUID adapters
```

Google Wire constructs the server's services, handlers and shared dependencies from `backend/cmd/server/wire.go`. `providers.go` supplies configured security adapters and registers the HTTP routes/TLS listener; `relay.go` runs the Edge publisher. To regenerate the checked-in `wire_gen.go` after changing constructors, run `go generate ./cmd/server` from `backend/`. GORM remains the database connection adapter; repositories execute SQL within the same `database/sql` transaction. Domain entities and HTTP DTOs keep separate contracts.

The API returns QR credential metadata and provides public-key snapshots/events to downstream services. Client applications generate signed QR payloads; M1 verifies signatures, eligibility and atomic nonce replay through its IQrVerification interface or a gate-scoped mTLS adapter.

### Gate verification

M1 exposes `usecase.IQrVerification` to in-process Gate Control and `POST /internal/v1/qr/verify` for trusted remote callers. Configure a TLS listener and `QR_GATE_CLIENTS` URI SAN bindings; an empty allowlist denies all gate callers. The adapter accepts `{qr_payload: string}` and derives factory/gate from the certificate binding. HTTP 200 can carry a denial: only an explicit, scoped, unexpired `allowed=true` decision authorizes entry. PostgreSQL persists nonce claims across instances/restarts for at least 120 seconds. See [the QR contract](docs/QR_CONTRACT.md) and [verification setup](docs/QR_VERIFICATION.md).

This executable verifies against its connected database. Offline Edge deployment, snapshot/event replication, gate hardware, attendance and Employee PWA display remain separate integrations.

### Database

PostgreSQL is used as the primary relational database for storing employee information, user accounts, roles, permissions, devices, QR credentials, and authentication sessions.

## QR Credential Flow

1. An employee registers a device.
2. The application generates an Ed25519 key pair.
3. The public key is registered with the backend.
4. The application generates a dynamic QR payload containing the employee identifier, key identifier, timestamps, nonce, and digital signature.
5. The QR code is presented for verification.
6. M2 calls M1 to verify the signature, current employee/key/device state, factory and validity period, then atomically claim the nonce before returning an explicit access decision. M2 controls the gate and M3 records attendance.

M2 can also call `POST /internal/v1/emergency-tokens/verify` with an issued emergency token. M1 checks its hash, validity and current state, then consumes it atomically with audit/outbox; duplicate presentations cannot grant again. Employee directory queries support `shift_code` alongside factory/status/search and permission scope.

The QR payload does not contain personal identifiable information (PII).

The shared signing bytes, encoding, nonce and lifetime rules are defined in [the QR contract](docs/QR_CONTRACT.md), with a [signed interoperability fixture](docs/contracts/qr-v1-vector.json).

## Authentication

The module uses JWT access tokens and refresh tokens:

- **Access Token:** Valid for 15 minutes.
- **Refresh Token:** Valid for 7 days.
- Refresh token rotation is applied when refreshing an authentication session.
- Refresh token values are stored as hashes in the database.
- Reuse of a rotated refresh token results in revocation of the associated token family.

## API Versioning

The API uses versioned base paths:

| API Scope | Base Path |
|---|---|
| Public API | `/api/v1` |
| Internal API | `/internal/v1` |

Internal APIs are intended for trusted internal services and use mutual TLS (mTLS).

## Project Scope

This repository focuses on the MVP scope of the User and QR Management Module. It establishes the core foundation for employee identity management, account administration, access control, device registration, and QR credential management.

Some integrations and advanced capabilities are reserved for future development phases.

## License

[Specify license]
