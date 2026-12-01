export interface StoredCredentialState {
  employee_id: string; employee_code: string; full_name: string; factory_code: string;
  account_id?: string; username?: string; blocked?: boolean;
  device_id: string; key_id: string; algorithm: string; token_ttl_seconds: number; not_after: string;
}
export interface StoredEmergencyToken {
  id: string; token: string; expires_at?: string; used: boolean; status?: string;
}
export interface PendingOperation {
  id: string; kind: "enroll" | "rotate" | "emergency"; createdAt: number;
  employeeId: string; accountId: string;
  privateKey?: CryptoKey; publicKey?: string; count?: number;
  result?: { key_id: string; device_id?: string } | { tokens: string[] };
}
export interface Vault {
  privateKey: CryptoKey | null; credential: StoredCredentialState | null;
  pending: PendingOperation | null; emergencyTokens: StoredEmergencyToken[]; revision: number;
}
const DB_NAME = "tmc_employee_pwa_db";
const STORE = "vault";
const entries = ["private_key", "credential_meta", "pending", "emergency_tokens", "revision"];
function openDb(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open(DB_NAME, 1);
    request.onupgradeneeded = () => { if (!request.result.objectStoreNames.contains(STORE)) request.result.createObjectStore(STORE); };
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error);
  });
}
async function transaction(change?: (vault: Vault) => Vault): Promise<Vault> {
  const db = await openDb();
  return new Promise((resolve, reject) => {
    const tx = db.transaction(STORE, change ? "readwrite" : "readonly");
    const store = tx.objectStore(STORE);
    const values: unknown[] = [];
    let result: Vault;
    let cause: unknown;
    entries.forEach((key, index) => {
      const request = store.get(key);
      request.onsuccess = () => {
        values[index] = request.result;
        if (index !== entries.length - 1) return;
        try {
          result = { privateKey: values[0] as CryptoKey ?? null, credential: values[1] as StoredCredentialState ?? null, pending: values[2] as PendingOperation ?? null, emergencyTokens: values[3] as StoredEmergencyToken[] ?? [], revision: values[4] as number ?? 0 };
          if (change) {
            result = { ...change(result), revision: result.revision + 1 };
            [result.privateKey, result.credential, result.pending, result.emergencyTokens, result.revision].forEach((value, i) => store.put(value, entries[i]));
          }
        } catch (error) { cause = error; tx.abort(); }
      };
    });
    tx.oncomplete = () => { db.close(); resolve(result); };
    tx.onerror = () => { cause ??= tx.error; };
    tx.onabort = () => { db.close(); reject(cause ?? tx.error ?? new Error("Không thể lưu bộ nhớ thiết bị.")); };
  });
}
export const loadVault = () => transaction();
export const updateVault = (change: (vault: Vault) => Vault) => transaction(change);
export function beginOperation(operation: PendingOperation, revision: number) {
  return updateVault(vault => {
    if (vault.revision !== revision || vault.pending) throw new Error("Thiết bị đã thay đổi ở tab khác. Hãy tải lại dữ liệu.");
    return { ...vault, pending: operation };
  });
}
export function updateOperation(id: string, change: (operation: PendingOperation, vault: Vault) => Vault) {
  return updateVault(vault => {
    if (vault.pending?.id !== id) throw new Error("Thao tác đã thay đổi ở tab khác.");
    return change(vault.pending, vault);
  });
}
export const clearAllVault = () => updateVault(vault => ({ ...vault, privateKey: null, credential: null, pending: null, emergencyTokens: [] }));
// Compatible with the existing v1 key layout.
export const loadDeviceVault = loadVault;
export const saveDeviceVault = (value: { privateKey: CryptoKey; credential: StoredCredentialState }) => updateVault(vault => ({ ...vault, ...value }));
export const loadEmergencyTokens = async () => (await loadVault()).emergencyTokens;
export const saveEmergencyTokens = (tokens: StoredEmergencyToken[]) => updateVault(vault => ({ ...vault, emergencyTokens: tokens }));
