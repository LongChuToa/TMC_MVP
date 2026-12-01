import { useEffect, useState, useCallback } from "react";
import { QRCodeSVG } from "qrcode.react";
import {
  generateEd25519DeviceKeys,
  signDynamicQr,
  DynamicQrPayload
} from "./crypto/ed25519";
import {
  saveDeviceVault,
  loadDeviceVault,
  saveEmergencyTokens,
  loadEmergencyTokens,
  clearAllVault,
  StoredCredentialState,
  StoredEmergencyToken
} from "./storage/indexedDb";
import {
  loginEmployee,
  fetchMyProfile,
  registerDevice,
  fetchQrCredentialMetadata,
  rotateQrKey,
  issueEmergencyTokens
} from "./api/client";

type TabKey = "qr" | "emergency" | "device";

export default function App() {
  const [isOnline, setIsOnline] = useState<boolean>(navigator.onLine);
  const [accessToken, setAccessToken] = useState<string>("");
  const [username, setUsername] = useState<string>("tmc-bd-0412");
  const [password, setPassword] = useState<string>("");

  const [privateKey, setPrivateKey] = useState<CryptoKey | null>(null);
  const [credential, setCredential] = useState<StoredCredentialState | null>(null);
  const [emergencyTokens, setEmergencyTokens] = useState<StoredEmergencyToken[]>([]);
  const [selectedEmergToken, setSelectedEmergToken] = useState<StoredEmergencyToken | null>(null);

  const [qrPayload, setQrPayload] = useState<DynamicQrPayload | null>(null);
  const [secondsLeft, setSecondsLeft] = useState<number>(30);
  const [activeTab, setActiveTab] = useState<TabKey>("qr");

  const [loading, setLoading] = useState<boolean>(false);
  const [booting, setBooting] = useState<boolean>(true);
  const [error, setError] = useState<string>("");
  const [notice, setNotice] = useState<string>("");

  useEffect(() => {
    const onOnline = () => setIsOnline(true);
    const onOffline = () => setIsOnline(false);
    window.addEventListener("online", onOnline);
    window.addEventListener("offline", onOffline);
    return () => {
      window.removeEventListener("online", onOnline);
      window.removeEventListener("offline", onOffline);
    };
  }, []);

  useEffect(() => {
    (async () => {
      try {
        const [vault, emerg] = await Promise.all([loadDeviceVault(), loadEmergencyTokens()]);
        if (vault.privateKey && vault.credential) {
          setPrivateKey(vault.privateKey);
          setCredential(vault.credential);
        }
        setEmergencyTokens(emerg);
      } catch {
        setError("Không thể đọc bộ nhớ an toàn IndexedDB của trình duyệt.");
      } finally {
        setBooting(false);
      }
    })();
  }, []);

  const refreshDynamicQr = useCallback(async () => {
    if (!privateKey || !credential) return;
    try {
      const payload = await signDynamicQr({
        privateKey,
        employee_id: credential.employee_id,
        key_id: credential.key_id,
        ttlSeconds: credential.token_ttl_seconds || 30
      });
      setQrPayload(payload);
      setSecondsLeft(credential.token_ttl_seconds || 30);
    } catch {
      setError("Lỗi ký số Ed25519 trên thiết bị. Vui lòng đăng ký lại thiết bị.");
    }
  }, [privateKey, credential]);

  useEffect(() => {
    if (!privateKey || !credential) return;
    refreshDynamicQr();

    const interval = setInterval(() => {
      const nowSec = Math.floor(Date.now() / 1000);
      setQrPayload((prev) => {
        if (!prev || nowSec >= prev.expires_at) {
          refreshDynamicQr();
          return prev;
        }
        setSecondsLeft(Math.max(0, prev.expires_at - nowSec));
        return prev;
      });
    }, 500);

    return () => clearInterval(interval);
  }, [privateKey, credential, refreshDynamicQr]);

  async function handleLoginAndEnroll(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    setNotice("");
    setLoading(true);
    try {
      const token = await loginEmployee(username.trim(), password);
      setAccessToken(token);

      const profile = await fetchMyProfile(token);
      const vault = await loadDeviceVault();

      if (vault.privateKey && vault.credential && vault.credential.employee_id === profile.employee_id) {
        try {
          const remoteMeta = await fetchQrCredentialMetadata(token);
          if (remoteMeta.key_id === vault.credential.key_id) {
            const updated: StoredCredentialState = {
              ...vault.credential,
              employee_code: profile.employee_code,
              full_name: profile.full_name,
              factory_code: profile.factory_code,
              not_after: remoteMeta.not_after,
              token_ttl_seconds: remoteMeta.token_ttl_seconds
            };
            await saveDeviceVault({ privateKey: vault.privateKey, credential: updated });
            setPrivateKey(vault.privateKey);
            setCredential(updated);
            setNotice("Đã đồng bộ lại chứng thực thiết bị hiện tại.");
            return;
          }
        } catch {
          // Tiếp tục đăng ký mới nếu khóa cũ đã bị thu hồi
        }
      }

      const { privateKey: newPriv, publicKeyBase64 } = await generateEd25519DeviceKeys();
      const enrolled = await registerDevice(token, publicKeyBase64);

      const newCred: StoredCredentialState = {
        employee_id: profile.employee_id,
        employee_code: profile.employee_code,
        full_name: profile.full_name,
        factory_code: profile.factory_code,
        device_id: enrolled.device_id,
        key_id: enrolled.key_id,
        algorithm: enrolled.algorithm,
        token_ttl_seconds: enrolled.token_ttl_seconds || 30,
        not_after: enrolled.not_after
      };

      await saveDeviceVault({ privateKey: newPriv, credential: newCred });
      setPrivateKey(newPriv);
      setCredential(newCred);
      setNotice("Đã kích hoạt thiết bị & lưu khóa bí mật Ed25519 an toàn trong IndexedDB.");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Đăng nhập thất bại.");
    } finally {
      setLoading(false);
    }
  }

  async function handleRotateKey() {
    if (!accessToken || !credential) {
      setError("Vui lòng đăng nhập lại (cần kết nối mạng) để xoay vòng khóa.");
      return;
    }
    setLoading(true);
    setError("");
    setNotice("");
    try {
      const { privateKey: newPriv, publicKeyBase64 } = await generateEd25519DeviceKeys();
      const rotated = await rotateQrKey(accessToken, publicKeyBase64);
      const freshMeta = await fetchQrCredentialMetadata(accessToken);

      const updated: StoredCredentialState = {
        ...credential,
        key_id: rotated.key_id || freshMeta.key_id,
        not_after: freshMeta.not_after,
        token_ttl_seconds: freshMeta.token_ttl_seconds || 30
      };

      await saveDeviceVault({ privateKey: newPriv, credential: updated });
      await saveEmergencyTokens([]);
      setEmergencyTokens([]);
      setSelectedEmergToken(null);
      setPrivateKey(newPriv);
      setCredential(updated);
      setNotice("Đã xoay vòng khóa Ed25519 mới. Các mã dự phòng cũ đã tự động vô hiệu.");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Không thể xoay vòng khóa.");
    } finally {
      setLoading(false);
    }
  }

  async function handleFetchEmergencyTokens() {
    if (!accessToken) {
      setError("Vui lòng đăng nhập lại khi có mạng để nhận mã dự phòng.");
      return;
    }
    setLoading(true);
    setError("");
    setNotice("");
    try {
      const issued = await issueEmergencyTokens(accessToken, 5);
      const formatted: StoredEmergencyToken[] = issued.map((item, idx) => ({
        id: `emg-${Date.now()}-${idx}`,
        token: item.token,
        expires_at: item.expires_at,
        used: false
      }));
      await saveEmergencyTokens(formatted);
      setEmergencyTokens(formatted);
      setNotice(`Đã tải về ${formatted.length} mã dự phòng ngoại tuyến (dùng 1 lần, hạn 72h).`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Không thể cấp mã dự phòng.");
    } finally {
      setLoading(false);
    }
  }

  async function handleResetLocalDevice() {
    await clearAllVault();
    setPrivateKey(null);
    setCredential(null);
    setQrPayload(null);
    setEmergencyTokens([]);
    setSelectedEmergToken(null);
    setAccessToken("");
    setNotice("Đã xóa dữ liệu khóa cục bộ trên trình duyệt.");
  }

  if (booting) {
    return (
      <div className="app-shell">
        <div className="content">Đang khởi tạo bộ nhớ bảo mật PWA...</div>
      </div>
    );
  }

  return (
    <div className="app-shell">
      <header className="topbar">
        <div>
          <h1>TMC Employee Access</h1>
          <div style={{ fontSize: 11, opacity: 0.8 }}>
            {credential ? `${credential.full_name} • ${credential.factory_code}` : "Ed25519 Dynamic QR PWA"}
          </div>
        </div>
        <span className={`badge ${isOnline ? "online" : "offline"}`}>
          {isOnline ? "● Online" : "● Offline Mode"}
        </span>
      </header>

      <main className="content">
        {error && <div className="alert alert-error">{error}</div>}
        {notice && <div className="alert alert-info">{notice}</div>}

        {!credential || !privateKey ? (
          <form className="card" onSubmit={handleLoginAndEnroll}>
            <div className="card-title">Đăng nhập & Kích hoạt thiết bị</div>
            <p style={{ fontSize: 12, color: "var(--muted)", marginBottom: 12 }}>
              Trình duyệt sẽ tự tạo cặp khóa bí mật <b>Ed25519</b> (không trích xuất) lưu vào IndexedDB để quét cổng ngay cả khi mất mạng.
            </p>
            <div className="field">
              <label>Tên đăng nhập (Mã nhân viên)</label>
              <input
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                placeholder="VD: tmc-bd-0412"
                required
              />
            </div>
            <div className="field">
              <label>Mật khẩu</label>
              <input
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="Nhập mật khẩu tài khoản"
                required
              />
            </div>
            <button className="btn btn-primary" type="submit" disabled={loading || !isOnline}>
              {loading ? "Đang kích hoạt khóa Ed25519..." : "Đăng nhập & Tạo khóa thiết bị"}
            </button>
          </form>
        ) : (
          <>
            <div className="tabs">
              <button
                className={`tab ${activeTab === "qr" ? "active" : ""}`}
                onClick={() => setActiveTab("qr")}
              >
                Mã QR Động (30s)
              </button>
              <button
                className={`tab ${activeTab === "emergency" ? "active" : ""}`}
                onClick={() => setActiveTab("emergency")}
              >
                Dự phòng ({emergencyTokens.filter((t) => !t.used).length}/5)
              </button>
              <button
                className={`tab ${activeTab === "device" ? "active" : ""}`}
                onClick={() => setActiveTab("device")}
              >
                Thiết bị & Khóa
              </button>
            </div>

            {activeTab === "qr" && (
              <div className="card">
                <div className="qr-box">
                  <div style={{ fontSize: 12, fontWeight: 600, color: "var(--muted)" }}>
                    Đưa mã vào máy quét Kiosk tại cổng {credential.factory_code}
                  </div>
                  <div className="qr-frame">
                    {qrPayload ? (
                      <QRCodeSVG value={JSON.stringify(qrPayload)} size={220} level="M" />
                    ) : (
                      <div style={{ width: 220, height: 220, display: "grid", placeItems: "center" }}>
                        Đang ký số...
                      </div>
                    )}
                  </div>

                  <div style={{ width: "100%" }}>
                    <div style={{ display: "flex", justifyContent: "space-between", fontSize: 12, marginBottom: 4 }}>
                      <span>Tự động đổi mã sau:</span>
                      <strong style={{ color: secondsLeft <= 7 ? "var(--danger)" : "var(--accent)" }}>
                        {secondsLeft}s
                      </strong>
                    </div>
                    <div className="timer-bar">
                      <div
                        className={`timer-fill ${secondsLeft <= 7 ? "low" : ""}`}
                        style={{ width: `${(secondsLeft / (credential.token_ttl_seconds || 30)) * 100}%` }}
                      />
                    </div>
                  </div>

                  <button className="btn btn-outline" onClick={refreshDynamicQr}>
                    Làm mới mã QR ngay (Nonce mới)
                  </button>
                </div>

                <div className="alert alert-warn" style={{ marginTop: 8 }}>
                  <strong>Chống gian lận:</strong> Mã QR tự hủy sau 30 giây, ký số offline bằng Ed25519 và không chứa thông tin cá nhân (PII).
                </div>

                {qrPayload && (
                  <details style={{ marginTop: 10 }}>
                    <summary style={{ fontSize: 12, cursor: "pointer", color: "var(--muted)" }}>
                      Xem cấu trúc JSON 7 trường (Debug / Demo)
                    </summary>
                    <pre className="mono" style={{ background: "#f8fafc", padding: 8, borderRadius: 8, marginTop: 6 }}>
                      {JSON.stringify(qrPayload, null, 2)}
                    </pre>
                  </details>
                )}
              </div>
            )}

            {activeTab === "emergency" && (
              <div className="card">
                <div className="card-title">Mã dự phòng khẩn cấp (Offline Tokens)</div>
                <p style={{ fontSize: 12, color: "var(--muted)", marginBottom: 12 }}>
                  Dùng 1 lần (tối đa 5 mã, hiệu lực 72 giờ) khi đồng hồ điện thoại bị lệch hoặc thiết bị cần cấp lại khóa.
                </p>

                {selectedEmergToken && (
                  <div className="qr-box" style={{ background: "#f8fafc", borderRadius: 12, marginBottom: 12 }}>
                    <div style={{ fontSize: 12, fontWeight: 700, color: "var(--warning)" }}>
                      MÃ DỰ PHÒNG DÙNG 1 LẦN
                    </div>
                    <div className="qr-frame">
                      <QRCodeSVG value={selectedEmergToken.token} size={190} level="M" />
                    </div>
                    <div className="mono">{selectedEmergToken.token}</div>
                    <button
                      className="btn btn-outline"
                      onClick={() => {
                        const updated = emergencyTokens.map((t) =>
                          t.id === selectedEmergToken.id ? { ...t, used: true } : t
                        );
                        saveEmergencyTokens(updated);
                        setEmergencyTokens(updated);
                        setSelectedEmergToken(null);
                      }}
                    >
                      Đánh dấu đã sử dụng xong
                    </button>
                  </div>
                )}

                {emergencyTokens.length === 0 ? (
                  <div style={{ fontSize: 12, color: "var(--muted)", marginBottom: 12 }}>
                    Chưa có mã dự phòng nào trong bộ nhớ máy.
                  </div>
                ) : (
                  emergencyTokens.map((item, index) => (
                    <div key={item.id} className="emerg-item">
                      <div>
                        <div style={{ fontSize: 13, fontWeight: 600 }}>
                          Mã #{index + 1} {item.used ? "(Đã dùng)" : "(Sẵn sàng)"}
                        </div>
                        <div className="mono">{item.token.slice(0, 18)}...</div>
                      </div>
                      <button
                        className="btn btn-primary"
                        style={{ width: "auto", padding: "6px 12px", fontSize: 12 }}
                        disabled={item.used}
                        onClick={() => setSelectedEmergToken(item)}
                      >
                        Hiện QR
                      </button>
                    </div>
                  ))
                )}

                {!accessToken ? (
                  <form onSubmit={handleLoginAndEnroll} style={{ marginTop: 12 }}>
                    <div className="field">
                      <label>Nhập mật khẩu để tải mã dự phòng từ máy chủ</label>
                      <input
                        type="password"
                        value={password}
                        onChange={(e) => setPassword(e.target.value)}
                        placeholder="Mật khẩu đăng nhập"
                        required
                      />
                    </div>
                    <button className="btn btn-outline" type="submit" disabled={loading || !isOnline}>
                      Xác thực phiên làm việc
                    </button>
                  </form>
                ) : (
                  <button
                    className="btn btn-primary"
                    style={{ marginTop: 8 }}
                    onClick={handleFetchEmergencyTokens}
                    disabled={loading || !isOnline}
                  >
                    {loading ? "Đang tải..." : "Cấp bộ 5 mã dự phòng mới"}
                  </button>
                )}
              </div>
            )}

            {activeTab === "device" && (
              <div className="card">
                <div className="card-title">Thông tin chứng thực thiết bị (M1)</div>
                <div className="meta-row">
                  <span>Nhân viên:</span>
                  <strong>{credential.full_name} ({credential.employee_code})</strong>
                </div>
                <div className="meta-row">
                  <span>Nhà máy:</span>
                  <strong>{credential.factory_code}</strong>
                </div>
                <div className="meta-row">
                  <span>Device ID:</span>
                  <span className="mono">{credential.device_id}</span>
                </div>
                <div className="meta-row">
                  <span>Key ID:</span>
                  <strong className="mono">{credential.key_id}</strong>
                </div>
                <div className="meta-row">
                  <span>Thuật toán:</span>
                  <strong>{credential.algorithm} (Non-extractable)</strong>
                </div>
                <div className="meta-row">
                  <span>Hạn chứng thực (90 ngày):</span>
                  <span>{new Date(credential.not_after).toLocaleDateString("vi-VN")}</span>
                </div>

                <div style={{ display: "flex", flexDirection: "column", gap: 8, marginTop: 14 }}>
                  {!accessToken ? (
                    <form onSubmit={handleLoginAndEnroll}>
                      <div className="field">
                        <label>Mật khẩu (để xoay vòng khóa mới)</label>
                        <input
                          type="password"
                          value={password}
                          onChange={(e) => setPassword(e.target.value)}
                          placeholder="Nhập mật khẩu"
                          required
                        />
                      </div>
                      <button className="btn btn-outline" type="submit" disabled={loading || !isOnline}>
                        Đăng nhập lại phiên quản trị khóa
                      </button>
                    </form>
                  ) : (
                    <button
                      className="btn btn-primary"
                      onClick={handleRotateKey}
                      disabled={loading || !isOnline}
                    >
                      Xoay vòng khóa Ed25519 mới (Rotate Key)
                    </button>
                  )}

                  <button className="btn btn-danger" onClick={handleResetLocalDevice}>
                    Xóa khóa trên trình duyệt này (Đăng xuất)
                  </button>
                </div>
              </div>
            )}
          </>
        )}
      </main>
    </div>
  );
}