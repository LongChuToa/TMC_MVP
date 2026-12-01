import { useEffect, useState } from "react";
import { QRCodeSVG } from "qrcode.react";
import { signDynamicQr, type DynamicQrPayload } from "./crypto/ed25519";
import { loadVault, type StoredEmergencyToken } from "./storage/indexedDb";
import { usableCredential } from "./app/operations";
import { useEmployee } from "./app/useEmployee";

export default function App() {
  const app = useEmployee();
  const { vault, session, busy, online } = app;
  const credential = vault.credential;
  const [tab, setTab] = useState<"qr" | "emergency" | "device">("qr");
  const [payload, setPayload] = useState<DynamicQrPayload | null>(null);
  const [now, setNow] = useState(Date.now());
  const [selected, setSelected] = useState<string | null>(null);
  const [count, setCount] = useState(1);
  const [signError, setSignError] = useState("");
  useEffect(() => {
    let cancelled = false, signing = false;
    let current: DynamicQrPayload | null = null;
    setPayload(null); setSignError("");
    const tick = async () => {
      const time = Date.now(); setNow(time);
      if (app.localLocked || !usableCredential(vault, time)) { current = null; setPayload(null); return; }
      if (signing || (current && current.issued_at <= time / 1000 && current.expires_at > time / 1000)) return;
      signing = true;
      try {
        const next = await signDynamicQr({ privateKey: vault.privateKey!, employee_id: vault.credential!.employee_id, key_id: vault.credential!.key_id });
        const saved = await loadVault();
        if (!cancelled && saved.revision === vault.revision && usableCredential(saved) && next.expires_at * 1000 > Date.now()) { current = next; setPayload(next); }
      } catch { if (!cancelled) setSignError("Không thể ký QR bằng khóa trên thiết bị. Hãy đồng bộ hoặc đăng ký lại khi có mạng."); }
      finally { signing = false; }
    };
    void tick();
    const timer = setInterval(() => { void tick(); }, 500);
    return () => { cancelled = true; clearInterval(timer); };
  }, [vault, app.localLocked]);
  const ready = (token: StoredEmergencyToken) => !token.used && token.status === "ISSUED" && Boolean(token.expires_at && Date.parse(token.expires_at) > now);
  const selectedToken = vault.emergencyTokens.find(token => token.id === selected && ready(token));
  const seconds = payload ? Math.max(0, payload.expires_at - Math.floor(now / 1000)) : 0;
  const networkDisabled = busy || !online || !session || app.localLocked;
  if (app.booting) return <div className="app-shell"><main className="content">Đang khôi phục dữ liệu thiết bị...</main></div>;
  return <div className="app-shell">
    <header className="topbar"><div><h1>TMC Employee Access</h1><small>{credential ? `${credential.full_name} • ${credential.factory_code}` : "QR ra vào nhân viên"}</small></div><span className={`badge ${online ? "online" : "offline"}`}>{online ? "Online" : "Offline"}</span></header>
    <main className="content">
      {(app.error || signError) && <div className="alert alert-error" role="alert">{app.error || signError}</div>}
      {app.notice && <div className="alert alert-info" role="status">{app.notice}</div>}
      {!session && <form className="card" onSubmit={event => { event.preventDefault(); void app.login(); }}>
        <h2 className="card-title">{credential ? "Xác thực lại tài khoản thiết bị" : "Đăng nhập & Kích hoạt thiết bị"}</h2>
        <div className="field"><label htmlFor="username">Tên đăng nhập</label><input id="username" autoComplete="username" value={app.username} onChange={event => app.setUsername(event.target.value)} required /></div>
        <div className="field"><label htmlFor="password">Mật khẩu</label><input id="password" type="password" autoComplete="current-password" value={app.password} onChange={event => app.setPassword(event.target.value)} required /></div>
        <button className="btn btn-primary" type="submit" disabled={busy || !online}>{busy ? "Đang xác thực..." : "Đăng nhập"}</button>
        {credential && <p>Đăng nhập đúng tài khoản của {credential.employee_code}.</p>}
      </form>}
      {session && !credential && !vault.pending && <section className="card"><p>Đã đăng nhập: {session.principal.username}. Hãy kích hoạt thiết bị để sử dụng mã QR.</p><button className="btn btn-primary" disabled={networkDisabled} onClick={() => void app.enroll()}>Kích hoạt thiết bị</button></section>}
      {vault.pending && <section className="card">
        <h2 className="card-title">Thao tác chưa hoàn tất</h2>
        <p>{vault.pending.kind === "emergency" ? "Bộ mã đang chờ lưu đủ dữ liệu. Thử lại sẽ phục hồi cùng bộ mã." : "Đang chờ xác nhận khóa thiết bị. QR tạm dừng đến khi phục hồi xong."}</p>
        <button className="btn btn-primary" disabled={networkDisabled} onClick={() => void app.resume()}>Phục hồi thao tác</button>
        {vault.pending.kind !== "emergency" && <button className="btn btn-outline" disabled={networkDisabled} onClick={() => void app.replace()}>Đăng ký lại thiết bị</button>}
      </section>}
      {credential && <>
        <nav className="tabs"><button className={`tab ${tab === "qr" ? "active" : ""}`} onClick={() => setTab("qr")}>Mã QR động</button><button className={`tab ${tab === "emergency" ? "active" : ""}`} onClick={() => setTab("emergency")}>Dự phòng ({vault.emergencyTokens.filter(ready).length})</button><button className={`tab ${tab === "device" ? "active" : ""}`} onClick={() => setTab("device")}>Thiết bị & Khóa</button></nav>
        {tab === "qr" && <section className="card"><div className="qr-box">
          <p>Đưa mã vào máy quét tại cổng {credential.factory_code}</p>
          <div className="qr-frame">{payload && usableCredential(vault, now) ? <QRCodeSVG value={JSON.stringify(payload)} size={220} level="M" /> : <p>QR đang tạm dừng. Kiểm tra hạn chứng thực hoặc đồng bộ lại thiết bị khi có mạng.</p>}</div>
          {payload && <><strong>Còn {seconds}s</strong><div className="timer-bar"><div className="timer-fill" style={{ width: `${seconds / 30 * 100}%` }} /></div></>}
          <p>Mã tự đổi sau mỗi 30 giây.</p>
        </div></section>}
        {tab === "emergency" && <section className="card">
          <h2 className="card-title">Mã dự phòng</h2>
          <p>Đánh dấu đã dùng chỉ ẩn mã trên thiết bị này.</p>
          {selectedToken && <div className="qr-box"><QRCodeSVG value={selectedToken.token} size={190} level="M" /><button className="btn btn-outline" onClick={() => { void app.mark(selectedToken.id); setSelected(null); }} disabled={busy}>Đánh dấu đã sử dụng trên máy</button></div>}
          {vault.emergencyTokens.length === 0 && <p>Chưa có mã trên thiết bị.</p>}
          {vault.emergencyTokens.map((token, index) => <div className="emerg-item" key={token.id}><div><strong>Mã #{index + 1}</strong><div>{token.used ? "Đã ẩn trên máy" : ready(token) ? "Sẵn sàng (theo lần đồng bộ gần nhất)" : token.expires_at && Date.parse(token.expires_at) <= now ? "Đã hết hạn" : token.status === "USED" ? "Đã sử dụng" : token.status === "REVOKED" ? "Đã thu hồi" : "Cần đồng bộ"}</div><small>{token.expires_at ? new Date(token.expires_at).toLocaleString("vi-VN") : "Chưa xác định hạn dùng"}</small></div><button className="btn btn-outline" disabled={!ready(token) || busy} onClick={() => setSelected(token.id)}>Hiện QR</button></div>)}
          <button className="btn btn-outline" disabled={networkDisabled || Boolean(vault.pending)} onClick={() => void app.sync()}>Đồng bộ trạng thái</button>
          <p>{app.status ? `Có thể cấp thêm ${app.status.available_slots} mã (theo lần đồng bộ gần nhất).` : "Đồng bộ để kiểm tra số mã có thể cấp thêm."}</p>
          <div className="field"><label htmlFor="count">Số mã cần cấp</label><select id="count" value={count} onChange={event => setCount(Number(event.target.value))}>{[1, 2, 3, 4, 5].map(value => <option key={value} value={value}>{value}</option>)}</select></div>
          <button className="btn btn-primary" disabled={networkDisabled || Boolean(vault.pending)} onClick={() => void app.issue(count)}>Cấp mã dự phòng</button>
        </section>}
        {tab === "device" && <section className="card">
          <h2 className="card-title">Chứng thực thiết bị</h2>
          <div className="meta-row"><span>Nhân viên</span><strong>{credential.employee_code}</strong></div>
          <div className="meta-row"><span>Tài khoản</span><strong>{credential.username || "Xác thực để bổ sung"}</strong></div>
          <div className="meta-row"><span>Hạn chứng thực</span><span>{new Date(credential.not_after).toLocaleString("vi-VN")}</span></div>
          <button className="btn btn-outline" disabled={networkDisabled || Boolean(vault.pending)} onClick={() => void app.sync()}>Đồng bộ thiết bị</button>
          <button className="btn btn-primary" disabled={networkDisabled || Boolean(vault.pending)} onClick={() => void app.rotate()}>Xoay vòng khóa</button>
          <button className="btn btn-outline" disabled={networkDisabled || Boolean(vault.pending)} onClick={() => void app.replace()}>Đăng ký lại thiết bị</button>
        </section>}
      </>}
      {(credential || session || vault.pending) && <section className="card"><button className="btn btn-danger" disabled={busy || !online} onClick={() => void app.logout()}>Đăng xuất & xóa dữ liệu</button><button className="btn btn-outline" disabled={busy} onClick={() => void app.clearLocal()}>Chỉ xóa dữ liệu trên máy</button></section>}
    </main>
  </div>;
}
