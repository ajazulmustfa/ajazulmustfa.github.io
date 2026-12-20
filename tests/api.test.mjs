import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { test } from "node:test";

test("live frontend uses the Go API for project filtering and details", async () => {
  globalThis.window = { PORTFOLIO_API_BASE: "https://api.example.com/api/v1/" };
  const calls = [];
  globalThis.fetch = async (url, options) => {
    calls.push({ url, options });
    return new Response(JSON.stringify({ status: "sent" }), { status: 200 });
  };
  const api = await import("../frontend/js/api.js?live");
  assert.equal(api.hasLiveAPI, true);
  await api.get("profile");
  await api.getProjects("backend");
  await api.getProject("stats");
  const inquiry = { name: "Jane", email: "jane@example.com", type: "Other", message: "Hello" };
  await api.sendContact(inquiry);

  assert.deepEqual(calls.map(call => call.url), [
    "https://api.example.com/api/v1/profile",
    "https://api.example.com/api/v1/projects?type=backend",
    "https://api.example.com/api/v1/projects/stats",
    "https://api.example.com/api/v1/contact",
  ]);
  assert.equal(calls[3].options.method, "POST");
  assert.deepEqual(JSON.parse(calls[3].options.body), inquiry);
});

test("Pages mode requests generated read-only snapshots", async () => {
  globalThis.window = { PORTFOLIO_API_BASE: "" };
  const paths = [];
  globalThis.fetch = async url => {
    paths.push(url);
    return new Response("{}", { status: 200 });
  };
  const api = await import("../frontend/js/api.js?pages");
  assert.equal(api.hasLiveAPI, false);
  await api.get("skills");
  await api.getProjects("cloud");
  await api.getProject("cloud");
  assert.deepEqual(paths, [
    "./api-data/skills.json",
    "./api-data/projects/category/cloud.json",
    "./api-data/projects/cloud.json",
  ]);
  assert.throws(() => api.sendContact({}), /email address/);
});

test("live API errors are displayed instead of silently loading stale data", async () => {
  globalThis.window = { PORTFOLIO_API_BASE: "/api/v1" };
  let calls = 0;
  globalThis.fetch = async () => {
    calls++;
    return new Response('{"error":"Email service unavailable"}', { status: 503 });
  };
  const api = await import("../frontend/js/api.js?error");
  await assert.rejects(api.sendContact({}), /Email service unavailable/);
  assert.equal(calls, 1);
});

test("agent uses live login, identity, admin dashboard and logout only", async () => {
  globalThis.window = {
    PORTFOLIO_API_BASE: "https://api.example.com/api/v1/",
    location: { protocol: "https:", hostname: "ajazul.is-a.dev" },
  };
  const calls = [];
  globalThis.fetch = async (url, options) => {
    calls.push({ url, options });
    if (url.endsWith("/logout")) return new Response(null, { status: 204 });
    return new Response('{"access_token":"test-token"}', { status: 200 });
  };
  const api = await import("../frontend/js/agent-api.js?agent-live");
  assert.equal(api.agentAPIAvailable, true);
  const session = await api.login("admin@example.com", "test-password");
  await api.identity(session.access_token);
  await api.dashboard(session.access_token);
  assert.equal(await api.logout(session.access_token), null);
  assert.deepEqual(calls.map(call => call.url), [
    "https://api.example.com/api/v1/auth/login",
    "https://api.example.com/api/v1/auth/me",
    "https://api.example.com/api/v1/admin/agent",
    "https://api.example.com/api/v1/auth/logout",
  ]);
  assert.deepEqual(JSON.parse(calls[0].options.body), { email: "admin@example.com", password: "test-password" });
  assert.equal(calls[0].options.headers.Authorization, undefined);
  for (const call of calls.slice(1)) {
    assert.equal(call.options.headers.Authorization, "Bearer test-token");
  }
  for (const call of calls) {
    assert.equal(call.options.cache, "no-store");
    assert.equal(call.options.credentials, "omit");
    assert.equal(call.options.redirect, "error");
  }
});

test("agent never falls back to snapshots or sends credentials over insecure remote HTTP", async () => {
  globalThis.fetch = async () => { assert.fail("unexpected network request"); };
  for (const [index, base] of ["", "http://api.example.com/api/v1", "/api/v1"].entries()) {
    globalThis.window = {
      PORTFOLIO_API_BASE: base,
      location: { protocol: "http:", hostname: "example.com" },
    };
    const api = await import("../frontend/js/agent-api.js?disabled=" + index);
    assert.equal(api.agentAPIAvailable, false);
    await assert.rejects(api.login("admin@example.com", "test-password"), /secure live API/);
    await assert.rejects(api.dashboard("test-token"), /secure live API/);
  }
});

test("agent handles authorization failures without displaying server-provided errors", async () => {
  globalThis.window = {
    PORTFOLIO_API_BASE: "/api/v1",
    location: { protocol: "http:", hostname: "localhost" },
  };
  const api = await import("../frontend/js/agent-api.js?agent-local");
  assert.equal(api.agentAPIAvailable, true);
  globalThis.fetch = async () => new Response('{"error":"private details"}', { status: 403 });
  await assert.rejects(api.dashboard("test-token"), /^Error: Access denied\.$/);
  globalThis.fetch = async () => new Response("{}", { status: 401 });
  await assert.rejects(api.identity("expired-token"), /expired session/);
});

class AgentElement {
  constructor() {
    this.hidden = false;
    this.disabled = false;
    this.textContent = "";
    this.value = "";
    this.children = [];
    this.events = {};
  }
  addEventListener(name, handler) { this.events[name] = handler; }
  append(...children) { this.children.push(...children); }
  replaceChildren() { this.children = []; }
  focus() {}
  reset() {}
}

test("agent UI reveals dashboard only after an admin response and clears it on logout", async () => {
  const elements = new Map();
  function element(id) {
    if (!elements.has(id)) elements.set(id, new AgentElement());
    return elements.get(id);
  }
  globalThis.document = { getElementById: element, createElement: () => new AgentElement() };
  globalThis.window = {
    PORTFOLIO_API_BASE: "/api/v1",
    location: { protocol: "http:", hostname: "localhost" },
    addEventListener() {},
  };
  let allowAdmin = false;
  const calls = [];
  globalThis.fetch = async (url) => {
    calls.push(url);
    if (url.endsWith("/login")) return Response.json({ access_token: "test-token", expires_in: 900 });
    if (url.endsWith("/me")) return Response.json({ email: "admin@example.com", role: "admin" });
    if (url.endsWith("/agent")) {
      assert.equal(element("dashboard").hidden, true);
      return allowAdmin
        ? Response.json({ phase: 1, automation: "disabled", modules: [{ name: "Job finder", status: "planned" }] })
        : new Response("{}", { status: 403 });
    }
    return new Response(null, { status: 204 });
  };
  await import("../frontend/js/agent.js?ui");
  assert.equal(element("dashboard").hidden, true);
  const submit = element("login-form").events.submit;
  const event = { preventDefault() {} };
  await submit(event);
  assert.equal(element("dashboard").hidden, true);
  assert.equal(element("status").textContent, "Access denied.");
  allowAdmin = true;
  await submit(event);
  assert.equal(element("dashboard").hidden, false);
  assert.equal(element("identity").textContent, "admin@example.com");
  assert.equal(element("modules").children.length, 1);
  await element("logout-button").events.click();
  assert.equal(element("dashboard").hidden, true);
  assert.equal(element("identity").textContent, "");
  assert.equal(element("modules").children.length, 0);
  assert.equal(calls.at(-1), "/api/v1/auth/logout");
});

test("portfolio header links to the existing agent sign-in page", async () => {
  const homepage = await readFile(new URL("../frontend/index.html", import.meta.url), "utf8");
  const agent = await readFile(new URL("../frontend/agent/index.html", import.meta.url), "utf8");
  const actions = homepage.match(/<div class="nav-actions">([\s\S]*?)<\/div>/)?.[1];
  assert.ok(actions);
  assert.match(actions, /<a class="btn small secondary agent-link" href="\/agent\/" rel="nofollow">[\s\S]*?<svg[^>]*aria-hidden="true"[\s\S]*?AI Agent\s*<\/a>\s*<a[^>]*>Let's talk<\/a>/);
  assert.match(agent, /id="login-panel"/);
  assert.match(agent, /id="dashboard" hidden/);
});
