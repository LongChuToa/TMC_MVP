import assert from "node:assert/strict"
import { readFile } from "node:fs/promises"
import test from "node:test"
import ts from "typescript"

// Load the real adapter without a browser, bundler or extra test dependencies.
async function moduleURL(path) {
  let source = await readFile(path, "utf8")
  const imports = [...source.matchAll(/from "(\.[^"]+)"/g)]
  for (const match of imports) {
    const dependency = await moduleURL(new URL(`${match[1]}.ts`, path))
    source = source.replace(match[0], `from "${dependency}"`)
  }
  const output = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } })
  return `data:text/javascript;base64,${Buffer.from(output.outputText).toString("base64")}`
}
const { HttpAdminApi } = await import(await moduleURL(new URL("../src/adapters/http/httpAdminApi.ts", import.meta.url)))
const principal = { accountId: "account", employeeId: "employee", username: "hr", displayName: "HR", permissions: ["employee:read"], roles: [], factoryScope: null }
const token = (value) => ({ access_token: value, token_type: "Bearer", expires_in: 900 })
const json = (body, status = 200) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } })
const failure = (status) => json({ error: { code: "DENIED", message: "Denied" } }, status)
const deferred = () => { let resolve; const promise = new Promise((r) => { resolve = r }); return { promise, resolve } }

function setup(handler) {
  const originalFetch = globalThis.fetch
  const originalDocument = Object.getOwnPropertyDescriptor(globalThis, "document")
  Object.defineProperty(globalThis, "document", { configurable: true, value: { cookie: "csrf_token=csrf-old" } })
  globalThis.fetch = async (url, init) => {
    if (url.endsWith("/me/session")) return json(principal)
    return handler(url, init)
  }
  return { api: new HttpAdminApi(""), restore() {
    globalThis.fetch = originalFetch
    if (originalDocument) Object.defineProperty(globalThis, "document", originalDocument)
    else delete globalThis.document
  } }
}

test("concurrent refreshes share one rotation and use current CSRF for logout", async () => {
  let rotations = 0
  const gate = deferred()
  const fixture = setup(async (url, init) => {
    if (url.endsWith("/auth/refresh")) {
      rotations++
      assert.equal(init.headers.get("X-CSRF-Token"), "csrf-old")
      assert.equal(init.credentials, "include")
      await gate.promise
      document.cookie = "csrf_token=csrf-new"
      return json(token("new"))
    }
    assert.ok(url.endsWith("/auth/logout"))
    assert.equal(init.headers.get("X-CSRF-Token"), "csrf-new")
    return new Response(null, { status: 204 })
  })
  try {
    const a = fixture.api.refresh()
    const b = fixture.api.refresh()
    assert.equal(a, b)
    gate.resolve()
    await Promise.all([a, b])
    assert.equal(rotations, 1)
    assert.equal(fixture.api.currentPrincipal("new").username, "hr")
    await fixture.api.logout("new")
    assert.equal(fixture.api.currentPrincipal("new"), null)
  } finally { fixture.restore() }
})

test("401 retries once, preserving the write body, ETag and idempotency key", async () => {
  const writes = []
  let rotations = 0
  const fixture = setup(async (url, init) => {
    if (url.endsWith("/auth/refresh")) { rotations++; return json(token("replacement")) }
    writes.push(init)
    return writes.length === 1 ? failure(401) : json({ employee_id: "employee", status: "ACTIVE", revoked: { qr_credentials: 0, emergency_tokens: 0 } })
  })
  try {
    await fixture.api.changeStatus("employee", { status: "ACTIVE", reason: "resume" }, '"3"', "same-key", "expired")
    assert.equal(rotations, 1)
    assert.equal(writes.length, 2)
    assert.equal(writes[0].body, writes[1].body)
    assert.equal(writes[1].headers.get("If-Match"), '"3"')
    assert.equal(writes[1].headers.get("Idempotency-Key"), "same-key")
    assert.equal(writes[1].headers.get("Authorization"), "Bearer replacement")
  } finally { fixture.restore() }
})

test("parallel 401 responses share refresh, including a late old-token response", async () => {
  let rotations = 0
  const late = deferred()
  const fixture = setup(async (url, init) => {
    if (url.endsWith("/auth/refresh")) { rotations++; return json(token("fresh")) }
    if (init.headers.get("Authorization") === "Bearer fresh") return json({ items: [], next_cursor: null })
    if (url.includes("factory=LA")) await late.promise
    return failure(401)
  })
  try {
    const slow = fixture.api.listEmployees({ factory: "LA" }, "old")
    await Promise.all([fixture.api.listEmployees({}, "old"), fixture.api.listEmployees({}, "old")])
    late.resolve()
    await slow
    assert.equal(rotations, 1)
  } finally { fixture.restore() }
})

test("a failed logout keeps the local session and reports the failure", async () => {
  const fixture = setup(async (url) => url.endsWith("/auth/login") ? json(token("current")) : failure(503))
  try {
    await fixture.api.login({ username: "hr", password: "example" })
    await assert.rejects(fixture.api.logout("current"), (error) => error.status === 503)
    assert.ok(fixture.api.currentPrincipal("current"))
  } finally { fixture.restore() }
})

test("expired refresh clears the session and does not retry the business request", async () => {
  let lastSession
  let calls = 0
  const fixture = setup(async (url) => {
    if (url.endsWith("/auth/login")) return json(token("old"))
    calls++
    return failure(401)
  })
  try {
    fixture.api.subscribeSession((value) => { lastSession = value })
    await fixture.api.login({ username: "hr", password: "example" })
    await assert.rejects(fixture.api.listEmployees({}, "old"), (error) => error.status === 401)
    assert.equal(calls, 2)
    assert.equal(lastSession, null)
  } finally { fixture.restore() }
})

test("a second business 401 ends recovery instead of looping", async () => {
  let rotations = 0
  const fixture = setup(async (url) => {
    if (url.endsWith("/auth/refresh")) { rotations++; return json(token("fresh")) }
    return failure(401)
  })
  try {
    await assert.rejects(fixture.api.listEmployees({}, "expired"), (error) => error.status === 401)
    assert.equal(rotations, 1)
    assert.equal(fixture.api.currentPrincipal("fresh"), null)
  } finally { fixture.restore() }
})

test("logout waits for an in-flight rotation then revokes the new cookie", async () => {
  const gate = deferred()
  const calls = []
  const fixture = setup(async (url, init) => {
    calls.push(url)
    if (url.endsWith("/auth/refresh")) {
      await gate.promise
      document.cookie = "csrf_token=rotated"
      return json(token("fresh"))
    }
    assert.equal(init.headers.get("X-CSRF-Token"), "rotated")
    return new Response(null, { status: 204 })
  })
  try {
    const refresh = fixture.api.refresh()
    const logout = fixture.api.logout(null)
    gate.resolve()
    await Promise.all([refresh, logout])
    assert.deepEqual(calls, ["/api/v1/auth/refresh", "/api/v1/auth/logout"])
    assert.equal(fixture.api.currentPrincipal("fresh"), null)
  } finally { fixture.restore() }
})

test("a response from a previous login cannot retry using the new identity", async () => {
  const gate = deferred()
  let rotations = 0
  const fixture = setup(async (url) => {
    if (url.endsWith("/auth/login")) return json(token("other-user"))
    if (url.endsWith("/auth/refresh")) { rotations++; return json(token("unexpected")) }
    await gate.promise
    return failure(401)
  })
  try {
    const oldRequest = fixture.api.listEmployees({}, "old-user")
    await fixture.api.login({ username: "other", password: "example" })
    gate.resolve()
    await assert.rejects(oldRequest, (error) => error.code === "SESSION_CHANGED")
    assert.equal(rotations, 0)
  } finally { fixture.restore() }
})

test("Web Locks serialize cookie rotations across separate adapter instances", async () => {
  const original = Object.getOwnPropertyDescriptor(globalThis, "navigator")
  let tail = Promise.resolve()
  Object.defineProperty(globalThis, "navigator", { configurable: true, value: { locks: {
    request(_name, operation) {
      const run = tail.then(operation)
      tail = run.catch(() => undefined)
      return run
    },
  } } })
  let rotations = 0
  const fixture = setup(async (_url, init) => {
    assert.equal(init.headers.get("X-CSRF-Token"), `csrf-${rotations}`)
    rotations++
    document.cookie = `csrf_token=csrf-${rotations}`
    return json(token(`session-${rotations}`))
  })
  document.cookie = "csrf_token=csrf-0"
  try {
    await Promise.all([fixture.api.refresh(), new HttpAdminApi("").refresh()])
    assert.equal(rotations, 2)
  } finally {
    fixture.restore()
    if (original) Object.defineProperty(globalThis, "navigator", original)
    else delete globalThis.navigator
  }
})
