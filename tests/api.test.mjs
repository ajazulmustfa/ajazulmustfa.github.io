import assert from "node:assert/strict";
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
