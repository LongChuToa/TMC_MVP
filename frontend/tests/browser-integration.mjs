import assert from "node:assert/strict";
import { randomInt, randomUUID } from "node:crypto";
import { configuration, delay, openBrowser, until } from "./browser-tools.mjs";

const { origin, base, password } = await configuration();
async function api(method, route, body, accessToken, expected = 200) {
  const response = await fetch(base + route, { method, headers: { ...(body ? { "Content-Type": "application/json" } : {}), ...(accessToken ? { Authorization: `Bearer ${accessToken}` } : {}), "Idempotency-Key": randomUUID() }, body: body ? JSON.stringify(body) : undefined });
  assert.equal(response.status, expected, `${method} ${route}: unexpected status (body omitted)`);
  return response.status === 204 ? null : response.json();
}
const hr = (await api("POST", "/api/v1/auth/login", { username: "binh.tran", password })).access_token;
const userPassword = `Employee-${randomUUID()}`;
async function create() {
  const username = `employee-browser-${randomUUID()}`;
  const profile = await api("POST", "/api/v1/employees", { username, password: userPassword, employee_code: `TMC-BD-${randomInt(100000, 999999)}`, factory_code: "BD", full_name: "Employee integration", hired_on: "2020-01-01" }, hr, 201);
  return { username, ...profile };
}
const first = await create(); const second = await create();
const ownerToken = (await api("POST", "/api/v1/auth/login", { username: first.username, password: userPassword })).access_token;
const browser = await openBrowser();
const { send, evaluate, wait, click, login, reload } = browser;
const record = text => console.log(`PASS: ${text}`);
try {
  await send("Page.addScriptToEvaluateOnNewDocument", { source: `
    window.__requests=[];
    const original=window.fetch;
    window.fetch=async function(url,init={}) {
      window.__requests.push({url:String(url),method:init.method||'GET',key:new Headers(init.headers).get('Idempotency-Key')});
      if(window.__failMetadata && String(url).endsWith('/me/qr-credential')) {window.__failMetadata=false;throw new TypeError('Injected metadata disconnect');}
      if(window.__force401 && String(url).endsWith('/me/emergency-tokens') && (init.method||'GET')==='GET'){window.__force401=false;const headers=new Headers(init.headers);headers.set('Authorization','Bearer invalid-for-test');init={...init,headers};}
      const response=await original.call(this,url,init);
      if(window.__dropRotation && String(url).endsWith('/me/qr-credential/rotate')){window.__dropRotation=false;throw new TypeError('Injected response loss');}
      return response;
    };
  ` });
  await send("Page.navigate", { url: origin });
  await login(first.username, userPassword);
  await wait("document.querySelector('.qr-frame svg')", "real UI enrollment");
  assert.equal(await evaluate("document.querySelectorAll('.alert-error').length"), 0);
  record("origin 5174 login, principal, enrollment and first QR without fixture bypass");
  await reload();
  await wait("document.querySelector('.qr-frame svg') && !document.querySelector('#password')", "refresh recovery after reload");
  assert.equal(await evaluate("window.__requests.filter(r=>r.url.endsWith('/auth/refresh')).length"), 1);
  record("reload restores Secure-cookie session once, including React StrictMode");
  assert.equal(await evaluate("document.querySelector('details pre')"), null, "Raw QR payload must not appear in the UI");
  const qr = await until(() => evaluate("document.querySelector('.qr-frame svg')?.outerHTML"), "QR ready");
  await send("Network.emulateNetworkConditions", { offline: true, latency: 0, downloadThroughput: 0, uploadThroughput: 0 });
  await until(() => evaluate(`document.querySelector('.qr-frame svg') && document.querySelector('.qr-frame svg').outerHTML!==${JSON.stringify(qr)}`), "offline QR refresh", 35000);
  await send("Network.emulateNetworkConditions", { offline: false, latency: 0, downloadThroughput: -1, uploadThroughput: -1 });
  await delay(500);
  record("loaded app signs a fresh QR offline");
  await click("Dự phòng (0)");
  await click("Cấp mã dự phòng");
  await wait("document.querySelectorAll('.emerg-item').length===1 && document.querySelector('.alert-info')?.textContent.includes('Đã lưu')", "first emergency batch");
  await evaluate("(()=>{const s=document.getElementById('count');s.value='2';s.dispatchEvent(new Event('change',{bubbles:true}));return true})()");
  await click("Cấp mã dự phòng");
  await wait("document.querySelectorAll('.emerg-item').length===3 && document.querySelector('.alert-info')?.textContent.includes('Đã lưu')", "merge emergency batches");
  assert.ok(await evaluate("[...document.querySelectorAll('.emerg-item small')].every(x=>!x.textContent.includes('Chưa xác định'))"));
  await evaluate("window.__force401=true;true");
  const refreshBefore = await evaluate("window.__requests.filter(r=>r.url.endsWith('/auth/refresh')).length");
  await click("Đồng bộ trạng thái");
  await wait("document.querySelector('.alert-info')?.textContent.includes('Đã đồng bộ')", "401 refresh retry");
  assert.equal(await evaluate("window.__requests.filter(r=>r.url.endsWith('/auth/refresh')).length"), refreshBefore + 1);
  record("emergency batches merge, expiry comes from server, and a real 401 refreshes once");
  await click("Thiết bị & Khóa");
  const oldKey = await evaluate("(async()=>{const s=await import('/src/storage/indexedDb.ts');return(await s.loadVault()).credential.key_id})()");
  await evaluate("window.__failMetadata=true;true"); await click("Xoay vòng khóa");
  await wait("document.querySelector('.alert-error')?.textContent.includes('Injected metadata')", "rotation metadata failure");
  assert.equal(await evaluate("(async()=>{const s=await import('/src/storage/indexedDb.ts');const v=await s.loadVault();return Boolean(v.pending?.result&&v.pending.privateKey&&v.credential.key_id===" + JSON.stringify(oldKey) + ")})()"), true);
  await click("Phục hồi thao tác");
  await wait("document.querySelector('.alert-info')?.textContent.includes('Đã phục hồi')", "pending finalized");
  const remote = await api("GET", "/api/v1/me/qr-credential", null, ownerToken);
  assert.notEqual(remote.key_id, oldKey);
  assert.equal(await evaluate("(async()=>{const s=await import('/src/storage/indexedDb.ts');return(await s.loadVault()).credential.key_id})()"), remote.key_id);
  record("rotation metadata failure preserves pending private key and resumes correctly");
  await evaluate("window.__dropRotation=true;true"); await click("Xoay vòng khóa");
  await wait("document.querySelector('.alert-error')?.textContent.includes('Injected response loss')", "rotation response lost");
  const replayKey = await evaluate("(async()=>{const s=await import('/src/storage/indexedDb.ts');return(await s.loadVault()).pending.id})()");
  await reload();
  await wait("document.querySelector('.qr-frame svg') && !document.body.textContent.includes('Thao tác chưa hoàn tất')", "rotation resumed after reload");
  assert.equal(await evaluate("window.__requests.find(r=>r.url.endsWith('/rotate'))?.key"), replayKey);
  record("lost POST response survives reload and replays the same idempotency key");
  const atomic = await evaluate("(async()=>{const s=await import('/src/storage/indexedDb.ts');const c=await import('/src/crypto/ed25519.ts');const before=await s.loadVault();const msg=new TextEncoder().encode('atomic');const sig1=await crypto.subtle.sign('Ed25519',before.privateKey,msg);const k=await c.generateEd25519DeviceKeys();const original=IDBObjectStore.prototype.put;let aborted=false;IDBObjectStore.prototype.put=function(v,key){if(key==='credential_meta')throw new DOMException('Injected quota','QuotaExceededError');return original.call(this,v,key)};try{await s.saveDeviceVault({privateKey:k.privateKey,credential:{...before.credential,key_id:'bad-key'}})}catch{aborted=true}finally{IDBObjectStore.prototype.put=original}const after=await s.loadVault();const sig2=await crypto.subtle.sign('Ed25519',after.privateKey,msg);return{aborted,keyUnchanged:JSON.stringify([...new Uint8Array(sig1)])===JSON.stringify([...new Uint8Array(sig2)]),metadataUnchanged:after.credential.key_id===before.credential.key_id}})()");
  assert.deepEqual(atomic, { aborted: true, keyUnchanged: true, metadataUnchanged: true });
  const competing = await evaluate("(async()=>{const s=await import('/src/storage/indexedDb.ts');const a=await s.loadVault();const p={kind:'emergency',createdAt:Date.now(),employeeId:a.credential.employee_id,accountId:a.credential.account_id,count:1};const r=await Promise.allSettled([s.beginOperation({...p,id:'first'},a.revision),s.beginOperation({...p,id:'second'},a.revision)]);const v=await s.loadVault();await s.updateOperation(v.pending.id,(_,current)=>({...current,pending:null}));return r.map(x=>x.status).sort()})()");
  assert.deepEqual(competing, ["fulfilled", "rejected"]);
  record("IndexedDB quota abort rolls back both values; competing operation claims cannot overwrite each other");
  const expiredReplay = await evaluate("(async()=>{const s=await import('/src/storage/indexedDb.ts');const o=await import('/src/app/operations.ts');const v=await s.loadVault();const id=crypto.randomUUID();await s.beginOperation({id,kind:'rotate',createdAt:Date.now()-25*3600000,employeeId:v.credential.employee_id,accountId:v.credential.account_id,privateKey:v.privateKey,publicKey:'must-not-be-sent'},v.revision);const before=window.__requests.filter(r=>r.url.endsWith('/rotate')).length;let refused=false;try{await o.resumeOperation()}catch(error){refused=error.message.includes('quá thời hạn')}const after=window.__requests.filter(r=>r.url.endsWith('/rotate')).length;await s.updateOperation(id,(_,current)=>({...current,pending:null}));return{refused,unchanged:before===after}})()");
  assert.deepEqual(expiredReplay, { refused: true, unchanged: true });
  record("pending older than 24 hours cannot replay a new mutation");
  await evaluate("(async()=>{const s=await import('/src/storage/indexedDb.ts');const v=await s.loadVault();window.__expiry=v.credential.not_after;await s.updateVault(v=>({...v,credential:{...v.credential,not_after:'2000-01-01T00:00:00Z'}}));const c=new BroadcastChannel('tmc-employee-vault');c.postMessage('changed');c.close();return true})()");
  await wait("!document.querySelector('.qr-frame svg')", "expired credential hidden");
  await evaluate("(async()=>{const s=await import('/src/storage/indexedDb.ts');await s.updateVault(v=>({...v,credential:{...v.credential,not_after:window.__expiry}}));const c=new BroadcastChannel('tmc-employee-vault');c.postMessage('changed');c.close();return true})()");
  await wait("document.querySelector('.qr-frame svg')", "credential fixture restored");
  record("expired cached credential removes the QR");
  await evaluate("(async()=>{const a=await import('/src/api/client.ts');await a.employeeApi.logout();return true})()");
  await login(second.username, userPassword);
  await wait("document.querySelector('.alert-error')?.textContent.includes('Tài khoản khác')", "identity mismatch rejected");
  assert.equal(await evaluate("(async()=>{const s=await import('/src/storage/indexedDb.ts');return(await s.loadVault()).credential.employee_id})()"), first.employee_id);
  await login(first.username, userPassword);
  await wait("document.querySelector('.alert-info')?.textContent.includes('Đã xác thực')", "correct owner reauthenticated");
  record("shared password cannot mix account B session with account A vault");
  await click("Đăng xuất & xóa dữ liệu");
  await wait("document.querySelector('#username') && !document.querySelector('.tabs')", "server logout");
  const refreshStatus = await evaluate("(async()=>{const csrf=document.cookie.split('; ').find(x=>x.startsWith('csrf_token='))?.slice(11);return(await fetch('/api/v1/auth/refresh',{method:'POST',headers:csrf?{'X-CSRF-Token':csrf}:{}})).status})()");
  assert.equal(refreshStatus, 401);
  await reload(); await wait("document.querySelector('#username') && !document.querySelector('.tabs')", "logged-out reload");
  record("server logout clears cookies and vault; refresh is 401 and reload stays logged out");
} finally {
  await browser.close();
  for (const employee of [first, second]) {
    const profile = await api("GET", `/api/v1/employees/${employee.employee_id}`, null, hr);
    const response = await fetch(`${base}/api/v1/employees/${employee.employee_id}/status`, { method: "POST", headers: { "Content-Type": "application/json", Authorization: `Bearer ${hr}`, "If-Match": JSON.stringify(String(profile.version)), "Idempotency-Key": randomUUID() }, body: JSON.stringify({ status: "TERMINATED", reason: "Employee browser test completed", terminated_on: "2026-12-01" }) });
    assert.equal(response.status, 200, "Test employee cleanup failed");
  }
}
