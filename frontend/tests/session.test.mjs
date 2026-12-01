import test from "node:test";
import assert from "node:assert/strict";
import { loadModule } from "./modules.mjs";

const principal = { accountId: "account-a", employeeId: "employee-a", username: "employee" };
const reply = (body, status = 200) => new Response(status === 204 ? null : JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
const deferred = () => { let resolve; const promise = new Promise(r => { resolve = r; }); return { promise, resolve }; };
async function setup(t, handler) {
  const { EmployeeApi } = await loadModule("../src/api/client.ts");
  const original = globalThis.fetch;
  t.after(() => { globalThis.fetch = original; });
  globalThis.fetch = async (url, init) => {
    if (url.endsWith("/auth/login")) return reply({ access_token: "old", expires_in: 900 });
    if (url.endsWith("/me/session")) return reply(principal);
    return handler(url, init);
  };
  const api = new EmployeeApi();
  api.bindEmployee(principal.employeeId);
  await api.login("employee", "test-password");
  return api;
}

test("parallel 401s share refresh and preserve enrollment body/idempotency on retry", async t => {
  const calls = []; let refreshes = 0;
  const api = await setup(t, async (url, init) => {
    if (url.endsWith("/auth/refresh")) { refreshes++; await new Promise(r => setTimeout(r, 20)); return reply({ access_token: "fresh", expires_in: 900 }); }
    calls.push({ path: url, body: init.body, key: init.headers.get("Idempotency-Key"), token: init.headers.get("Authorization") });
    return init.headers.get("Authorization") === "Bearer old" ? reply({ error: { code: "UNAUTHENTICATED" } }, 401) : reply({ key_id: "key-new" });
  });
  await Promise.all([api.register("public", "enroll-id"), api.rotate("public2", "rotate-id")]);
  assert.equal(refreshes, 1);
  for (const key of ["enroll-id", "rotate-id"]) {
    const pair = calls.filter(call => call.key === key);
    assert.equal(pair.length, 2); assert.equal(pair[0].body, pair[1].body);
  }
  assert.equal(JSON.parse(calls.find(c => c.key === "enroll-id").body).platform, "WEB_PWA");
  assert.equal(api.current().access_token, "fresh");
});

test("a second business 401 ends recovery instead of looping", async t => {
  let refreshes = 0, requests = 0;
  const api = await setup(t, async url => {
    if (url.endsWith("/auth/refresh")) { refreshes++; return reply({ access_token: "fresh", expires_in: 900 }); }
    requests++; return reply({ error: { code: "UNAUTHENTICATED" } }, 401);
  });
  await assert.rejects(() => api.metadata(), error => error.status === 401);
  assert.equal(refreshes, 1); assert.equal(requests, 2); assert.equal(api.current(), null);
});

test("expired refresh clears online session; transient refresh failure preserves it", async t => {
  let status = 503;
  const api = await setup(t, async url => reply({ error: { code: "ERROR" } }, url.endsWith("/auth/refresh") ? status : 401));
  await assert.rejects(() => api.metadata(), error => error.status === 503);
  assert.ok(api.current());
  status = 401;
  await assert.rejects(() => api.metadata(), error => error.status === 401);
  assert.equal(api.current(), null);
});

test("principal mismatch discards a newly created cookie session", async t => {
  const { EmployeeApi } = await loadModule("../src/api/client.ts");
  const original = globalThis.fetch; t.after(() => { globalThis.fetch = original; });
  let logouts = 0;
  globalThis.fetch = async url => {
    if (url.endsWith("/auth/login")) return reply({ access_token: "b", expires_in: 900 });
    if (url.endsWith("/auth/logout")) { logouts++; return reply(null, 204); }
    return reply({ ...principal, employeeId: "employee-b" });
  };
  const api = new EmployeeApi(); api.bindEmployee("employee-a");
  await assert.rejects(() => api.login("b", "same-password"), error => error.code === "IDENTITY_MISMATCH");
  assert.equal(api.current(), null); assert.equal(logouts, 1);
});

test("late responses cannot revive a logged-out session", async t => {
  const pending = deferred();
  const api = await setup(t, async url => url.endsWith("/auth/logout") ? reply(null, 204) : pending.promise);
  const read = api.metadata();
  await api.logout();
  pending.resolve(reply({ key_id: "old-key" }));
  await assert.rejects(() => read, error => error.code === "SESSION_CHANGED");
  assert.equal(api.current(), null);
});

test("logout waits for rotation and uses the current CSRF cookie", async t => {
  const pending = deferred(); const started = deferred(); let seenCSRF;
  const oldDocument = globalThis.document; globalThis.document = { cookie: "csrf_token=old-csrf" };
  t.after(() => { if (oldDocument === undefined) delete globalThis.document; else globalThis.document = oldDocument; });
  const api = await setup(t, async (url, init) => {
    if (url.endsWith("/auth/refresh")) { started.resolve(); await pending.promise; document.cookie = "csrf_token=new-csrf"; return reply({ access_token: "fresh", expires_in: 900 }); }
    seenCSRF = init.headers.get("X-CSRF-Token"); return reply(null, 204);
  });
  const refresh = api.refresh().catch(error => error);
  await started.promise;
  const logout = api.logout(); pending.resolve();
  await Promise.all([refresh, logout]);
  assert.equal(seenCSRF, "new-csrf"); assert.equal(api.current(), null);
});

test("failed logout is not reported as a cleared session", async t => {
  const api = await setup(t, async () => reply({ error: { code: "UNAVAILABLE" } }, 503));
  await assert.rejects(() => api.logout(), error => error.status === 503);
  assert.ok(api.current());
});
