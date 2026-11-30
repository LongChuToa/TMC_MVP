export interface EmployeeProfile {
  employee_id: string;
  employee_code: string;
  full_name: string;
  factory_code: string;
  department?: string;
  status: string;
}

export interface DeviceCredentialResponse {
  device_id: string;
  key_id: string;
  algorithm: string;
  token_ttl_seconds: number;
  not_after: string;
}

function newIdempotencyKey(prefix: string): string {
  return `${prefix}-${crypto.randomUUID()}`;
}

async function parseJsonOrThrow(res: Response) {
  const text = await res.text();
  const data = text ? JSON.parse(text) : {};
  if (!res.ok) {
    const msg = data?.error?.message || data?.message || `Lỗi HTTP ${res.status}`;
    throw new Error(msg);
  }
  return data;
}

export async function loginEmployee(username: string, password: string): Promise<string> {
  const res = await fetch("/api/v1/auth/login", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ username, password })
  });
  const data = await parseJsonOrThrow(res);
  if (!data.access_token) throw new Error("Server không trả về access_token.");
  return data.access_token;
}

export async function fetchMyProfile(accessToken: string): Promise<EmployeeProfile> {
  const res = await fetch("/api/v1/me/profile", {
    headers: { Authorization: `Bearer ${accessToken}` }
  });
  const data = await parseJsonOrThrow(res);
  return {
    employee_id: data.employee_id || data.id,
    employee_code: data.employee_code || "N/A",
    full_name: data.full_name || "Công nhân TMC",
    factory_code: data.factory_code || "BD",
    department: data.department,
    status: data.status || "ACTIVE"
  };
}

export async function registerDevice(
  accessToken: string,
  publicKeyBase64: string
): Promise<DeviceCredentialResponse> {
  const res = await fetch("/api/v1/me/devices", {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${accessToken}`,
      "Idempotency-Key": newIdempotencyKey("pwa-enroll")
    },
    body: JSON.stringify({ public_key: publicKeyBase64 })
  });
  return parseJsonOrThrow(res);
}

export async function fetchQrCredentialMetadata(
  accessToken: string
): Promise<DeviceCredentialResponse> {
  const res = await fetch("/api/v1/me/qr-credential", {
    headers: { Authorization: `Bearer ${accessToken}` }
  });
  return parseJsonOrThrow(res);
}

export async function rotateQrKey(
  accessToken: string,
  publicKeyBase64: string
): Promise<{ key_id: string }> {
  const res = await fetch("/api/v1/me/qr-credential/rotate", {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${accessToken}`,
      "Idempotency-Key": newIdempotencyKey("pwa-rotate")
    },
    body: JSON.stringify({ public_key: publicKeyBase64 })
  });
  return parseJsonOrThrow(res);
}

export async function issueEmergencyTokens(
  accessToken: string,
  count = 5
): Promise<Array<{ token: string; expires_at?: string }>> {
  const res = await fetch("/api/v1/me/emergency-tokens", {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${accessToken}`,
      "Idempotency-Key": newIdempotencyKey("pwa-emerg")
    },
    body: JSON.stringify({ count })
  });
  const data = await parseJsonOrThrow(res);
  const rawList = Array.isArray(data) ? data : data.tokens || data.items || [];
  return rawList.map((item: unknown) =>
    typeof item === "string"
      ? { token: item }
      : {
          token: (item as { token?: string; value?: string }).token || (item as { value?: string }).value || "",
          expires_at: (item as { expires_at?: string }).expires_at
        }
  );
}
