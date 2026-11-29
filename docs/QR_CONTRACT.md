# QR contract v1

## Scope and ownership

The MVP module implements user, account, device and QR credential management. M1 registers public keys, rotates/revokes credentials, issues emergency tokens and exposes snapshots/events for downstream consumers. It does not validate scanned QR codes, verify their signatures or store consumed Dynamic QR nonces. Edge sync APIs are data interfaces, not a QR validator.

The Employee PWA generates and retains the non-exportable Ed25519 private key in IndexedDB, creates/signs/displays QR payloads and refreshes them every 30 seconds. The downstream validator owns signature, time, employee/key binding and replay checks. Those consumer responsibilities are specified here for interoperability; implementing them is outside this module's MVP.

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

The downstream validator must use the registered key and synchronized employee/credential state. Its integration contract requires successful signature verification, employee/key ownership matching, an eligible employee and usable credential, `expires_at - issued_at = 30`, and `issued_at <= validation_time < expires_at`. An expired credential (`validation_time >= not_after`) or an invalidated key cannot authorize entry even if the payload's TTL has not elapsed. This contract grants no additional Dynamic QR clock-skew allowance; the emergency usage report's separate 30-second allowance does not extend QR TTL.

After all checks pass, the validator atomically claims `(key_id, nonce)` before authorizing entry. An already claimed nonce is rejected, including concurrent presentations. Retain that claim for 120 seconds from first successful acceptance, shared by validators in the same validation authority so another worker cannot accept the same QR. Invalid payloads must not consume a nonce. Persistence and recovery of that replay state belong to the validator, outside M1; no M1 nonce table or QR validation route is required.

## Interoperability fixture

[qr-v1-vector.json](contracts/qr-v1-vector.json) supplies the exact signing text and its hexadecimal bytes, a public key, a signed payload and a deterministic private seed for reproduction. The seed and nonce are public fixture data, never production material. The fixture illustrates signature interoperability independently of wall-clock validity; its historical timestamps are not a currently valid access token.

The corresponding API schemas are in [openapi.yaml](openapi.yaml); M1 persistence and downstream data interfaces are described in [API_DB.md](database/API_DB.md) and [DATABASE_DESIGN.md](database/DATABASE_DESIGN.md).
