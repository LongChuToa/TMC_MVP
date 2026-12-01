import { useCallback, useEffect, useRef, useState } from "react";
import { ApiError, employeeApi, type EmergencyStatus } from "../api/client";
import { clearAllVault, loadVault, updateVault, type Vault } from "../storage/indexedDb";
import { prepareOperation, resumeOperation, syncCredential, syncEmergency, vaultLock } from "./operations";

const empty: Vault = { privateKey: null, credential: null, pending: null, emergencyTokens: [], revision: 0 };
export function useEmployee() {
  const [vault, setVault] = useState(empty);
  const [session, setSession] = useState(employeeApi.current());
  const [online, setOnline] = useState(navigator.onLine);
  const [booting, setBooting] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [status, setStatus] = useState<EmergencyStatus | null>(null);
  const [localLocked, setLocalLocked] = useState(false);
  const running = useRef(false);
  const channel = useRef<BroadcastChannel | null>(null);
  const reload = useCallback(async () => {
    const current = await loadVault();
    employeeApi.bindEmployee(current.credential?.employee_id ?? current.pending?.employeeId ?? null);
    const principal = employeeApi.current()?.principal;
    if (principal && ((current.credential && current.credential.employee_id !== principal.employeeId) || (current.pending && current.pending.employeeId !== principal.employeeId))) employeeApi.forget();
    setVault(previous => previous.revision === current.revision && previous.credential?.key_id === current.credential?.key_id && previous.pending?.id === current.pending?.id ? previous : current);
    return current;
  }, []);
  useEffect(() => {
    let active = true;
    const unsubscribe = employeeApi.subscribe(value => { if (active) setSession(value); });
    const reconcile = () => vaultLock(async () => {
      const current = await loadVault();
      if (!active) return;
      employeeApi.bindEmployee(current.credential?.employee_id ?? current.pending?.employeeId ?? null);
      setVault(previous => previous.revision === current.revision && previous.credential?.key_id === current.credential?.key_id && previous.pending?.id === current.pending?.id ? previous : current);
      setUsername(value => value || current.credential?.username || "");
      if (navigator.onLine) {
        try {
          if (!employeeApi.current()) await employeeApi.refresh();
          if (current.pending) await resumeOperation();
          else if (current.credential) await syncCredential();
        } catch (cause) {
          if (active && !(cause instanceof ApiError && cause.status === 401)) setError(cause instanceof Error ? cause.message : "Không thể đồng bộ phiên.");
        }
      }
      if (active) await reload();
    }).catch(cause => { if (active) setError(String(cause)); }).finally(() => { if (active) setBooting(false); });
    void reconcile();
    const network = () => { setOnline(navigator.onLine); if (navigator.onLine) void reconcile(); };
    const visible = () => { if (document.visibilityState === "visible") void reconcile(); };
    const changed = () => { void reload().catch(cause => setError(String(cause))); setStatus(null); };
    channel.current = typeof BroadcastChannel === "undefined" ? null : new BroadcastChannel("tmc-employee-vault");
    if (channel.current) channel.current.onmessage = changed;
    window.addEventListener("online", network); window.addEventListener("offline", network);
    document.addEventListener("visibilitychange", visible);
    return () => {
      active = false; unsubscribe(); channel.current?.close(); channel.current = null;
      window.removeEventListener("online", network); window.removeEventListener("offline", network);
      document.removeEventListener("visibilitychange", visible);
    };
  }, [reload]);
  useEffect(() => {
    if (!session || !online) return;
    const timer = window.setTimeout(() => { void employeeApi.refresh().catch(cause => setError(cause instanceof Error ? cause.message : "Không thể gia hạn phiên.")); }, Math.max(1000, (session.expires_in - 30) * 1000));
    return () => clearTimeout(timer);
  }, [session, online]);

  async function action(operation: () => Promise<void>) {
    if (running.current) return;
    running.current = true; setBusy(true); setError(""); setNotice("");
    try { await vaultLock(operation); }
    catch (cause) {
      setError(cause instanceof ApiError && cause.code === "TOO_MANY_TOKENS" ? "Đã có đủ 5 mã còn hiệu lực. Đánh dấu trên máy chỉ ẩn mã, không cho phép cấp thêm." : cause instanceof Error ? cause.message : "Không thể hoàn tất thao tác.");
    } finally {
      try { await reload(); channel.current?.postMessage("changed"); } catch (cause) { setError(String(cause)); }
      running.current = false; setBusy(false);
    }
  }
  const login = () => action(async () => {
    const current = await loadVault();
    employeeApi.bindEmployee(current.credential?.employee_id ?? current.pending?.employeeId ?? null);
    try { await employeeApi.login(username.trim(), password); } finally { setPassword(""); }
    if (current.pending) await resumeOperation();
    else if (current.credential) await syncCredential();
    else { await prepareOperation("enroll"); await resumeOperation(); }
    setNotice("Đã xác thực và đồng bộ thiết bị.");
  });
  const rotate = () => action(async () => {
    await prepareOperation("rotate"); await reload(); await resumeOperation(); setStatus(null); setNotice("Đã xoay khóa và vô hiệu mã dự phòng của khóa cũ.");
  });
  const resume = () => action(async () => { await resumeOperation(); setNotice("Đã phục hồi thao tác đang chờ."); });
  const replace = () => action(async () => {
    if (!window.confirm("Đăng ký lại sẽ thay khóa thiết bị và vô hiệu các mã cũ. Tiếp tục?")) return;
    await updateVault(current => ({ ...current, pending: null }));
    await prepareOperation("enroll"); await reload(); await resumeOperation(); setStatus(null); setNotice("Đã đăng ký lại thiết bị.");
  });
  const enroll = () => action(async () => { await prepareOperation("enroll"); await reload(); await resumeOperation(); setNotice("Đã kích hoạt thiết bị."); });
  const sync = () => action(async () => { await syncCredential(); setStatus(await syncEmergency()); setNotice("Đã đồng bộ trạng thái."); });
  const issue = (count: number) => action(async () => {
    const server = await syncEmergency(); setStatus(server);
    if (count > server.available_slots) throw new Error(`Chỉ có thể cấp thêm ${server.available_slots} mã. Hãy chọn lại số lượng.`);
    await prepareOperation("emergency", count); await reload(); await resumeOperation();
    setStatus(await syncEmergency()); setNotice(`Đã lưu ${count} mã mới cùng hạn dùng.`);
  });
  const mark = (id: string) => action(async () => {
    await updateVault(current => ({ ...current, emergencyTokens: current.emergencyTokens.map(token => token.id === id ? { ...token, used: true } : token) }));
    setNotice("Đã ẩn mã trên thiết bị này.");
  });
  const logout = () => action(async () => {
    await employeeApi.logout();
    setLocalLocked(true);
    // Even if local deletion fails, suppress QR until the user retries deletion.
    setVault(empty);
    try { await clearAllVault(); } catch (cause) {
      await updateVault(current => ({ ...current, credential: current.credential ? { ...current.credential, blocked: true } : null })).catch(() => undefined);
      throw cause;
    }
    setLocalLocked(false); employeeApi.bindEmployee(null); setStatus(null); setUsername(""); setNotice("Đã đăng xuất và xóa dữ liệu trên thiết bị.");
  });
  const clearLocal = () => action(async () => {
    if (!window.confirm("Chỉ xóa dữ liệu trên thiết bị này; phiên đăng nhập và đăng ký thiết bị vẫn còn hiệu lực. Khóa của thao tác đang chờ cũng sẽ bị xóa. Tiếp tục?")) return;
    await clearAllVault(); setLocalLocked(false); employeeApi.forget(); employeeApi.bindEmployee(null); setStatus(null); setUsername("");
    setNotice("Đã xóa dữ liệu trên thiết bị. Phiên đăng nhập chưa kết thúc.");
  });
  return { vault, session, online, booting, busy, localLocked, error, notice, username, password, status, setUsername, setPassword, login, enroll, rotate, resume, replace, sync, issue, mark, logout, clearLocal };
}
