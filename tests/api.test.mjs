import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { test } from "node:test";

function getCallURL(call) {
  return call.url;
}

test("live frontend uses the Go API for project filtering and details", async function testLivePortfolio() {
  globalThis.window = { PORTFOLIO_API_BASE: "https://api.example.com/api/v1/" };
  const calls = [];
  globalThis.fetch = async function mockLiveAPI(url, options) {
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

  assert.deepEqual(calls.map(getCallURL), [
    "https://api.example.com/api/v1/profile",
    "https://api.example.com/api/v1/projects?type=backend",
    "https://api.example.com/api/v1/projects/stats",
    "https://api.example.com/api/v1/contact",
  ]);
  assert.equal(calls[3].options.method, "POST");
  assert.deepEqual(JSON.parse(calls[3].options.body), inquiry);
});

test("Pages mode requests generated read-only snapshots", async function testPagesSnapshots() {
  globalThis.window = { PORTFOLIO_API_BASE: "" };
  const paths = [];
  globalThis.fetch = async function mockSnapshots(url) {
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
  assert.throws(api.sendContact.bind(null, {}), /email address/);
});

test("live API errors are displayed instead of silently loading stale data", async function testLiveAPIErrors() {
  globalThis.window = { PORTFOLIO_API_BASE: "/api/v1" };
  let calls = 0;
  globalThis.fetch = async function mockUnavailableAPI() {
    calls++;
    return new Response('{"error":"Email service unavailable"}', { status: 503 });
  };
  const api = await import("../frontend/js/api.js?error");
  await assert.rejects(api.sendContact({}), /Email service unavailable/);
  assert.equal(calls, 1);
});

test("agent uses live login, identity, admin dashboard and logout only", async function testAgentRequests() {
  globalThis.window = {
    PORTFOLIO_API_BASE: "https://api.example.com/api/v1/",
    location: { protocol: "https:", hostname: "ajazul.is-a.dev" },
  };
  const calls = [];
  globalThis.fetch = async function mockAgentAPI(url, options) {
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
  assert.deepEqual(calls.map(getCallURL), [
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

test("agent never falls back to snapshots or sends credentials over insecure remote HTTP", async function testInsecureAgentAPI() {
  globalThis.fetch = async function rejectNetworkRequest() { assert.fail("unexpected network request"); };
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

test("agent handles authorization failures without displaying server-provided errors", async function testAgentAuthErrors() {
  globalThis.window = {
    PORTFOLIO_API_BASE: "/api/v1",
    location: { protocol: "http:", hostname: "localhost" },
  };
  const api = await import("../frontend/js/agent-api.js?agent-local");
  assert.equal(api.agentAPIAvailable, true);
  globalThis.fetch = async function mockForbidden() {
    return new Response('{"error":"private details"}', { status: 403 });
  };
  await assert.rejects(api.dashboard("test-token"), /^Error: Access denied\.$/);
  globalThis.fetch = async function mockUnauthorized() {
    return new Response("{}", { status: 401 });
  };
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
    this.attributes = {};
  }
  setAttribute(name, value) { this.attributes[name] = value; }
  removeAttribute(name) { delete this.attributes[name]; }
  addEventListener(name, handler) { this.events[name] = handler; }
  append(...children) { this.children.push(...children); }
  replaceChildren() { this.children = []; }
  focus() {}
  reset() {}
}

test("agent UI reveals dashboard only after an admin response and clears it on logout", async function testAgentDashboard() {
  const elements = new Map();
  function element(id) {
    if (!elements.has(id)) elements.set(id, new AgentElement());
    return elements.get(id);
  }
  globalThis.document = { getElementById: element, createElement() { return new AgentElement(); } };
  const tabStorage = new Map();
  const pageEvents = {};
  const sessionKey = "id7m.admin.session.v1";
  globalThis.window = {
    PORTFOLIO_API_BASE: "/api/v1",
    location: { protocol: "http:", hostname: "localhost" },
    sessionStorage: {
      getItem(key) { return tabStorage.get(key) || null; },
      setItem(key, value) { tabStorage.set(key, value); },
      removeItem(key) { tabStorage.delete(key); },
    },
    addEventListener(name, handler) { pageEvents[name] = handler; },
  };
  let allowAdmin = false;
  let allowRenewal = true;
  const renewal = "r".repeat(66);
  let expiresIn = 0;
  let phase = 1;
  let saved = [];
  const job = { title: "Go Engineer", company: "Example", location: "India",
    workplace: "Remote", experience: "2–3 years", publishedAt: "2026-12-20T12:00:00Z",
    applyUrl: "https://jobs.ashbyhq.com/example/12345678-abcd-1234-9876-123456789abc/application" };
  const calls = [];
  globalThis.fetch = async function mockDashboardAPI(url, options) {
    calls.push(url);
    if (url.endsWith("/tab/login")) return Response.json({access_token:"test-token", expires_in:expiresIn, refresh_token:renewal, session_expires_in:86400});
    if (url.endsWith("/tab/refresh")) {
      assert.equal(options.headers.Authorization, "Bearer " + renewal);
      return allowRenewal ? Response.json({access_token:"test-token",expires_in:900}) : new Response("{}",{status:401});
    }
    if (url.endsWith("/tab/logout")) {
      assert.equal(options.headers.Authorization, "Bearer " + renewal);
      return new Response(null,{status:204});
    }
    if (url.endsWith("/me")) return Response.json({ email: "admin@example.com", role: "admin" });
    if (url.endsWith("/agent")) {
      assert.equal(element("dashboard").hidden, true);
      return allowAdmin
        ? Response.json({ phase, automation: "disabled", modules: [{ name: "Job finder", status: phase === 2 ? "available" : "planned" }] })
        : new Response("{}", { status: 403 });
    }
    if (url.includes("/jobs?")) {
      assert.equal(options.headers.Authorization, "Bearer test-token");
      return Response.json({ jobs: [job], boards: 1, successful: 1, warnings: [] });
    }
    if (url.endsWith("/saved/remove")) {
      saved = [];
      return Response.json(saved);
    }
    if (url.endsWith("/saved")) {
      assert.equal(options.headers.Authorization, "Bearer test-token");
      if (options.method === "POST") saved = [JSON.parse(options.body)];
      return Response.json(saved);
    }
    return new Response(null, { status: 204 });
  };
  await import("../frontend/js/agent.js?ui");
  assert.equal(element("dashboard").hidden, true);
  const submit = element("login-form").events.submit;
  const event = { preventDefault() {} };
  await submit(event);
  assert.equal(element("dashboard").hidden, true);
  assert.equal(element("status").textContent, "Invalid session response.");
  assert.deepEqual(calls, ["/api/v1/auth/tab/login"]);
  expiresIn = 900;
  await submit(event);
  assert.equal(element("dashboard").hidden, true);
  assert.equal(element("status").textContent, "Access denied.");
  assert.equal(tabStorage.has(sessionKey), false);
  allowAdmin = true;
  await submit(event);
  assert.equal(element("dashboard").hidden, false);
  assert.equal(element("identity").textContent, "admin@example.com");
  assert.equal(element("modules").children.length, 1);
  assert.equal(element("agent-view").hidden, false);
  assert.equal(element("activity-list").children.length, 1);
  assert.equal(element("nav-opportunities").hidden, true);
  element("nav-applications").events.click();
  assert.equal(element("applications-view").hidden, false);
  assert.equal(element("agent-view").hidden, true);
  assert.equal(element("nav-applications").attributes["aria-current"], "page");
  element("sidebar-toggle").events.click();
  assert.equal(element("sidebar-toggle").attributes["aria-expanded"], "false");
  assert.equal(element("dashboard").attributes["data-collapsed"], "true");
  const storedSession = JSON.parse(tabStorage.get(sessionKey));
  assert.equal(storedSession.token, "test-token");
  assert.ok(storedSession.expiresAt > Date.now());
  assert.ok(storedSession.expiresAt <= Date.now() + 900000);
  assert.deepEqual(Object.keys(storedSession).sort(), ["expiresAt", "refreshToken", "sessionExpiresAt", "token"]);
  assert.equal(storedSession.refreshToken, renewal);
  // Back/forward restoration and reload must not show cached private data or
  // resend passwords. The original expiration remains unchanged.
  pageEvents.pagehide();
  assert.equal(element("dashboard").hidden, true);
  assert.equal(element("identity").textContent, "");
  const beforeRestore = calls.length;
  await pageEvents.pageshow({ persisted: true });
  assert.equal(element("dashboard").hidden, false);
  assert.deepEqual(calls.slice(beforeRestore), ["/api/v1/auth/me", "/api/v1/admin/agent"]);
  assert.deepEqual(JSON.parse(tabStorage.get(sessionKey)), storedSession);
  assert.equal(element("applications-view").hidden, false);
  await element("logout-button").events.click();
  assert.equal(tabStorage.has(sessionKey), false);
  assert.equal(element("dashboard").hidden, true);
  assert.equal(element("identity").textContent, "");
  assert.equal(element("modules").children.length, 0);
  assert.equal(element("activity-list").children.length, 0);
  assert.equal(element("applications-view").hidden, true);
  assert.equal(element("sidebar-toggle").attributes["aria-expanded"], "true");
  assert.equal(calls.at(-1), "/api/v1/auth/tab/logout");

  phase = 2;
  await submit(event);
  await new Promise(function waitForSavedJobs(resolve) { setImmediate(resolve); });
  assert.equal(element("agent-view").hidden, false);
  assert.equal(element("nav-opportunities").hidden, false);
  assert.equal(element("saved-status").textContent, "No saved jobs yet.");
  element("discover-button").events.click();
  assert.equal(element("opportunities-view").hidden, false);
  await element("job-search-form").events.submit(event);
  assert.equal(element("job-results").children.length, 1);
  assert.match(element("job-status").textContent, /1 matching jobs/);
  const jobCard = element("job-results").children[0];
  const saveButton = jobCard.children.at(-1).children.at(-1);
  await saveButton.events.click();
  assert.match(element("job-action-status").textContent, /Job saved/);
  element("nav-saved").events.click();
  assert.equal(element("saved-view").hidden, false);
  assert.equal(element("opportunities-view").hidden, true);
  const savedCard = element("saved-results").children[0];
  await savedCard.children.at(-1).children.at(-1).events.click();
  assert.equal(element("saved-results").children.length, 0);
  assert.match(element("saved-status").textContent, /Job removed/);
  element("nav-agent").events.click();
  assert.equal(element("activity-list").children[0].children[0].textContent, "Job removed from shortlist.");
  await element("logout-button").events.click();
  assert.equal(element("activity-list").children.length, 0);
  assert.equal(element("job-results").children.length, 0);
  assert.equal(tabStorage.has(sessionKey), false);

  // Expired/malformed browser state never triggers a protected request.
  for (const raw of ["not-json", JSON.stringify({token:"test-token",expiresAt:Date.now()-1})]) {
    tabStorage.set(sessionKey, raw);
    const count = calls.length;
    await pageEvents.pageshow({ persisted: true });
    assert.equal(element("dashboard").hidden, true);
    assert.equal(tabStorage.has(sessionKey), false);
    assert.equal(calls.length, count);
  }
  // Expired access token is renewed in the same tab, without resending the password.
  const sessionExpiresAt = Date.now() + 3600000;
  tabStorage.set(sessionKey, JSON.stringify({token:"expired-test-token",expiresAt:Date.now()-1,refreshToken:renewal,sessionExpiresAt}));
  tabStorage.set("id7m.admin.view.v1","saved-view");
  const beforeRenew = calls.length;
  await pageEvents.pageshow({persisted:true});
  assert.equal(element("dashboard").hidden, false);
  assert.equal(element("saved-view").hidden, false);
  assert.equal(calls[beforeRenew], "/api/v1/auth/tab/refresh");
  assert.equal(JSON.parse(tabStorage.get(sessionKey)).sessionExpiresAt,sessionExpiresAt);
  await element("logout-button").events.click();
  allowRenewal = false;
  tabStorage.set(sessionKey, JSON.stringify({token:"expired-test-token",expiresAt:Date.now()-1,refreshToken:renewal,sessionExpiresAt}));
  await pageEvents.pageshow({persisted:true});
  assert.equal(element("dashboard").hidden,true);
  assert.equal(tabStorage.has(sessionKey),false);

  // A server rejection on restoration must clear the token and hide data.
  tabStorage.set(sessionKey, JSON.stringify({token:"test-token",expiresAt:Date.now()+60000}));
  allowAdmin = false;
  await pageEvents.pageshow({ persisted: true });
  assert.equal(element("dashboard").hidden, true);
  assert.equal(tabStorage.has(sessionKey), false);
  assert.equal(element("status").textContent, "Access denied.");
});

test("portfolio header links to the existing agent sign-in page", async function testAgentNavigation() {
  const homepage = await readFile(new URL("../frontend/index.html", import.meta.url), "utf8");
  const agent = await readFile(new URL("../frontend/agent/index.html", import.meta.url), "utf8");
  const actions = homepage.match(/<div class="nav-actions">([\s\S]*?)<\/div>/)?.[1];
  assert.ok(actions);
  assert.match(actions, /<a class="btn small secondary agent-link" href="\/agent\/" rel="nofollow">[\s\S]*?<svg[^>]*aria-hidden="true"[\s\S]*?AI Agent\s*<\/a>\s*<a[^>]*>Let's talk<\/a>/);
  assert.match(agent, /id="login-panel"/);
  assert.match(agent, /id="dashboard" hidden/);
});

test("public API handles a non-JSON server error", async function testNonJSONError() {
  globalThis.window = { PORTFOLIO_API_BASE: "/api/v1" };
  globalThis.fetch = async function mockServerError() {
    return new Response("Bad gateway", { status: 502 });
  };
  const api = await import("../frontend/js/api.js?non-json");
  await assert.rejects(api.get("profile"), /Request failed/);
});

test("scroll animation observes only off-screen elements and reveals them once", async function testScrollAnimation() {
  let observer;
  class TestObserver {
    constructor(callback, options) {
      this.callback = callback;
      this.options = options;
      this.observed = [];
      this.removed = [];
      observer = this;
    }
    observe(element) { this.observed.push(element); }
    unobserve(element) { this.removed.push(element); }
  }
  globalThis.IntersectionObserver = TestObserver;
  globalThis.window = {
    innerHeight: 800,
    IntersectionObserver: TestObserver,
    matchMedia() { return { matches: false }; },
  };
  const { revealOnScroll } = await import("../frontend/js/animations.js?scroll");
  const visible = { getBoundingClientRect() { return { top: 100 }; } };
  let animationOptions;
  const below = {
    getBoundingClientRect() { return { top: 900 }; },
    animate(frames, options) { animationOptions = options; },
  };
  revealOnScroll([visible, below]);
  assert.deepEqual(observer.observed, [below]);
  assert.equal(observer.options.threshold, 0.08);
  observer.callback([{ target: below, isIntersecting: false }], observer);
  assert.equal(animationOptions, undefined);
  observer.callback([{ target: below, isIntersecting: true }], observer);
  assert.deepEqual(observer.removed, [below]);
  assert.equal(animationOptions.duration, 550);
});

class PortfolioElement extends AgentElement {
  constructor() {
    super();
    this.dataset = {};
    this.attributes = {};
    const classes = new Set();
    this.classList = {
      contains(name) { return classes.has(name); },
      toggle(name, enabled) { if (enabled) classes.add(name); else classes.delete(name); },
      add(name) { classes.add(name); },
      remove(name) { classes.delete(name); },
    };
  }
  querySelectorAll() { return this.children; }
  setAttribute(name, value) { this.attributes[name] = value; }
  close() { this.closed = true; this.events.close(); }
}

test("portfolio menu, dialog and project filtering still work", async function testPortfolioUI() {
  const elements = new Map();
  function element(id) {
    if (!elements.has(id)) elements.set(id, new PortfolioElement());
    return elements.get(id);
  }
  const navLink = new PortfolioElement();
  element("navigation").append(navLink);
  globalThis.document = {
    getElementById: element,
    createElement() { return new PortfolioElement(); },
    querySelectorAll() { return []; },
    body: new PortfolioElement(),
  };
  globalThis.window = {
    PORTFOLIO_API_BASE: "/api/v1",
    matchMedia() { return { matches: true }; },
  };

  const paths = [];
  globalThis.fetch = async function mockPortfolioAPI(url) {
    paths.push(url);
    if (url.endsWith("/profile")) return Response.json({ name: "Test", roles: [], highlights: [] });
    if (url.endsWith("/experience")) return Response.json({ about: [], responsibilities: [] });
    if (url.includes("/projects?")) {
      return Response.json({ categories: [{ id: "all", label: "All" }, { id: "backend", label: "Backend" }], items: [] });
    }
    return Response.json([]);
  };
  await import("../frontend/js/app.js?portfolio-ui");
  await new Promise(function waitForRender(resolve) { setImmediate(resolve); });
  assert.equal(element("load-status").hidden, true);

  const toggle = element("menu-toggle");
  toggle.events.click();
  assert.equal(toggle.attributes["aria-expanded"], "true");
  navLink.events.click();
  assert.equal(toggle.attributes["aria-expanded"], "false");

  const dialog = element("project-dialog");
  document.body.classList.add("dialog-open");
  dialog.events.click({ target: navLink, currentTarget: dialog });
  assert.equal(dialog.closed, undefined);
  dialog.events.click({ target: dialog, currentTarget: dialog });
  assert.equal(dialog.closed, true);
  assert.equal(document.body.classList.contains("dialog-open"), false);

  const [all, backend] = element("project-filters").children;
  await backend.events.click();
  assert.equal(paths.at(-1), "/api/v1/projects?type=backend");
  assert.equal(all.attributes["aria-pressed"], "false");
  assert.equal(backend.attributes["aria-pressed"], "true");
  assert.equal(backend.disabled, false);
});

test("job finder requests stay authenticated and use encoded filters", async function testJobAPI() {
  globalThis.window = {
    PORTFOLIO_API_BASE: "/api/v1",
    location: { protocol: "https:", hostname: "ajazul.is-a.dev" },
  };
  const calls = [];
  globalThis.fetch = async function mockJobAPI(url, options) {
    calls.push({ url, options });
    return Response.json([]);
  };
  const api = await import("../frontend/js/agent-api.js?jobs");
  const job = { title: "Go Engineer", applyUrl: "https://jobs.ashbyhq.com/example/id/application" };
  await api.searchJobs("admin-token", "Saudi Arabia", "Remote");
  await api.savedJobs("admin-token");
  await api.saveJob("admin-token", job);
  await api.removeSavedJob("admin-token", job.applyUrl);
  assert.deepEqual(calls.map(getCallURL), [
    "/api/v1/admin/jobs?location=Saudi+Arabia&workplace=Remote",
    "/api/v1/admin/jobs/saved",
    "/api/v1/admin/jobs/saved",
    "/api/v1/admin/jobs/saved/remove",
  ]);
  for (const call of calls) {
    assert.equal(call.options.headers.Authorization, "Bearer admin-token");
    assert.equal(call.options.cache, "no-store");
    assert.equal(call.options.redirect, "error");
  }
  assert.deepEqual(JSON.parse(calls[2].options.body), job);
  assert.deepEqual(JSON.parse(calls[3].options.body), { applyUrl: job.applyUrl });
});

test("job finder clears results and ignores an outstanding response when signed out", async function testJobSessionCleanup() {
  const elements = new Map();
  function element(id) {
    if (!elements.has(id)) elements.set(id, new AgentElement());
    return elements.get(id);
  }
  globalThis.document = { getElementById: element, createElement() { return new AgentElement(); } };
  let finishSearch;
  const pending = new Promise(function waitForSearch(resolve) { finishSearch = resolve; });
  globalThis.fetch = async function mockJobAPI(url) {
    if (url.includes("/jobs?")) return pending;
    return Response.json([]);
  };
  const { openJobFinder, clearJobFinder } = await import("../frontend/js/jobs.js?cleanup");
  openJobFinder("test-token");
  assert.equal(element("job-finder").hidden, false);
  element("job-location").value = "India";
  element("job-workplace").value = "Remote";
  const search = element("job-search-form").events.submit({ preventDefault() {} });
  clearJobFinder();
  finishSearch(Response.json({
    jobs: [{ title: "Go Engineer", company: "Example", applyUrl: "https://jobs.ashbyhq.com/example/id/application" }],
    boards: 1, successful: 1, warnings: [],
  }));
  await search;
  assert.equal(element("job-finder").hidden, true);
  assert.equal(element("job-results").children.length, 0);
  assert.equal(element("saved-results").children.length, 0);
  assert.equal(element("job-status").textContent, "");
});

test("tab login falls back only when the older backend lacks the route", async function testLegacyTabLogin() {
  globalThis.window = {PORTFOLIO_API_BASE:"/api/v1",location:{protocol:"http:",hostname:"localhost"}};
  const calls = [];
  globalThis.fetch = async function legacyLogin(url) {
    calls.push(url);
    return url.endsWith("/tab/login") ? new Response("{}",{status:404}) : Response.json({access_token:"old-token",expires_in:900});
  };
  const api = await import("../frontend/js/agent-api.js?legacy-tab");
  const response = await api.tabLogin("admin@example.test","test-password");
  assert.equal(response.access_token,"old-token");
  assert.deepEqual(calls,["/api/v1/auth/tab/login","/api/v1/auth/login"]);
  calls.length = 0;
  globalThis.fetch = async function rejectLogin(url) {
    calls.push(url);
    return new Response("{}",{status:401});
  };
  await assert.rejects(api.tabLogin("admin@example.test","bad-password"),/Invalid credentials/);
  assert.deepEqual(calls,["/api/v1/auth/tab/login"]);
});

test("password actions send private data only to the expected HTTPS API endpoints", async function testPasswordAPI() {
  globalThis.window = {PORTFOLIO_API_BASE:"https://api.example.test/api/v1",location:{protocol:"https:",hostname:"example.test"}};
  const calls = [];
  globalThis.fetch = async function mockPasswords(url,options) {
    calls.push({url,method:options.method,body:JSON.parse(options.body),headers:options.headers,cache:options.cache});
    return new Response(null,{status:204});
  };
  const api = await import("../frontend/js/agent-api.js?password-actions");
  await api.requestPasswordReset("admin@example.test");
  await api.resetPassword("admin@example.test","fake-code","new-test-password");
  await api.changePassword("admin@example.test","old-test-password","new-test-password");
  assert.deepEqual(calls.map(function path(call) { return call.url; }),[
    "https://api.example.test/api/v1/auth/password/forgot",
    "https://api.example.test/api/v1/auth/password/reset",
    "https://api.example.test/api/v1/auth/password/change",
  ]);
  assert.deepEqual(calls.map(function body(call) { return call.body; }),[
    {email:"admin@example.test"},
    {email:"admin@example.test",code:"fake-code",new_password:"new-test-password"},
    {email:"admin@example.test",current_password:"old-test-password",new_password:"new-test-password"},
  ]);
  for (const call of calls) {
    assert.equal(call.method,"POST");
    assert.equal(call.cache,"no-store");
    assert.equal(call.headers.Authorization,undefined);
  }
  globalThis.fetch = async function unavailable() { return new Response("{}",{status:404}); };
  await assert.rejects(api.requestPasswordReset("admin@example.test"),/updated backend/);
});
