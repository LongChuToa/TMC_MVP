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
- Use Ed25519 digital signatures to verify QR payload authenticity.
- Support QR credential revocation.
- Apply a fixed 30-second QR validity period.
- Include nonce-based replay detection.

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

- **Database:** PostgreSQL
- **API Style:** RESTful API
- **API Documentation:** OpenAPI
- **QR Digital Signature:** Ed25519

## Architecture

The module consists of the following components:

### Frontend

### Backend

### Database

PostgreSQL is used as the primary relational database for storing employee information, user accounts, roles, permissions, devices, QR credentials, and authentication sessions.

## QR Credential Flow

1. An employee registers a device.
2. The application generates an Ed25519 key pair.
3. The public key is registered with the backend.
4. The application generates a dynamic QR payload containing the employee identifier, key identifier, timestamps, nonce, and digital signature.
5. The QR code is presented for verification.
6. The verification process checks the signature, validity period, and nonce to detect replay attempts.

The QR payload does not contain personal identifiable information (PII).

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
