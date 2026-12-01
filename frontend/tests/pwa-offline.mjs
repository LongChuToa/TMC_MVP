import assert from "node:assert/strict";
import { randomInt, randomUUID } from "node:crypto";
import { configuration, openBrowser } from "./browser-tools.mjs";

// Run against `npm run preview` after a production build, never Vite dev.
const { origin, base, password } = await configuration();
const response = await fetch(`${base}/api/v1/auth/login`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ username: "binh.tran", password }) });
assert.equal(response.status, 200);
const hr = (await response.json()).access_token;
const username = `employee-pwa-${randomUUID()}`;
const employeePassword = `PWA-${randomUUID()}`;
const created = await fetch(`${base}/api/v1/employees`, { method: "POST", headers: { "Content-Type": "application/json", Authorization: `Bearer ${hr}`, "Idempotency-Key": randomUUID() }, body: JSON.stringify({ username, password: employeePassword, employee_code: `TMC-BD-${randomInt(100000, 999999)}`, full_name: "PWA offline integration", factory_code: "BD", hired_on: "2020-01-01" }) });
assert.equal(created.status, 201);
const employee = await created.json();
const browser = await openBrowser();
try {
  await browser.send("Page.navigate", { url: origin });
  await browser.login(username, employeePassword);
  await browser.wait("document.querySelector('.qr-frame svg')", "built app enrollment through preview proxy");
  await browser.wait("navigator.serviceWorker.controller", "service worker control");
  const before = await browser.evaluate("document.querySelector('.qr-frame svg').outerHTML");
  await browser.send("Network.emulateNetworkConditions", { offline: true, latency: 0, downloadThroughput: 0, uploadThroughput: 0 });
  await browser.reload();
  await browser.wait("document.querySelector('.qr-frame svg') && document.querySelector('.badge.offline')", "cold offline document and persisted key");
  const after = await browser.evaluate("document.querySelector('.qr-frame svg').outerHTML");
  assert.notEqual(after, before, "Offline reload must generate a fresh QR");
  assert.equal(await browser.evaluate("document.querySelector('details pre')"), null);
  console.log("PASS: production preview proxy enrolls; service worker serves a new offline document; IndexedDB restores key and displays a fresh QR without a debug payload");
} finally {
  await browser.close();
  const current = await fetch(`${base}/api/v1/employees/${employee.employee_id}`, { headers: { Authorization: `Bearer ${hr}` } });
  const etag = current.headers.get("ETag");
  assert.equal(current.status, 200);
  const ended = await fetch(`${base}/api/v1/employees/${employee.employee_id}/status`, { method: "POST", headers: { "Content-Type": "application/json", Authorization: `Bearer ${hr}`, "If-Match": etag, "Idempotency-Key": randomUUID() }, body: JSON.stringify({ status: "TERMINATED", reason: "PWA integration completed", terminated_on: "2026-12-01" }) });
  assert.equal(ended.status, 200);
}
