// Run only against the disposable admin stack; uses an isolated headless profile.
import assert from "node:assert/strict"
import { spawn } from "node:child_process"
import { randomInt, randomUUID } from "node:crypto"
import { existsSync } from "node:fs"
import { mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises"
import { tmpdir } from "node:os"
import path from "node:path"
import { fileURLToPath } from "node:url"

assert.equal(process.env.ADMIN_INTEGRATION_DISPOSABLE, "true", "Explicit disposable environment required")
const origin = process.env.ADMIN_SMOKE_URL ?? "http://localhost:5273"
const envFile = process.env.ADMIN_INTEGRATION_ENV_FILE
assert.ok(envFile, "ADMIN_INTEGRATION_ENV_FILE is required")
const source = await readFile(envFile, "utf8")
let password = source.match(/^\s*SEED_PASSWORD\s*=\s*(.+)$/m)?.[1]?.trim()
assert.ok(password, "SEED_PASSWORD is required")
if (/^(['"]).*\1$/.test(password)) password = password.slice(1, -1)
const executable = process.env.ADMIN_SMOKE_BROWSER ?? [
  "C:/Program Files/Google/Chrome/Application/chrome.exe",
  "C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe",
].find(existsSync)
assert.ok(executable, "A Chromium browser is required")
const profile = await mkdtemp(path.join(tmpdir(), "tmc-admin-browser-"))
const browser = spawn(executable, ["--headless=new", "--disable-gpu", "--no-first-run", "--no-default-browser-check",
  "--remote-debugging-port=0", `--user-data-dir=${profile}`, "about:blank"], { windowsHide: true, stdio: "ignore" })
const delay = (ms) => new Promise((resolve) => setTimeout(resolve, ms))
async function until(operation, label, timeout = 20_000) {
  const end = Date.now()+timeout
  while (Date.now() < end) {
    try { const result = await operation(); if (result) return result } catch { /* Startup/navigation can replace the execution context. */ }
    await delay(100)
  }
  throw new Error(`Timed out: ${label}`)
}
let socket
let send
try {
  const port = await until(async () => (await readFile(path.join(profile, "DevToolsActivePort"), "utf8")).split("\n")[0], "browser startup")
  const tabs = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json()
  const tab = tabs.find((item) => item.type === "page")
  assert.ok(tab, "No browser page")
  socket = new WebSocket(tab.webSocketDebuggerUrl)
  await new Promise((resolve, reject) => { socket.addEventListener("open", resolve, { once: true }); socket.addEventListener("error", reject, { once: true }) })
  let sequence = 0
  const pending = new Map()
  const failures = []
  let refreshes = 0
  const apiRequests = new Set()
  socket.addEventListener("message", ({ data }) => {
    const message = JSON.parse(data)
    if (message.id) {
      const item = pending.get(message.id)
      pending.delete(message.id)
      if (message.error) item?.reject(new Error("Browser protocol operation failed"))
      else item?.resolve(message.result)
    }
    if (message.method === "Runtime.exceptionThrown") failures.push("Uncaught browser exception")
    if (message.method === "Network.responseReceived" && message.params.response.status >= 500) failures.push(`HTTP ${message.params.response.status}`)
    if (message.method === "Network.requestWillBeSent" && message.params.request.url.endsWith("/api/v1/auth/refresh")) refreshes++
    if (message.method === "Network.requestWillBeSent" && message.params.request.url.startsWith(`${origin}/api/`)) apiRequests.add(message.params.requestId)
    if (message.method === "Network.loadingFinished" || message.method === "Network.loadingFailed") apiRequests.delete(message.params.requestId)
  })
  send = (method, params = {}) => new Promise((resolve, reject) => {
    const id = ++sequence
    pending.set(id, { resolve, reject })
    socket.send(JSON.stringify({ id, method, params }))
  })
  async function evaluate(expression) {
    const result = await send("Runtime.evaluate", { expression, awaitPromise: true, returnByValue: true })
    if (result.exceptionDetails) throw new Error("Browser evaluation failed")
    return result.result.value
  }
  const waitFor = (expression, label) => until(() => evaluate(`Boolean(${expression})`), label)
  async function fill(values) {
    await evaluate(`(() => {
      const set = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set;
      for (const [label, value] of Object.entries(${JSON.stringify(values)})) {
        const row = [...document.querySelectorAll('label')].find(item => item.textContent.trim().startsWith(label));
        const input = row?.querySelector('input'); if (!input) throw Error('Missing input');
        set.call(input, value); input.dispatchEvent(new Event('input', { bubbles: true })); input.dispatchEvent(new Event('change', { bubbles: true }));
      }
      return true;
    })()`)
  }
  const click = (label) => evaluate(`(() => { const button = [...document.querySelectorAll('button')].find(b => b.textContent.trim() === ${JSON.stringify(label)}); if (!button) throw Error('Missing control'); button.click(); return true })()`)
  async function login(username, nextPassword = password) {
    await waitFor("document.querySelector('input[autocomplete=username]')", "login form")
    await evaluate(`(() => {
      const inputs = document.querySelectorAll('form input');
      const set = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set;
      set.call(inputs[0], ${JSON.stringify(username)}); inputs[0].dispatchEvent(new Event('input', { bubbles: true }));
      set.call(inputs[1], ${JSON.stringify(nextPassword)}); inputs[1].dispatchEvent(new Event('input', { bubbles: true }));
      return true;
    })()`)
    await waitFor("!document.querySelector('button[type=submit]').disabled", "login readiness")
    await evaluate("document.querySelector('form').requestSubmit(); true")
    await waitFor("location.pathname === '/employees' && document.querySelector('tbody tr')", "directory")
  }
  await send("Runtime.enable")
  await send("Network.enable")
  await send("Page.enable")
  // Expose the scheduled renewal callback so the 15-minute lifecycle can be
  // exercised without changing server time or weakening token verification.
  await send("Page.addScriptToEvaluateOnNewDocument", { source: `
    const originalTimeout = window.setTimeout;
    window.setTimeout = function(callback, ms, ...args) {
      if (ms === 870000) window.__tmcRenewForTest = () => callback(...args);
      return originalTimeout(callback, ms, ...args);
    };
  ` })
  await send("Page.navigate", { url: `${origin}/login` })
  await login("binh.tran")
  assert.ok(await evaluate("[...document.querySelectorAll('a')].some(a => a.getAttribute('href') === '/employees/new')"), "HR create action missing")
  await waitFor("typeof window.__tmcRenewForTest === 'function'", "scheduled token renewal")
  const beforeRenewal = refreshes
  await evaluate("window.__tmcRenewForTest(); true")
  await until(() => refreshes === beforeRenewal+1 && apiRequests.size === 0, "scheduled renewal completed")
  // A real reload exercises first-party Secure cookies, CSRF and session recovery.
  const beforeReload = refreshes
  await send("Page.reload")
  await waitFor("document.querySelector('.who') && location.pathname === '/employees' && document.querySelector('tbody tr')", "session restored after reload")
  await delay(300)
  assert.equal(refreshes-beforeReload, 1, "Reload must use one refresh, including StrictMode")
  assert.equal(await evaluate("document.querySelectorAll('.banner.bad').length"), 0, "HR page reported an error")
  const username = `browser-${randomUUID()}`
  const employeePassword = `Browser-${randomUUID()}`
  const employeeName = `Browser integration ${randomInt(100000, 999999)}`
  await evaluate("document.querySelector('a[href=\"/employees/new\"]').click(); true")
  await waitFor("document.querySelector('.stack-form')", "create employee form")
  await fill({ "Tên đăng nhập": username, "Mật khẩu ban đầu": employeePassword, "Mã nhân viên": `TMC-BD-${randomInt(100000, 999999)}`,
    "Họ tên": employeeName, "Email công việc": `${username}@example.invalid`, "Điện thoại": "0900000001", "CCCD": randomUUID(),
    "Bộ phận": "Integration", "Vị trí": "Browser check", "Ngày vào": "2026-11-30" })
  await waitFor("!document.querySelector('.stack-form button[type=submit]').disabled", "create form validation")
  await evaluate("document.querySelector('.stack-form').requestSubmit(); true")
  await waitFor(`location.pathname.startsWith('/employees/') && location.pathname !== '/employees/new' && document.querySelector('h1')?.textContent === ${JSON.stringify(employeeName)}`, "employee created through UI")
  const employeePath = await evaluate("location.pathname")
  await evaluate("[...document.querySelectorAll('a')].find(a => a.getAttribute('href')?.endsWith('/edit')).click(); true")
  await waitFor("document.querySelector('.stack-form') && document.querySelector('.eyebrow')?.textContent.includes('ETag')", "edit form")
  // Wait for the profile to populate so a clear operation cannot race loading.
  await waitFor(`document.querySelector('.stack-form input')?.value.startsWith('TMC-')`, "edit profile loaded")
  await fill({ "CCCD": "" })
  await evaluate("document.querySelector('.stack-form').requestSubmit(); true")
  await waitFor(`location.pathname === ${JSON.stringify(employeePath)} && document.querySelector('.facts')`, "employee edit saved")
  assert.equal(await evaluate("[...document.querySelectorAll('dt')].find(dt => dt.textContent === 'CCCD').nextElementSibling.textContent"), "Không được trả về", "Clearing CCCD did not persist")
  await evaluate(`(() => { const input = document.querySelector('textarea'); const set = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value').set; set.call(input, 'Browser integration status check'); input.dispatchEvent(new Event('input', { bubbles: true })); return true })()`)
  await click("Ghi trạng thái")
  await waitFor("document.body.textContent.includes('Thu hồi 0 khóa QR và 0 token khẩn cấp.')", "status changed with zero counters")
  await click("Đăng xuất")
  await waitFor("location.pathname === '/login' && document.querySelector('input[autocomplete=username]')", "logout")
  await send("Page.reload")
  await waitFor("location.pathname === '/login' && document.querySelector('input[autocomplete=username]')", "logged-out reload")
  assert.equal(await evaluate("document.querySelector('.rail') === null"), true, "Logged-out session reappeared")
  await login("an.nguyen")
  assert.equal(await evaluate("[...document.querySelectorAll('a')].some(a => a.getAttribute('href') === '/employees/new')"), false, "SYS_ADMIN was shown HR create action")
  await send("Page.navigate", { url: `${origin}${employeePath}` })
  await waitFor("document.querySelector('.grants li') && document.querySelector('.audit')", "account roles and audit")
  assert.equal(await evaluate("document.querySelectorAll('.banner.bad').length"), 0, "Admin details reported an error")
  await evaluate(`(() => { const panel = [...document.querySelectorAll('.panel')].find(p => p.querySelector('h2')?.textContent === 'Role'); const factory = panel.querySelectorAll('select')[1]; factory.value = 'BD'; factory.dispatchEvent(new Event('change', { bubbles: true })); return true })()`)
  await click("Gán")
  await waitFor("document.querySelectorAll('.grants li').length === 2", "role granted through UI")
  await click("Gỡ")
  await waitFor("document.querySelector('.grants')?.textContent.includes('đã gỡ')", "role revoked through UI")
  await evaluate(`(() => { const panel = [...document.querySelectorAll('.panel')].find(p => p.querySelector('h2')?.textContent === 'Role'); const role = panel.querySelector('select'); role.value = 'SYS_ADMIN'; role.dispatchEvent(new Event('change', { bubbles: true })); return true })()`)
  await click("Gán")
  await waitFor("document.querySelectorAll('.grants li').length === 3", "scoped administrator created")
  await click("Đăng xuất")
  await waitFor("location.pathname === '/login'", "admin logout before scope check")
  await login(username, employeePassword)
  await send("Page.navigate", { url: `${origin}${employeePath}` })
  await waitFor("document.querySelector('.grants li') && document.querySelector('.inline-form select')", "scoped administrator UI")
  const choices = await evaluate("[...document.querySelectorAll('.inline-form select')[1].options].map(option => option.value)")
  assert.deepEqual(choices, ["BD"], "Scoped role assignment exposed global or LA choices")
  await click("Đăng xuất")
  await waitFor("location.pathname === '/login'", "scoped administrator logout")
  await login("an.nguyen")
  await send("Page.navigate", { url: `${origin}${employeePath}` })
  await waitFor("[...document.querySelectorAll('.grants li')].some(li => li.textContent.includes('Quản trị hệ thống'))", "scoped grant visible to global admin")
  await click("Gỡ")
  await waitFor("[...document.querySelectorAll('.grants li')].find(li => li.textContent.includes('Quản trị hệ thống'))?.textContent.includes('đã gỡ')", "scoped grant revoked")
  // Trigger a lockout for this newly created account only, preserving the admin session.
  await evaluate(`(async () => { for (let attempt=0; attempt<5; attempt++) {
    await fetch('/api/v1/auth/login', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ username: ${JSON.stringify(username)}, password: 'wrong-password' }) });
  } return true })()`)
  await send("Page.reload")
  await waitFor("[...document.querySelectorAll('button')].some(b => b.textContent.trim() === 'Mở khóa đăng nhập')", "locked account displayed")
  await click("Mở khóa đăng nhập")
  await waitFor("![...document.querySelectorAll('button')].some(b => b.textContent.trim() === 'Mở khóa đăng nhập') && [...document.querySelectorAll('dd')].some(dd => dd.textContent === 'Đang mở')", "account unlocked through UI")
  const results = fileURLToPath(new URL("../test-results/", import.meta.url))
  await mkdir(results, { recursive: true })
  const shot = await send("Page.captureScreenshot", { format: "png", captureBeyondViewport: true })
  await writeFile(path.join(results, "admin-detail.png"), Buffer.from(shot.data, "base64"))
  await click("Đăng xuất")
  await waitFor("location.pathname === '/login'", "final logout")
  assert.deepEqual(failures, [], "Browser/server errors occurred")
  console.log("PASS: real UI login/renewal/reload/logout, HR create/edit/clear CCCD/status, SYS_ADMIN grant/revoke/unlock/audit, including factory-scoped controls")
} finally {
  if (socket?.readyState === WebSocket.OPEN) {
    // Close the browser gracefully so the disposable profile is no longer locked.
    await Promise.race([send("Browser.close").catch(() => undefined), delay(1_000)])
    socket.close()
  }
  await Promise.race([new Promise((resolve) => browser.once("exit", resolve)), delay(3_000)])
  if (browser.exitCode === null) browser.kill()
  // Verify the resolved target is our uniquely created temp directory before removal.
  if (path.dirname(path.resolve(profile)) === path.resolve(tmpdir()) && path.basename(profile).startsWith("tmc-admin-browser-")) {
    await rm(profile, { recursive: true, force: true, maxRetries: 5, retryDelay: 200 }).catch(() => undefined)
  }
}
