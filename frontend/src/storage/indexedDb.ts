const DB_NAME = "tmc_employee_pwa_db";
const DB_VERSION = 1;
const STORE_NAME = "vault";

export interface StoredCredentialState {
  employee_id: string;
  employee_code: string;
  full_name: string;
  factory_code: string;
  device_id: string;
  key_id: string;
  algorithm: string;
  token_ttl_seconds: number;
  not_after: string;
}

export interface StoredEmergencyToken {
  id: string;
  token: string;
  expires_at?: string;
  used: boolean;
}

function openDb(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(DB_NAME, DB_VERSION);
    req.onupgradeneeded = () => {
      const db = req.result;
      if (!db.objectStoreNames.contains(STORE_NAME)) {
        db.createObjectStore(STORE_NAME);
      }
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error);
  });
}

async function idbGet<T>(key: string): Promise<T | null> {
  const db = await openDb();
  return new Promise((resolve, reject) => {
    const tx = db.transaction(STORE_NAME, "readonly");
    const req = tx.objectStore(STORE_NAME).get(key);
    req.onsuccess = () => resolve((req.result as T) ?? null);
    req.onerror = () => reject(req.error);
  });
}

async function idbSet(key: string, value: unknown): Promise<void> {
  const db = await openDb();
  return new Promise((resolve, reject) => {
    const tx = db.transaction(STORE_NAME, "readwrite");
    tx.objectStore(STORE_NAME).put(value, key);
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error);
  });
}

export async function saveDeviceVault(params: {
  privateKey: CryptoKey;
  credential: StoredCredentialState;
}): Promise<void> {
  await idbSet("private_key", params.privateKey);
  await idbSet("credential_meta", params.credential);
}

export async function loadDeviceVault(): Promise<{
  privateKey: CryptoKey | null;
  credential: StoredCredentialState | null;
}> {
  const [privateKey, credential] = await Promise.all([
    idbGet<CryptoKey>("private_key"),
    idbGet<StoredCredentialState>("credential_meta")
  ]);
  return { privateKey, credential };
}

export async function saveEmergencyTokens(tokens: StoredEmergencyToken[]): Promise<void> {
  await idbSet("emergency_tokens", tokens.slice(0, 5));
}

export async function loadEmergencyTokens(): Promise<StoredEmergencyToken[]> {
  return (await idbGet<StoredEmergencyToken[]>("emergency_tokens")) ?? [];
}

export async function clearAllVault(): Promise<void> {
  const db = await openDb();
  return new Promise((resolve, reject) => {
    const tx = db.transaction(STORE_NAME, "readwrite");
    tx.objectStore(STORE_NAME).clear();
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error);
  });
}
