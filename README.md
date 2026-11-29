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
- Specify the nonce contract for downstream replay detection.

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

## Try the API with Swagger

From the repository root with Docker running:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File backend/integration/prepare.ps1
docker compose --env-file backend/integration/.env -f backend/integration/compose.yaml up -d --build --wait backend swagger
```

Open [Swagger UI](http://localhost:8080) and use the local API server at `http://localhost:5100`. The isolated environment migrates and seeds its own database. Follow [the admin and employee walkthrough](docs/SWAGGER_FLOW.md) for login, permissions, registration and QR credential metadata. Creating a QR image or implementing a validator is outside this backend workflow.

Run its API integration checks with `powershell -NoProfile -ExecutionPolicy Bypass -File backend/integration/test.ps1`. Keep the generated, git-ignored `backend/integration/.env` for later starts; preparation is only needed once.

## Architecture

The module consists of the following components:

### Frontend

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

Run all API integration checks, including HTTPS sessions and internal mTLS, with `powershell -NoProfile -ExecutionPolicy Bypass -File backend/integration/full-test.ps1` from the repository root. The runner builds the current source and prepares the isolated development database.

The API returns QR credential metadata and provides public-key snapshots/events to downstream services. Client applications generate signed QR payloads, and an external validator handles verification and nonce replay checks.

### Database

PostgreSQL is used as the primary relational database for storing employee information, user accounts, roles, permissions, devices, QR credentials, and authentication sessions.

## QR Credential Flow

1. An employee registers a device.
2. The application generates an Ed25519 key pair.
3. The public key is registered with the backend.
4. The application generates a dynamic QR payload containing the employee identifier, key identifier, timestamps, nonce, and digital signature.
5. The QR code is presented for verification.
6. A downstream validator checks the signature, validity period, and nonce to detect replay attempts; validation is outside this module's MVP.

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
