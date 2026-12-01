import { ApiError, employeeApi, type EmergencyStatus } from "../api/client";
import { generateEd25519DeviceKeys } from "../crypto/ed25519";
import { beginOperation, loadVault, updateOperation, updateVault, type StoredEmergencyToken, type Vault } from "../storage/indexedDb";

const REPLAY_WINDOW = 24 * 60 * 60 * 1000;
export function usableCredential(vault: Vault, now = Date.now()) {
  const c = vault.credential;
  return Boolean(vault.privateKey && c && !c.blocked && (!vault.pending || vault.pending.kind === "emergency") &&
    c.algorithm === "ED25519" && c.token_ttl_seconds === 30 && Number.isFinite(Date.parse(c.not_after)) && now + 30000 <= Date.parse(c.not_after));
}
async function tokenHash(raw: string) {
  const data = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(raw));
  return [...new Uint8Array(data)].map(b => b.toString(16).padStart(2, "0")).join("");
}
async function reconcile(tokens: StoredEmergencyToken[], status: EmergencyStatus) {
  const metadata = new Map(status.items.map(item => [item.token_hash, item]));
  return Promise.all(tokens.map(async token => {
    const remote = metadata.get(await tokenHash(token.token));
    return { ...token, id: remote?.token_id ?? token.id, expires_at: remote?.expires_at ?? token.expires_at, status: remote?.status ?? "UNKNOWN" };
  }));
}
export async function syncEmergency(): Promise<EmergencyStatus> {
  const vault = await loadVault();
  const status = await employeeApi.emergencyStatus();
  const tokens = await reconcile(vault.emergencyTokens, status);
  await updateVault(current => {
    if (current.revision !== vault.revision) throw new Error("Dữ liệu đã đổi ở tab khác. Hãy đồng bộ lại.");
    return { ...current, emergencyTokens: tokens };
  });
  return status;
}
export async function syncCredential() {
  const vault = await loadVault();
  const principal = employeeApi.current()?.principal;
  if (!principal || !vault.credential || vault.pending) return;
  let metadata;
  try { metadata = await employeeApi.metadata(); }
  catch (error) {
    if (error instanceof ApiError && error.status === 404) {
      await updateVault(current => {
        if (current.revision !== vault.revision) throw new Error("Thiết bị đã thay đổi ở tab khác.");
        return { ...current, credential: { ...current.credential!, blocked: true } };
      });
    }
    throw error;
  }
  if (metadata.key_id !== vault.credential.key_id) {
    await updateVault(current => {
      if (current.revision !== vault.revision) throw new Error("Thiết bị đã thay đổi ở tab khác.");
      return { ...current, credential: { ...current.credential!, blocked: true } };
    });
    throw new Error("Khóa trên server đã thay đổi. Hãy đăng ký lại thiết bị có chủ đích.");
  }
  const stored = vault.credential;
  if (!stored.blocked && stored.account_id === principal.accountId && stored.username === principal.username &&
    stored.not_after === metadata.not_after && stored.algorithm === metadata.algorithm && stored.token_ttl_seconds === metadata.token_ttl_seconds) return;
  await updateVault(current => {
    if (current.revision !== vault.revision) throw new Error("Thiết bị đã thay đổi ở tab khác.");
    return { ...current, credential: { ...current.credential!, ...metadata, account_id: principal.accountId, username: principal.username, blocked: false } };
  });
}

export async function prepareOperation(kind: "enroll" | "rotate" | "emergency", count?: number) {
  const vault = await loadVault();
  const principal = employeeApi.current()?.principal;
  if (!principal) throw new Error("Vui lòng đăng nhập lại.");
  if (vault.credential && vault.credential.employee_id !== principal.employeeId) throw new Error("Tài khoản không khớp thiết bị.");
  const keys = kind === "emergency" ? null : await generateEd25519DeviceKeys();
  return beginOperation({ id: crypto.randomUUID(), kind, createdAt: Date.now(), employeeId: principal.employeeId, accountId: principal.accountId,
    ...(keys ? { privateKey: keys.privateKey, publicKey: keys.publicKeyBase64 } : { count }) }, vault.revision);
}

export async function resumeOperation() {
  let vault = await loadVault();
  let pending = vault.pending;
  const principal = employeeApi.current()?.principal;
  if (!pending) return vault;
  if (!principal || principal.employeeId !== pending.employeeId || principal.accountId !== pending.accountId) throw new Error("Đăng nhập đúng tài khoản để phục hồi thao tác đang chờ.");
  if (!pending.result) {
    // Expired replay keys are treated as new mutations by the server.
    if (Date.now() < pending.createdAt || Date.now() - pending.createdAt >= REPLAY_WINDOW - 60000) throw new Error("Thao tác quá thời hạn phục hồi tự động. Hãy đăng ký lại thiết bị để xác lập khóa mới.");
    let result;
    try {
      result = pending.kind === "enroll" ? await employeeApi.register(pending.publicKey!, pending.id)
        : pending.kind === "rotate" ? await employeeApi.rotate(pending.publicKey!, pending.id)
        : await employeeApi.issue(pending.count!, pending.id);
    } catch (error) {
      // A replay of a committed issue succeeds before checking capacity. A real
      // capacity rejection therefore has not issued this batch.
      if (pending.kind === "emergency" && error instanceof ApiError && error.code === "TOO_MANY_TOKENS") {
        await updateOperation(pending.id, (_, current) => ({ ...current, pending: null }));
      }
      throw error;
    }
    vault = await updateOperation(pending.id, (operation, current) => ({ ...current, pending: { ...operation, result } }));
    pending = vault.pending!;
  }
  const result = pending.result!;
  if (pending.kind === "emergency") {
    if (!("tokens" in result)) throw new Error("Kết quả cấp mã không hợp lệ.");
    const status = await employeeApi.emergencyStatus();
    const merged = [...vault.emergencyTokens];
    for (const raw of result.tokens) if (!merged.some(item => item.token === raw)) merged.push({ id: await tokenHash(raw), token: raw, used: false });
    const tokens = await reconcile(merged, status);
    return updateOperation(pending.id, (_, current) => ({ ...current, emergencyTokens: tokens, pending: null }));
  }
  if (!("key_id" in result) || !pending.privateKey) throw new Error("Thiếu khóa ứng viên để phục hồi.");
  const metadata = await employeeApi.metadata();
  if (metadata.key_id !== result.key_id) throw new Error("Khóa server đã đổi sau thao tác này. Cần đăng ký lại thiết bị; không thể ghép khóa tự động.");
  const profile = await employeeApi.profile();
  if (profile.employee_id !== pending.employeeId) throw new Error("Hồ sơ không khớp thao tác đang chờ.");
  const deviceId = pending.kind === "enroll" ? result.device_id : vault.credential?.device_id;
  if (!deviceId) throw new Error("Không tìm thấy định danh thiết bị.");
  return updateOperation(pending.id, (operation, current) => ({ ...current, privateKey: operation.privateKey!, pending: null, emergencyTokens: [],
    credential: { ...profile, ...metadata, device_id: deviceId, account_id: principal.accountId, username: principal.username, blocked: false } }));
}

export async function vaultLock<T>(operation: () => Promise<T>): Promise<T> {
  if (navigator.locks) return navigator.locks.request("tmc-employee-vault", operation);
  return operation();
}
