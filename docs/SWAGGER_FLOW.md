# Swagger: admin → employee → QR credential

The success criterion is receiving QR credential information through the existing API: `device_id`, `key_id`, `algorithm`, `token_ttl_seconds` and `not_after`. A QR image, a signed client payload and gate validation are not required for this backend workflow. There is no QR validation service in this MVP.

## Start the isolated development environment

From the repository root, with Docker running:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File backend/integration/prepare.ps1
docker compose --env-file backend/integration/.env -f backend/integration/compose.yaml up -d --build --wait backend swagger
```

Preparation creates independent random development secrets in git-ignored `backend/integration/.env`. Run it once; keep that file when restarting because the database and encrypted data depend on its keys. Compose creates its own network and named database volume, applies V001–V006 on first initialization, runs the existing application seed, then starts the backend and Swagger. The database has no host port. No existing `tmc-pg` container or database is used.

Open **http://localhost:8080** and select **http://localhost:5100** in Servers. If ports are occupied, prepare with `-ApiPort 5101 -SwaggerPort 8081`, then enter the chosen API port in Swagger. From the container, `backend:5000` is the service address; from the browser, use localhost and the published host port.

The seed command resets passwords and sessions of its ten development identities whenever that service runs. This environment is for disposable test data. The password for all seeded accounts is `SEED_PASSWORD` in your local `.env`; copy it locally into the Swagger password input. No password is committed to the repository or displayed by the scripts.

| Login | Purpose |
|---|---|
| `binh.tran` | HR_STAFF: create, read, update and change employee status; revoke devices/credentials. |
| `an.nguyen` | SYS_ADMIN: manage account roles/unlock, revoke devices/credentials, read audit. Does not have employee:create. |
| `tmc-bd-0412` | Active employee at BD; self-service QR credential APIs. |
| `tmc-la-0001` | Active employee at LA; second identity for isolation checks. |

Use a freshly created employee for the full walkthrough below. Keep login tokens in the current session. After every identity switch, click **Authorize**, remove the old value and paste only the new `access_token`, without `Bearer `. Authorization is not persisted after reloading Swagger.

## HR: create and update an employee

1. Execute `POST /api/v1/auth/login` with `binh.tran` and the local seed password. Copy `access_token` into Authorize.
2. Execute `POST /api/v1/employees` using a fresh `Idempotency-Key`, for example `swagger-create-a-001`. Adapt the example: unique `employee_code` (`TMC-BD-900001`), `factory_code=BD`, `username=swagger.employee.a`, a development password you choose, `full_name`, and `hired_on=2020-01-01`.
3. Save the returned `employee_id`, `account_id`, and quoted `ETag`, for example `"1"`. The response's Links describe the next employee lookup and role grant. Creating an employee also creates its account and global EMPLOYEE role.
4. Execute `GET /api/v1/employees?factory=BD`, then `GET /api/v1/employees/{id}` with the saved employee ID.
5. Execute `PATCH /api/v1/employees/{id}` with body `{"department":"Production"}` and `If-Match` copied exactly from the latest ETag, including quotes. Save the new ETag. Reusing an old version must return 409.

An exact retry of creation with the same Idempotency-Key and body returns the original identity. To create another employee, change the code, username and key. Reusing a key with a different request returns 422.

## System admin: account and role administration

1. Log in as `an.nguyen` and replace the authorized token.
2. Execute `POST /api/v1/accounts/{id}/roles` with the new employee's **account ID**, a fresh Idempotency-Key and `{"role_code":"SUPERVISOR","factory_code":"BD"}`. Save `grant_id`.
3. As the employee, directory reads at BD are now allowed; a detail lookup for an employee at LA returns 403. The pre-existing EMPLOYEE role alone permits self-service, not directory administration.
4. As system admin, execute `DELETE /api/v1/accounts/{id}/roles/{grantId}` to revoke the scoped role. The employee loses those directory permissions immediately.
5. Execute `POST /api/v1/accounts/{id}/unlock` with no body and a fresh Idempotency-Key. Disabled/terminated accounts cannot be unlocked. Use `GET /api/v1/employees/{id}/audit` as system admin to inspect related changes.

## Employee: receive QR credential information

1. Log in with the newly created username/password and replace the authorized token. `/me` always refers to this employee.
2. Generate a fresh public-only registration fixture from `backend/`:

   ```powershell
   go run ./integration/qr/keygen
   ```

   Paste the JSON output into `POST /api/v1/me/devices`; use a new Idempotency-Key. The helper generates a valid Ed25519 public key and discards the private key. It is only for testing credential metadata, not a client capable of signing QR codes. A real PWA must generate and retain its own private key according to [QR_CONTRACT.md](QR_CONTRACT.md).
3. Expect 201 with this response shape (IDs and expiry vary):

   ```json
   {
     "device_id": "<device UUID>",
     "key_id": "<registered key ID>",
     "algorithm": "ED25519",
     "token_ttl_seconds": 30,
     "not_after": "<issuance instant plus 90 days>"
   }
   ```

4. Execute `GET /api/v1/me/qr-credential`. It must return the same key ID, algorithm, TTL and expiry. It returns metadata, not an image, private key, signed token or consumed nonce.
5. To rotate, run the helper again and submit only `{"public_key":"<fresh public key>"}` to `POST /api/v1/me/qr-credential/rotate` with a new Idempotency-Key. Its 200 response contains the new `key_id`; fetch metadata again to obtain its TTL and expiry. A same-key/body retry must return the same rotated key ID.
6. Optionally issue emergency tokens with `POST /api/v1/me/emergency-tokens`, `{"count":2}` and a fresh Idempotency-Key. They are opaque fallback tokens, not Dynamic QR payloads. Do not include their raw values in reports.

The example public key in OpenAPI is valid public fixture data but globally unique in the credential table. For repeatable enrollment and rotation, generate fresh keys rather than repeatedly submitting that fixed example. The optional `fingerprint_hash` is metadata; it is not required for this flow and is not proof of hardware identity.

## Revocation and lifecycle checks

As HR or system admin, `DELETE /api/v1/devices/{id}` with the saved device ID returns 204. The employee's metadata then returns 404. The employee may register a fresh device/key while ACTIVE.

As HR, fetch the current employee ETag before each `POST /api/v1/employees/{id}/status`. Use `{"status":"SUSPENDED","reason":"Swagger lifecycle check"}` plus If-Match and a fresh Idempotency-Key. Self-service metadata is forbidden while suspended. Reactivating with `status=ACTIVE` does not restore revoked keys: metadata remains 404 until re-enrollment. `TERMINATED` additionally requires `terminated_on` and is final; the account can no longer log in or use an existing access token for self-service.

Credential revocation by `POST /api/v1/qr-credentials/{id}/revoke` uses a **credential UUID**, not the display key ID. That UUID is present in the trusted issuance/rotation event payload; metadata does not expose it. Use the returned device ID for the device-revocation walkthrough instead of guessing a credential ID.

## Run automated API integration checks

From the repository root:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File backend/integration/test.ps1
```

This calls the actual API and PostgreSQL, checks Swagger CORS preflight, HR/admin RBAC and factory scope, employee creation/replay, stale updates, role grant/revoke/replay, account unlock, device binding uniqueness, metadata, rotation/replay, emergency issuance/replay, revocation and employee lifecycle/audit. Public boundary checks also cover authentication on every protected public route, malformed input and account lockout/unlock. These tests create fresh employees and terminate them after successful checks; rows and audit remain for inspection. They do not print credentials or token bodies. Failed runs may leave development employees for investigation.

To build/start the isolated stack and test all **25 registered endpoints**, including HTTPS refresh/logout and the five mTLS internal routes:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File backend/integration/full-test.ps1
```

This reuses `integration/.env` (or creates it when absent), reruns development seeding, and runs `go test ./... -count=1 -v` against real PostgreSQL. It creates a temporary CA, server and client certificate, with a separate HTTPS API on port 5101 (`-TlsPort` changes it). Clients verify the server certificate against that CA. Checks include Secure/HttpOnly/SameSite cookies, CSRF rejection, refresh rotation/reuse, logout, internal certificate requirements, snapshot/feed factory isolation, emergency usage/replay and direct credential revocation. The HTTPS container and certificate files are removed afterwards; the HTTP API and database remain running. The shorter `test.ps1` command skips HTTPS/mTLS tests unless their environment is supplied.

`go test ./...` without `TMC_INTEGRATION_URL` skips this external integration flow. To use another isolated development API, set `TMC_INTEGRATION_URL`, `SEED_PASSWORD` and optionally `TMC_SWAGGER_ORIGIN` and run `go test ./integration/qr -count=1 -v` from `backend/`.

Tests of scanned QR expiry, invalid signatures, device/key validation and nonce replay at a gate are outside the current success criterion because no external validator exists. Backend metadata checks must not be reported as those gate tests passing.

## HTTPS and internal interfaces

The provided local demo uses HTTP and Bearer tokens for admin/self-service APIs. Refresh/logout cookie checks require a correctly configured HTTPS environment: the API issues Secure cookies. If demonstrating those, allow the exact HTTPS Swagger origin in `CORS_ALLOWED_ORIGINS`, trust the server certificate in the browser, send credentials and copy `X-CSRF-Token` into the CSRF header as required by OpenAPI. Do not weaken cookie or CSRF protections for the demo.

For internal employee/snapshot/feed APIs, supply `TLS_CERT_FILE`, `TLS_KEY_FILE`, `TLS_CLIENT_CA_FILE` together, mount those files into the API container, and use a client with a trusted client certificate. Plain HTTP must return 403; a forwarded certificate header cannot replace mTLS. A browser must have its client certificate installed to call these routes from Swagger. Internal calls are not needed to receive employee credential metadata.

To stop the development environment while keeping its data and keys:

```powershell
docker compose --env-file backend/integration/.env -f backend/integration/compose.yaml down
```

On later starts, reuse the existing `.env` and the same `up` command. After changing the mounted OpenAPI file, restart the Swagger service to refresh the copy it serves.

Swagger container configuration follows the official [installation](https://swagger.io/docs/open-source-tools/swagger-ui/usage/installation/) and [configuration](https://swagger.io/docs/open-source-tools/swagger-ui/usage/configuration/) documentation.
