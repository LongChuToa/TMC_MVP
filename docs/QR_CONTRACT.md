# QR contract v1

## Scope and ownership

The MVP module implements user, account, device and QR credential management and verification. M1 registers public keys, rotates/revokes credentials, issues emergency tokens and exposes snapshots/events. Its IQrVerification interface verifies scanned Dynamic QR payloads and atomically records accepted nonces in PostgreSQL; POST /internal/v1/qr/verify is the gate-scoped mTLS adapter. Edge sync APIs remain data interfaces, separate from verification.

The Employee PWA generates and retains the non-exportable Ed25519 private key in IndexedDB, creates/signs/displays QR payloads and refreshes them every 30 seconds. M1 owns signature, time, employee/key binding and replay checks. M2 Gate Control invokes the interface, checks its decision and operates gate hardware; M3 records attendance. Neither PWA display, physical gate control nor attendance processing is implemented by this backend.

## Credential API and lifetimes

| Operation or value | Contract |
|---|---|
| `POST /api/v1/me/devices` | Register/replace the authenticated employee's device and public key; return device ID, key ID, algorithm, QR TTL and credential expiry. |
| `GET /api/v1/me/qr-credential` | Return usable credential metadata; do not generate or return a signed QR. |
| `POST /api/v1/me/qr-credential/rotate` | Register a fresh public key for the active device, invalidate the old key and revoke its emergency tokens; return the new key ID. |
| Algorithm | Ed25519, represented as `ED25519` in API metadata. |
| Public key and optional fingerprint | Canonical standard padded base64 representing exactly 32 bytes. |
| Credential lifetime | Exactly `90 * 24 * 60 * 60` seconds from issuance, including a newly rotated credential. `not_after` is an absolute UTC instant; a calendar-month calculation must not replace this duration. |
| Dynamic QR TTL | Exactly 30 seconds: `expires_at = issued_at + 30`. This is separate from credential expiry. |
| Emergency token lifetime | At most 72 hours, capped by credential expiry; at most five unexpired ISSUED tokens per employee. |

There is no additional backend endpoint that signs or refreshes Dynamic QR payloads. Device binding relies on possession of the private key corresponding to the registered public key. `fingerprint_hash` is optional metadata, not cryptographic proof or a hardware binding.

## Payload and exact signing bytes

The QR contains one UTF-8 JSON object with exactly these seven fields: `version`, `employee_id`, `key_id`, `issued_at`, `expires_at`, `nonce`, `signature`. Duplicate fields, unknown fields and null values are invalid.

| Field | v1 representation |
|---|---|
| `version` | Integer `1`. |
| `employee_id` | UUID string, matching the employee owning `key_id`; preserve its exact characters when constructing the signing input. |
| `key_id` | 8–32 ASCII characters matching `[A-Za-z0-9_-]{8,32}`, as returned by M1. |
| `issued_at`, `expires_at` | Nonnegative Unix seconds, integers no greater than `9007199254740991`; no fractional, exponential or quoted representation. |
| `nonce` | 16 cryptographically random bytes, encoded as canonical unpadded base64url: exactly 22 characters. |
| `signature` | 64 Ed25519 signature bytes, encoded as canonical unpadded base64url: exactly 86 characters. |

Sign the UTF-8 bytes of the following six-field object, excluding `signature`, with this exact field order and punctuation:

```text
{"employee_id":"<employee_id>","expires_at":<expires_at>,"issued_at":<issued_at>,"key_id":"<key_id>","nonce":"<nonce>","version":1}
```

Replace placeholders with validated values. Use minimal base-10 integer digits, no spaces, BOM, newline or trailing bytes. The permitted string characters are ASCII and require no JSON escaping. Preserve string values exactly: do not lowercase, trim or otherwise normalize them. Do not add a hash, prefix, separator or signature field to these signing bytes; use ordinary Ed25519 directly over the defined bytes.

The outer seven-field JSON object's field order and whitespace do not affect the signature. Both consumers must build the exact signing bytes defined above from the validated fields. An arbitrary parse-and-reserialize operation or a JSON library's default object ordering is not the signing contract.

Base64url uses `-` and `_` instead of `+` and `/`, with no `=` padding or whitespace. Decoding must yield the exact specified byte count, and re-encoding must reproduce the input, including canonical unused bits. This differs from the standard padded base64 used for API public keys and emergency-token hashes.

## Nonce and validator integration boundary

The PWA generates a fresh random 128-bit nonce for every newly generated payload, including each refresh. A nonce is public and signed; it is not a device fingerprint, refresh token, emergency token or AES-GCM encryption nonce.

The M1 validator uses the registered key and current employee/credential/device state. Successful verification requires an ACTIVE employee, credential and device, matching device/employee ownership and factory, a valid signature, `expires_at - issued_at = 30`, and `issued_at <= validation_time < expires_at`. An expired credential (`validation_time >= not_after`) or an invalidated key cannot authorize entry even if the payload's TTL has not elapsed. This contract grants no additional Dynamic QR clock-skew allowance; the emergency usage report's separate 30-second allowance does not extend QR TTL.

After all checks pass, M1 atomically claims `(key_id, nonce)` before authorizing entry. An already claimed nonce is rejected, including concurrent presentations. PostgreSQL table `user_qr.qr_nonce_claims` (V007) retains the claim for at least 120 seconds from acceptance, shared by instances using that database and preserved across restart. Employee-row locks serialize verification with rotation/revocation/status mutations. Invalid payloads do not consume a nonce. A maintenance worker removes expired claims in bounded batches each minute; delayed cleanup is conservative. The claim itself is also a short-lived acceptance record; it is not an attendance event. Operational decision logs contain correlation, gate and reason fields, never the raw QR.

## Calling M1 from Gate Control

In-process M2 receives `usecase.IQrVerification` from the composition root. Its `Verify` request contains the original scanned string, trusted factory/gate context and an optional UUID request ID. Direct callers must establish that context themselves; arbitrary request data is not trusted authorization. The HTTP adapter accepts only `{qr_payload: string}` at `POST /internal/v1/qr/verify`. It resolves scope from exactly one allowlisted URI SAN in a verified client certificate, using `QR_GATE_CLIENTS`; an empty allowlist denies access. Forwarded certificate/factory/gate headers are ignored. The clock comes from M1, not from caller-supplied validation time.

A transport-valid request returns HTTP 200 with `allowed`, `reason`, `verification_id`, `request_id`, `factory_code` and `gate_id`. Only grants add `employee_id`, `key_id` and `valid_until` (the earlier of payload and credential expiry). M2 must check explicit acceptance, scope and expiry before opening, and must never reuse one decision to open again. Invalid transport JSON returns 400, unauthorized callers 403 and infrastructure errors 503; errors never authorize entry. Inner QR validation failures are denial decisions. Reasons are defined in OpenAPI, including malformed, invalid signature/lifetime, future/expired, unusable key, ineligible employee, wrong factory and replay.

A lost response or failed gate command does not undo a committed nonce claim. Use a fresh QR after an ambiguous timeout; replaying a request or an Idempotency-Key does not produce another grant. A gate-level retry protocol would require a separate decision-consumption design in M2.

## Emergency token verification

M1 also exposes `IQrVerification.VerifyEmergency` and `POST /internal/v1/emergency-tokens/verify`. Submit only the original issued token in `{token: string}`. M1 validates its canonical 32-byte base64url encoding, computes SHA-256 over the token text and resolves state from storage. It does not accept a caller-supplied hash or employee/factory identity as proof of possession.

Acceptance requires ISSUED state, `valid_from <= now < valid_until`, an ACTIVE/unexpired credential and owned ACTIVE device, an ACTIVE employee and matching trusted factory. The employee is locked before the token. A conditional transition to USED, audit and `EmergencyTokenUsed` event commit atomically; failures never return a grant and invalid tokens do not consume state. USED tokens remain unusable across restart and are not pruned like the 120-second QR nonce cache.

A well-formed request returns the same scoped decision shape as Dynamic QR; success reason is `EMERGENCY_TOKEN_ACCEPTED`. The decision expires at the earliest of 30 seconds after acceptance, token expiry and credential expiry; M2 may act at most once. Malformed, unknown/revoked, future, expired and used tokens have distinct refusal reasons in OpenAPI. The endpoint uses the same gate-bound mTLS identity configuration. Every storage/commit failure fails closed. Online consumption already records the use and must not be re-submitted as an independent offline report. Edge-local hash/consumption storage and offline sync remain separate integration work.

## Deployment boundary

The current executable verifies against its connected PostgreSQL database. Offline Edge use requires deploying the M1 verifier with local trusted state, a shared nonce store for that authority, synchronized clock, snapshot/event application, freshness policy and recovery. These Edge runtime/replication features are not implemented here. Independent offline databases do not provide a global nonce namespace or instantaneous revocation across factories. Gate/attendance integration and end-to-end latency still need separate validation.

## Interoperability fixture

[qr-v1-vector.json](contracts/qr-v1-vector.json) supplies the exact signing text and its hexadecimal bytes, a public key, a signed payload and a deterministic private seed for reproduction. The seed and nonce are public fixture data, never production material. The fixture illustrates signature interoperability independently of wall-clock validity; its historical timestamps are not a currently valid access token.

The corresponding API schemas are in [openapi.yaml](openapi.yaml); M1 persistence and downstream data interfaces are described in [API_DB.md](database/API_DB.md) and [DATABASE_DESIGN.md](database/DATABASE_DESIGN.md).
