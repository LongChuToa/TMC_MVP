import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { randomInt, randomUUID } from "node:crypto";
import { openBrowser, until } from "./browser-tools.mjs";

assert.equal(process.env.EMPLOYEE_INTEGRATION_DISPOSABLE, "true", "Use only the isolated integration database");
const origin = (await readFile(new URL("../deploy/public-url.txt", import.meta.url), "utf8")).trim();
assert.match(origin, /^https:\/\/[a-z0-9-]+\.trycloudflare\.com$/);
const base = "http://127.0.0.1:5100";
const source = await readFile(new URL("../../backend/integration/.env", import.meta.url), "utf8");
let password = source.match(/^\s*SEED_PASSWORD\s*=\s*(.+)$/m)?.[1]?.trim();
assert.ok(password);
if (/^(['"]).*\1$/.test(password)) password = password.slice(1, -1);
const shell = await until(async () => { const response = await fetch(origin); return response.ok && (await response.text()).includes("TMC Employee QR"); }, "public PWA reachable", 45000);
assert.ok(shell);
const manifestResponse = await fetch(origin + "/manifest.webmanifest");
assert.match(manifestResponse.headers.get("Content-Type"), /manifest\+json/);
const manifest = await manifestResponse.json();
assert.equal(manifest.display, "standalone");
assert.equal(manifest.start_url, "/");
for (const size of [192, 512]) {
  const icon = manifest.icons.find(item => item.sizes === `${size}x${size}`);
  assert.ok(icon);
  const response = await fetch(origin + icon.src);
  assert.equal(response.status, 200);
  const bytes = Buffer.from(await response.arrayBuffer());
  assert.equal(bytes.readUInt32BE(16), size); assert.equal(bytes.readUInt32BE(20), size);
}
for (const route of ["/api/v1/employees", "/internal/v1/edge/BD/snapshot"]) assert.equal((await fetch(origin + route)).status, 404, "Non-employee API must not be exposed");
const deniedOrigin = await fetch(origin + "/api/v1/auth/login", { method: "POST", headers: { "Content-Type": "application/json", Origin: "https://untrusted.invalid" }, body: "{}" });
assert.equal(deniedOrigin.status, 403, "Unknown Origin must remain denied");
console.log("PASS: public HTTPS, manifest/icons and employee-only reverse proxy");

const hrResponse = await fetch(base + "/api/v1/auth/login", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ username: "binh.tran", password }) });
assert.equal(hrResponse.status, 200);
const hr = (await hrResponse.json()).access_token;
const username = `public-pwa-${randomUUID()}`;
const employeePassword = `PublicPWA-${randomUUID()}`;
const created = await fetch(base + "/api/v1/employees", { method: "POST", headers: { "Content-Type": "application/json", Authorization: `Bearer ${hr}`, "Idempotency-Key": randomUUID() }, body: JSON.stringify({ username, password: employeePassword, employee_code: `TMC-BD-${randomInt(100000, 999999)}`, factory_code: "BD", full_name: "Public PWA integration", hired_on: "2020-01-01" }) });
assert.equal(created.status, 201);
const employee = await created.json();
const browser = await openBrowser();
try {
  await browser.send("Page.navigate", { url: origin });
  await browser.wait("document.querySelector('#username')", "public login page");
  assert.equal(await browser.evaluate("isSecureContext && Boolean(crypto.subtle)"), true);
  await browser.login(username, employeePassword);
  await browser.wait("document.querySelector('.qr-frame svg')", "public login and enrollment");
  assert.equal(await browser.evaluate("document.querySelectorAll('.alert-error').length"), 0);
  await browser.wait("navigator.serviceWorker.controller", "public service worker");
  const cookies = (await browser.send("Network.getCookies", { urls: [origin + "/api/v1/auth/refresh"] })).cookies;
  assert.ok(cookies.some(cookie => cookie.name === "refresh_token" && cookie.secure && cookie.httpOnly));
  const installability = await browser.send("Page.getInstallabilityErrors");
  assert.deepEqual(installability.installabilityErrors, [], "PWA installability errors");
  await browser.reload();
  await browser.wait("document.querySelector('.qr-frame svg') && !document.querySelector('#username')", "public session refresh");
  const previous = await browser.evaluate("document.querySelector('.qr-frame svg').outerHTML");
  await browser.send("Network.emulateNetworkConditions", { offline: true, latency: 0, downloadThroughput: 0, uploadThroughput: 0 });
  await browser.reload();
  await browser.wait("document.querySelector('.qr-frame svg') && document.querySelector('.badge.offline')", "public PWA offline reload");
  assert.notEqual(await browser.evaluate("document.querySelector('.qr-frame svg').outerHTML"), previous);
  console.log("PASS: secure-context enrollment, Secure/HttpOnly cookie, installability audit, refresh and cold offline reload through the public URL");
} finally {
  await browser.close();
  const current = await fetch(`${base}/api/v1/employees/${employee.employee_id}`, { headers: { Authorization: `Bearer ${hr}` } });
  assert.equal(current.status, 200);
  const ended = await fetch(`${base}/api/v1/employees/${employee.employee_id}/status`, { method: "POST", headers: { "Content-Type": "application/json", Authorization: `Bearer ${hr}`, "If-Match": current.headers.get("ETag"), "Idempotency-Key": randomUUID() }, body: JSON.stringify({ status: "TERMINATED", reason: "Public PWA test completed", terminated_on: "2026-12-01" }) });
  assert.equal(ended.status, 200);
}
