export interface EmployeeProfile {
  employee_id: string; employee_code: string; full_name: string; factory_code: string; status: string;
}
export interface Principal { accountId: string; employeeId: string; username: string }
export interface CredentialMetadata {
  key_id: string; algorithm: string; token_ttl_seconds: number; not_after: string;
}
export interface DeviceCredentialResponse extends CredentialMetadata { device_id: string }
export interface EmergencyStatus {
  server_time: string; live_count: number; available_slots: number;
  items: { token_id: string; token_hash: string; status: string; expires_at: string }[];
}
interface Session { access_token: string; expires_in: number; principal: Principal }
interface RequestOptions { method?: string; body?: unknown; idempotencyKey?: string }

export class ApiError extends Error {
  constructor(public status: number, public code: string, message: string) { super(message); }
}

// Access tokens stay in memory. Refresh cookies are managed by the browser.
export class EmployeeApi {
  private session: Session | null = null;
  private refreshPending: Promise<Session> | null = null;
  private changing = false;
  private epoch = 0;
  private expectedEmployee: string | null = null;
  private listeners = new Set<(session: Session | null) => void>();
  current() { return this.session; }
  bindEmployee(id: string | null) { this.expectedEmployee = id; }
  subscribe(listener: (session: Session | null) => void) {
    this.listeners.add(listener);
    return () => { this.listeners.delete(listener); };
  }
  private publish(session: Session | null) {
    this.session = session;
    for (const listener of this.listeners) listener(session);
  }
  private async lock<T>(operation: () => Promise<T>): Promise<T> {
    if (typeof navigator !== "undefined" && navigator.locks) return await navigator.locks.request("tmc-employee-session", operation);
    return operation();
  }
  private async accept(token: { access_token: string; expires_in: number }, epoch: number) {
    const principal = await this.send<Principal>("/me/session", {}, token.access_token);
    if (epoch !== this.epoch) throw new ApiError(401, "SESSION_CHANGED", "Phiên đã thay đổi.");
    if (this.expectedEmployee && principal.employeeId !== this.expectedEmployee) {
      this.publish(null);
      throw new ApiError(409, "IDENTITY_MISMATCH", "Tài khoản khác nhân viên trên thiết bị. Hãy đăng nhập đúng tài khoản hoặc xóa dữ liệu local để chuyển tài khoản.");
    }
    const session = { ...token, principal };
    this.publish(session);
    return session;
  }
  async login(username: string, password: string) {
    const epoch = ++this.epoch;
    this.changing = true;
    this.publish(null);
    try {
      await this.refreshPending?.catch(() => undefined);
      return await this.lock(async () => {
        const token = await this.send<{ access_token: string; expires_in: number }>("/auth/login", { method: "POST", body: { username, password } });
        try { return await this.accept(token, epoch); }
        catch (error) {
          await this.send("/auth/logout", { method: "POST" }).catch(() => undefined);
          throw error;
        }
      });
    } finally { this.changing = false; }
  }
  refresh(): Promise<Session> {
    if (this.refreshPending) return this.refreshPending;
    if (this.changing) return Promise.reject(new ApiError(401, "SESSION_CHANGING", "Phiên đang thay đổi."));
    const epoch = this.epoch;
    this.refreshPending = this.lock(async () => {
      try {
        const token = await this.send<{ access_token: string; expires_in: number }>("/auth/refresh", { method: "POST" });
        return await this.accept(token, epoch);
      } catch (error) {
        if (epoch === this.epoch && error instanceof ApiError && [401, 403, 409].includes(error.status)) this.publish(null);
        throw error;
      }
    }).finally(() => { this.refreshPending = null; });
    return this.refreshPending;
  }
  async logout() {
    ++this.epoch;
    this.changing = true;
    try {
      await this.refreshPending?.catch(() => undefined);
      await this.lock(() => this.send("/auth/logout", { method: "POST" }));
      this.publish(null);
    } finally { this.changing = false; }
  }
  forget() { ++this.epoch; this.publish(null); }
  async request<T>(path: string, options: RequestOptions = {}): Promise<T> {
    const epoch = this.epoch;
    const sent = this.session;
    if (!sent || this.changing) throw new ApiError(401, "LOGIN_REQUIRED", "Vui lòng đăng nhập lại khi có mạng.");
    try {
      const result = await this.send<T>(path, options, sent.access_token);
      if (epoch !== this.epoch) throw new ApiError(401, "SESSION_CHANGED", "Phiên đã thay đổi.");
      return result;
    } catch (error) {
      if (epoch !== this.epoch || !(error instanceof ApiError) || error.status !== 401 || this.changing) throw error;
      const fresh = this.session && this.session.access_token !== sent.access_token ? this.session : await this.refresh();
      if (epoch !== this.epoch) throw new ApiError(401, "SESSION_CHANGED", "Phiên đã thay đổi.");
      try {
        const result = await this.send<T>(path, options, fresh.access_token);
        if (epoch !== this.epoch) throw new ApiError(401, "SESSION_CHANGED", "Phiên đã thay đổi.");
        return result;
      } catch (retryError) {
        if (epoch === this.epoch && retryError instanceof ApiError && retryError.status === 401) this.publish(null);
        throw retryError;
      }
    }
  }
  private async send<T>(path: string, options: RequestOptions = {}, accessToken?: string): Promise<T> {
    const headers = new Headers({ Accept: "application/json" });
    if (accessToken) headers.set("Authorization", `Bearer ${accessToken}`);
    if (options.body !== undefined) headers.set("Content-Type", "application/json");
    if (options.idempotencyKey) headers.set("Idempotency-Key", options.idempotencyKey);
    if (["/auth/refresh", "/auth/logout"].includes(path)) {
      const csrf = typeof document === "undefined" ? undefined : document.cookie.split("; ").find(c => c.startsWith("csrf_token="))?.slice(11);
      if (csrf) headers.set("X-CSRF-Token", decodeURIComponent(csrf));
    }
    const response = await fetch(`/api/v1${path}`, { method: options.method ?? "GET", headers, credentials: "include", signal: AbortSignal.timeout(15000), body: options.body === undefined ? undefined : JSON.stringify(options.body) });
    if (!response.ok) {
      const body = await response.json().catch(() => ({}));
      throw new ApiError(response.status, body.error?.code ?? "REQUEST_FAILED", body.error?.message ?? `Lỗi HTTP ${response.status}`);
    }
    return response.status === 204 ? undefined as T : response.json();
  }
  profile() { return this.request<EmployeeProfile>("/me/profile"); }
  metadata() { return this.request<CredentialMetadata>("/me/qr-credential"); }
  register(publicKey: string, key: string) {
    return this.request<DeviceCredentialResponse>("/me/devices", { method: "POST", body: { platform: "WEB_PWA", public_key: publicKey }, idempotencyKey: key });
  }
  rotate(publicKey: string, key: string) {
    return this.request<{ key_id: string }>("/me/qr-credential/rotate", { method: "POST", body: { public_key: publicKey }, idempotencyKey: key });
  }
  issue(count: number, key: string) { return this.request<{ tokens: string[] }>("/me/emergency-tokens", { method: "POST", body: { count }, idempotencyKey: key }); }
  emergencyStatus() { return this.request<EmergencyStatus>("/me/emergency-tokens"); }
}
export const employeeApi = new EmployeeApi();
