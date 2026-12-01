import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { loadModule } from "./modules.mjs";

test("QR signing follows the public fixture and 30-second contract without a debug UI", async () => {
  const signing = await loadModule("../src/crypto/ed25519.ts");
  const fixture = JSON.parse(await readFile(new URL("../../docs/contracts/qr-v1-vector.json", import.meta.url), "utf8"));
  assert.equal(signing.buildCanonicalSigningInput(fixture.payload), fixture.signing_input_utf8);
  const keys = await signing.generateEd25519DeviceKeys();
  assert.equal(keys.privateKey.extractable, false);
  const payload = await signing.signDynamicQr({ privateKey: keys.privateKey, employee_id: fixture.payload.employee_id, key_id: fixture.payload.key_id });
  assert.equal(payload.expires_at - payload.issued_at, 30);
  assert.equal(Buffer.from(payload.nonce, "base64url").length, 16);
  assert.equal(Buffer.from(payload.signature, "base64url").length, 64);
  const publicKey = await crypto.subtle.importKey("raw", Buffer.from(keys.publicKeyBase64, "base64"), "Ed25519", false, ["verify"]);
  assert.equal(await crypto.subtle.verify("Ed25519", publicKey, Buffer.from(payload.signature, "base64url"), new TextEncoder().encode(signing.buildCanonicalSigningInput(payload))), true);
});

test("QR eligibility rejects expired, malformed, blocked and unresolved key operations", async () => {
  const { usableCredential } = await loadModule("../src/app/operations.ts");
  const now = 1796000000000;
  const vault = { privateKey: {}, pending: null, credential: { algorithm: "ED25519", token_ttl_seconds: 30, not_after: new Date(now + 60000).toISOString() } };
  assert.equal(usableCredential(vault, now), true);
  for (const not_after of ["invalid", new Date(now - 1).toISOString(), new Date(now + 29999).toISOString()]) assert.equal(usableCredential({ ...vault, credential: { ...vault.credential, not_after } }, now), false);
  assert.equal(usableCredential({ ...vault, credential: { ...vault.credential, blocked: true } }, now), false);
  assert.equal(usableCredential({ ...vault, pending: { kind: "rotate" } }, now), false);
  assert.equal(usableCredential({ ...vault, pending: { kind: "emergency" } }, now), true);
  assert.equal(usableCredential({ ...vault, credential: { ...vault.credential, token_ttl_seconds: 60 } }, now), false);
});
