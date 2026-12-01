import test from "node:test";
import assert from "node:assert/strict";
import { loadConfigFromFile } from "vite";

test("dev and production preview resolve the same explicit proxy and fixed employee port", async t => {
  const previous = process.env.API_PROXY_TARGET;
  t.after(() => { if (previous === undefined) delete process.env.API_PROXY_TARGET; else process.env.API_PROXY_TARGET = previous; });
  delete process.env.API_PROXY_TARGET;
  const normal = (await loadConfigFromFile({ command: "serve", mode: "development" })).config;
  for (const config of [normal.server, normal.preview]) {
    assert.equal(config.port, 5174); assert.equal(config.strictPort, true);
    assert.equal(config.proxy["/api"].target, "http://127.0.0.1:5000");
  }
  process.env.API_PROXY_TARGET = "http://127.0.0.1:5100";
  const integration = (await loadConfigFromFile({ command: "serve", mode: "development" })).config;
  assert.equal(integration.server.proxy["/api"].target, "http://127.0.0.1:5100");
  assert.equal(integration.preview.proxy["/api"].target, "http://127.0.0.1:5100");
});
