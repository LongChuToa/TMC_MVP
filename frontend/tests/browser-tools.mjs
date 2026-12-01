import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { existsSync } from "node:fs";
import { mkdtemp, readFile, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import path from "node:path";

export const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
export async function until(operation, label, timeout = 25000) {
  const end = Date.now() + timeout;
  while (Date.now() < end) { try { const value = await operation(); if (value) return value; } catch {} await delay(100); }
  throw new Error(`Timed out: ${label}`);
}
export async function configuration() {
  assert.equal(process.env.EMPLOYEE_INTEGRATION_DISPOSABLE, "true", "Disposable environment must be selected explicitly");
  const origin = process.env.EMPLOYEE_SMOKE_URL ?? "http://127.0.0.1:5174";
  const base = process.env.EMPLOYEE_INTEGRATION_URL ?? "http://127.0.0.1:5100";
  for (const url of [origin, base]) assert.ok(["localhost", "127.0.0.1"].includes(new URL(url).hostname), "Loopback test stack required");
  assert.ok(process.env.EMPLOYEE_INTEGRATION_ENV_FILE, "Disposable env file required");
  const text = await readFile(process.env.EMPLOYEE_INTEGRATION_ENV_FILE, "utf8");
  let password = text.match(/^\s*SEED_PASSWORD\s*=\s*(.+)$/m)?.[1]?.trim();
  assert.ok(password, "Seed password required");
  if (/^(['"]).*\1$/.test(password)) password = password.slice(1, -1);
  return { origin, base, password };
}
export async function openBrowser() {
  const executable = process.env.EMPLOYEE_SMOKE_BROWSER ?? ["C:/Program Files/Google/Chrome/Application/chrome.exe", "C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe"].find(existsSync);
  assert.ok(executable, "Chromium required");
  const profile = await mkdtemp(path.join(tmpdir(), "tmc-employee-browser-"));
  const browser = spawn(executable, ["--headless=new", "--disable-gpu", "--no-first-run", "--no-default-browser-check", "--remote-debugging-port=0", `--user-data-dir=${profile}`, "about:blank"], { windowsHide: true, stdio: "ignore" });
  let socket;
  try {
    const port = await until(async () => (await readFile(path.join(profile, "DevToolsActivePort"), "utf8")).split("\n")[0], "browser startup");
    const tabs = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();
    socket = new WebSocket(tabs.find(tab => tab.type === "page").webSocketDebuggerUrl);
    await new Promise((resolve, reject) => { socket.addEventListener("open", resolve, { once: true }); socket.addEventListener("error", reject, { once: true }); });
    let sequence = 0; const pending = new Map();
    socket.addEventListener("message", ({ data }) => { const message = JSON.parse(data); if (message.id) { const item = pending.get(message.id); pending.delete(message.id); message.error ? item?.reject(new Error("CDP failed")) : item?.resolve(message.result); } });
    const send = (method, params = {}) => new Promise((resolve, reject) => { const id = ++sequence; pending.set(id, { resolve, reject }); socket.send(JSON.stringify({ id, method, params })); });
    async function evaluate(expression) {
      const result = await send("Runtime.evaluate", { expression, awaitPromise: true, returnByValue: true });
      if (result.exceptionDetails) throw new Error(result.exceptionDetails.exception?.description ?? "Browser evaluation failed");
      return result.result.value;
    }
    const wait = (expression, label) => until(() => evaluate(`Boolean(${expression})`), label);
    const click = async label => {
      await wait(`[...document.querySelectorAll('button')].some(b=>b.textContent.trim()===${JSON.stringify(label)}&&!b.disabled)`, "control ready");
      return evaluate(`(() => { const button=[...document.querySelectorAll('button')].find(b=>b.textContent.trim()===${JSON.stringify(label)});if(!button)throw Error('Missing button');button.click();return true;})()`);
    };
    async function login(username, password) {
      await wait("document.querySelector('#username')", "login form");
      await evaluate(`(()=>{const set=Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set;for(const [id,value] of Object.entries(${JSON.stringify({ username, password })})){const input=document.getElementById(id);set.call(input,value);input.dispatchEvent(new Event('input',{bubbles:true}));}return true;})()`);
      await delay(100); await evaluate("document.querySelector('form').requestSubmit();true");
    }
    await send("Runtime.enable"); await send("Network.enable"); await send("Page.enable");
    async function reload() {
      const previous = await evaluate("performance.timeOrigin");
      await send("Page.reload");
      await wait(`performance.timeOrigin!==${previous}&&document.readyState==='complete'`, "new document after reload");
    }
    return { send, evaluate, wait, click, login, reload, async close() {
      if (socket.readyState === WebSocket.OPEN) { await Promise.race([send("Browser.close").catch(() => undefined), delay(1000)]); socket.close(); }
      await Promise.race([new Promise(resolve => browser.once("exit", resolve)), delay(2000)]);
      if (browser.exitCode === null) browser.kill();
      if (path.dirname(path.resolve(profile)) === path.resolve(tmpdir()) && path.basename(profile).startsWith("tmc-employee-browser-")) await rm(profile, { recursive: true, force: true, maxRetries: 5, retryDelay: 200 }).catch(() => undefined);
    } };
  } catch (error) { socket?.close(); if (browser.exitCode === null) browser.kill(); throw error; }
}
