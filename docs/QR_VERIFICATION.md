# M1 QR verification

M1 implements `usecase.IQrVerification.Verify`. M2 Gate Control can receive that interface from the server composition root (`Server.QRVerification`) and call it in-process. It accepts `usecase.QRVerificationRequest`: original scanned `RawQR`, trusted `QRGate` (`FactoryCode`, `GateID`), and an optional UUID `RequestID`. Direct callers must establish the gate context themselves. The same service backs `POST /internal/v1/qr/verify`; there is no separate verification policy in the HTTP layer.

## Gate caller configuration

The same interface also provides `VerifyEmergency(model.EmergencyVerificationRequest)`. It receives the original `RawToken` plus trusted gate context and request ID. The corresponding HTTP adapter is `POST /internal/v1/emergency-tokens/verify`, protected by the same mTLS URI SAN bindings.

Configure `TLS_CERT_FILE`, `TLS_KEY_FILE`, `TLS_CLIENT_CA_FILE` and `QR_GATE_CLIENTS`. The listener validates client certificates against the CA. `QR_GATE_CLIENTS` is a JSON array binding URI SAN identities to gate/factory context:

```dotenv
QR_GATE_CLIENTS='[{"uri":"spiffe://tmc/gates/bd-01","factory_code":"BD","gate_id":"bd-01"}]'
```

The client certificate needs the exact URI SAN `spiffe://tmc/gates/bd-01` and client-auth usage. Common names, forwarded certificates and caller-supplied factory/gate headers are not accepted as identities. Exactly one allowlisted URI must match the verified leaf certificate. Empty configuration denies every caller; malformed bindings stop startup. Configuring clients without the TLS listener also stops startup. A gate ID is 1–64 ASCII letters, digits, underscores or hyphens; a factory code is 2–8 uppercase ASCII letters.

`backend/.env` remains mandatory for standalone Compose. Keep the existing secrets; add only the optional TLS/client-binding settings. Both Compose workflows pass these optional settings through. Mount certificates read-only using a local Compose override, for example:

```yaml
services:
  backend:
    volumes:
      - ./certs:/run/tmc/tls:ro
```

Set the three TLS environment paths to files under `/run/tmc/tls`. The certificate directory must be readable by container user 10001. Mounts are deployment-specific; no private keys or CA fixtures belong in git. See the backend README for the base Compose command; add the override with a second `-f` argument. Public API clients still authenticate with JWT; a JWT does not authorize this gate endpoint.

## HTTP contract and decisions

Request body:

```json
{"qr_payload":"<original seven-field JSON text read from the QR>"}
```

Factory and gate are resolved exclusively from the verified certificate binding. An optional `X-Request-Id` must be a UUID; one is generated when omitted. Outer requests reject duplicate/unknown fields, missing/null/non-string payloads, non-JSON content types and bodies beyond the transport limit. Inner QR JSON is limited to 2048 UTF-8 bytes and follows [QR_CONTRACT.md](QR_CONTRACT.md), including duplicate-field and exact integer/encoding checks.

HTTP 200 is a completed verification operation, including denials. The response always contains `allowed`, `reason`, `verification_id`, `request_id`, `factory_code` and `gate_id`. Grants additionally contain the verified `employee_id`, `key_id` and `valid_until`. A grant expires at the earlier of the QR expiry and credential expiry. M2 must check all grant conditions and operate at most once for that decision. Every error, denial, scope mismatch or expired decision must leave the gate closed.

| Reason | Meaning |
| --- | --- |
| `QR_ACCEPTED` | All checks passed and nonce claim committed. |
| `QR_MALFORMED` | Invalid/oversized inner JSON, fields, types or encodings. |
| `QR_INVALID_SIGNATURE` | Ed25519 signature does not match the registered key. |
| `QR_INVALID_LIFETIME` | Signed expiry minus issuance is not exactly 30 seconds. |
| `QR_NOT_YET_VALID` / `QR_EXPIRED` | Payload is outside its validity window. |
| `QR_KEY_UNUSABLE` | Unknown/mismatched/invalidated/expired key, algorithm/TTL or device binding. |
| `EMPLOYEE_NOT_ELIGIBLE` | Employee is not ACTIVE. |
| `FACTORY_NOT_ALLOWED` | Employee's factory differs from trusted gate scope. |
| `QR_REPLAYED` | The key/nonce pair was already claimed. |

Transport errors are 400, caller authorization failures 403 and infrastructure failures 503, using existing shared error responses. A denial omits grant-only fields. Responses are not cached. Operational logs contain decision/request correlation, gate scope and reason, not raw QR, signature, private keys or PII.

## Emergency verification and atomic consumption

Submit `{"token":"<original issued token>"}`; do not submit `token_hash`. A token is canonical unpadded base64url encoding of 32 random bytes (43 characters). M1 computes SHA-256 over the original text, resolves its trusted record and checks ISSUED status, `valid_from <= now < valid_until`, current credential/device ownership and validity, ACTIVE employee, and matching factory. The clock comes from M1; there is no clock-skew allowance.

`EMERGENCY_TOKEN_ACCEPTED` means the transaction committed the token's `ISSUED → USED` transition together with audit and outbox. Its `employee_id`/`key_id` are trusted resolved values. Only one concurrent caller using the same database can consume the token. Denials use `EMERGENCY_TOKEN_MALFORMED`, `EMERGENCY_TOKEN_UNUSABLE`, `EMERGENCY_TOKEN_NOT_YET_VALID`, `EMERGENCY_TOKEN_EXPIRED`, `EMERGENCY_TOKEN_REPLAYED`, or the shared credential/employee/factory refusal reasons. Invalid or denied tokens are not consumed.

The gate decision is valid for at most 30 seconds after acceptance, additionally capped by token and credential expiry. The token itself may have up to 72 hours of lifetime, but an old grant must not be retained for later opening. M2 must act at most once and only while the scoped decision remains valid. Every transport/storage/commit error fails closed.

The central adapter locks employee before token, then conditionally updates only an ISSUED token within its time window. If audit or outbox fails, consumption rolls back. USED state is durable and not a short-lived QR nonce; do not clear it after 120 seconds. A failed gate command or lost response never restores the token. Online verification already records usage: do not report it again as a separate offline usage event. Genuine offline consumption and reconciliation require the Edge work described in [M1_CHECKLIST.md](../M1_CHECKLIST.md).

The existing schema and grants already support this operation; no new migration is required beyond V007. No raw token is stored in the consumption audit/event/log.

## Persistence and concurrency

Apply V007 after V001–V006. Standalone bootstrap applies pending migrations using its checksum ledger; existing integration volumes need the migration applied manually. Never edit old migrations or reset a live volume to add V007. The next migration is V008.

The verifier resolves a credential's owner, locks the employee row and reads current key/device/employee state within a READ COMMITTED transaction. This uses the same lock discipline as credential and employee mutations. It checks signature, exact time window, credential expiry and factory eligibility, then inserts into `user_qr.qr_nonce_claims` with unique `(key_id, nonce)` conflict rejection. Callback/commit errors return no grant. A decision that expires while committing is also refused without releasing the durable claim.

The claim records gate/request/decision correlation and survives process/database restart. The application role can read/insert/delete these housekeeping rows, not update them. A separate cancellable worker removes up to 1000 expired claims each minute, after the fixed 120-second retention window. A delayed cleanup only rejects more conservatively; it does not authorize replay. This short-lived record is not an attendance event or the result of a hardware operation.

An ambiguous timeout or failed gate command never releases a claim. Present a fresh QR. Request `Idempotency-Key` is not a protocol for reusing a grant; gate-level retries require their own exactly-once consumption design in M2.

## Testing

Unit tests consume the independent signed fixture at `docs/contracts/qr-v1-vector.json` using a controlled clock. They cover parser edge cases, signature/binding/time/state decisions and transaction failure. Historical fixture timestamps are never accepted as current production timestamps.

Live tests are opt-in against disposable environments:

- `go test ./integration/qrverification -count=1 -v`: set `TMC_QR_VERIFY_URL`, `TMC_QR_TLS_DIR`, `SEED_PASSWORD`, optionally `TMC_QR_VERIFY_PEER_URL` for a second instance sharing the same database. The TLS directory contains `ca.crt` and `bd`, `la`, `unknown` certificate/key pairs. Bind the BD and LA URI SANs to `bd-01` and `la-01`; the unknown identity must be signed by the CA but not allowlisted. These tests create employee/device fixtures and mutate only that test employee.
- `go test ./internal/infra/postgres -count=1 -v`: set `TMC_QR_TEST_DATABASE_URL` to a disposable, migrated PostgreSQL database with at least one enrolled credential. It verifies rollback, cleanup retention/permissions and cancellation while waiting for an employee mutation lock. Use the limited application login, not a DB admin.

The integration suite generates fresh keys and signed payloads, tests mTLS/scope denials, invalid payloads and signatures, time bounds, one grant among 24 concurrent presentations, rotation, employee eligibility and device revocation. It also checks emergency consumption through two instances and employee shift filtering with factory scope and keyset pagination. PostgreSQL tests inject an outbox failure after token update/audit to verify atomic rollback, then confirm durable USED/audit/event state. Private test keys are generated in memory, not committed. Tests skip when their explicit environment settings are absent.

## Edge and gate integration boundary

This executable uses its connected PostgreSQL database and does not implement an offline Edge runtime or apply snapshot/event replication locally. To run verification offline, compose M1 at the Edge with trusted local state, shared nonce persistence, clock synchronization, synchronization-watermark/freshness policy and recovery. These must be validated before claiming offline availability or instantaneous revocation. Independent offline databases cannot guarantee global replay prevention. M2 gate hardware, M3 attendance, PWA display and end-to-end gate latency remain separate integration work.
