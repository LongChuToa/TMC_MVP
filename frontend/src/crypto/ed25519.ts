export interface DynamicQrPayload {
  version: 1;
  employee_id: string;
  key_id: string;
  issued_at: number;
  expires_at: number;
  nonce: string;
  signature: string;
}

function bytesToBase64(bytes: Uint8Array): string {
  let bin = "";
  for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i]);
  return btoa(bin);
}

function bytesToBase64UrlUnpadded(bytes: Uint8Array): string {
  return bytesToBase64(bytes).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/g, "");
}

export async function generateEd25519DeviceKeys(): Promise<{
  privateKey: CryptoKey;
  publicKeyBase64: string;
}> {
  const keyPair = (await crypto.subtle.generateKey(
    { name: "Ed25519" },
    false,
    ["sign", "verify"]
  )) as CryptoKeyPair;

  const rawPublic = new Uint8Array(await crypto.subtle.exportKey("raw", keyPair.publicKey));
  if (rawPublic.length !== 32) {
    throw new Error("Public key Ed25519 phải dài đúng 32 bytes.");
  }

  return {
    privateKey: keyPair.privateKey,
    publicKeyBase64: bytesToBase64(rawPublic)
  };
}

export function buildCanonicalSigningInput(params: {
  employee_id: string;
  expires_at: number;
  issued_at: number;
  key_id: string;
  nonce: string;
}): string {
  return `{"employee_id":"${params.employee_id}","expires_at":${params.expires_at},"issued_at":${params.issued_at},"key_id":"${params.key_id}","nonce":"${params.nonce}","version":1}`;
}

export async function signDynamicQr(params: {
  privateKey: CryptoKey;
  employee_id: string;
  key_id: string;
  ttlSeconds?: number;
}): Promise<DynamicQrPayload> {
  const ttl = params.ttlSeconds ?? 30;
  const issued_at = Math.floor(Date.now() / 1000);
  const expires_at = issued_at + ttl;

  const nonceBytes = new Uint8Array(16);
  crypto.getRandomValues(nonceBytes);
  const nonce = bytesToBase64UrlUnpadded(nonceBytes);

  const signingText = buildCanonicalSigningInput({
    employee_id: params.employee_id,
    expires_at,
    issued_at,
    key_id: params.key_id,
    nonce
  });

  const signingBytes = new TextEncoder().encode(signingText);
  const sigBuffer = await crypto.subtle.sign({ name: "Ed25519" }, params.privateKey, signingBytes);
  const signature = bytesToBase64UrlUnpadded(new Uint8Array(sigBuffer));

  return {
    version: 1,
    employee_id: params.employee_id,
    key_id: params.key_id,
    issued_at,
    expires_at,
    nonce,
    signature
  };
}
