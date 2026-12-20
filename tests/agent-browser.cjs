const { chromium } = require("playwright");
const assert = require("node:assert/strict");
const { spawn } = require("node:child_process");
const { mkdir } = require("node:fs/promises");

const sample = {
  title: "Go Backend Engineer (test only)", company: "Example",
  location: "Berlin, Germany", workplace: "Remote", experience: "2–3 years",
  publishedAt: "2026-12-20T12:00:00Z",
  applyUrl: "https://jobs.ashbyhq.com/example/12345678-abcd-1234-9876-123456789abc/application",
};
let saved = [];

async function mockAPI(route) {
  const path = new URL(route.request().url()).pathname;
  if (!path.endsWith("/login")) {
    assert.equal(route.request().headers().authorization, "Bearer test-token");
  }
  let json;
  if (path.endsWith("/login")) json = { access_token: "test-token", expires_in: 900 };
  else if (path.endsWith("/me")) json = { email: "admin@example.test", role: "admin" };
  else if (path.endsWith("/agent")) {
    json = { phase: 2, automation: "disabled", modules: [
      { name: "Job finder", status: "available" },
      { name: "Resume matching", status: "planned" },
      { name: "Application tracker", status: "planned" },
      { name: "Application automation", status: "planned" },
    ] };
  } else if (path.endsWith("/jobs")) {
    json = { jobs: [sample], warnings: [], boards: 1, successful: 1 };
  } else if (path.endsWith("/remove")) {
    saved = [];
    json = saved;
  } else if (path.endsWith("/saved")) {
    if (route.request().method() === "POST") saved = [route.request().postDataJSON()];
    json = saved;
  } else if (path.endsWith("/logout")) {
    await route.fulfill({ status: 204 });
    return;
  } else {
    throw new Error("Unexpected test API path: " + path);
  }
  await route.fulfill({ json });
}

async function waitForServer() {
  for (let attempt = 0; attempt < 30; attempt++) {
    try {
      const response = await fetch("http://127.0.0.1:8765/agent/");
      if (response.ok) return;
    } catch {
      // The local test server is still starting.
    }
    await new Promise(function wait(resolve) { setTimeout(resolve, 200); });
  }
  throw new Error("Test web server did not start.");
}

function noHorizontalOverflow() {
  return document.documentElement.scrollWidth <= innerWidth;
}

async function testDashboard(page) {
  const errors = [];
  function recordError(error) { errors.push(error.message); }
  page.on("pageerror", recordError);
  await page.route("**/api/v1/**", mockAPI);
  await page.goto("http://127.0.0.1:8765/agent/");
  await page.locator("#login-button").waitFor({ state: "visible" });
  assert.equal(await page.locator("#dashboard").isVisible(), false);
  await page.locator("#email").fill("admin@example.test");
  await page.locator("#password").fill("test-only");
  await page.locator("#login-button").click();
  await page.locator("#dashboard").waitFor({ state: "visible" });
  await page.getByText("Saved jobs loaded: 0.").waitFor();
  assert.equal(await page.locator("#agent-prompt").isDisabled(), true);
  assert.equal(await page.evaluate(noHorizontalOverflow), true);
  await page.screenshot({ path: "agent-previews/desktop.png", fullPage: true });
  await page.locator("#sidebar-toggle").click();
  assert.equal(await page.locator("#sidebar-toggle").getAttribute("aria-expanded"), "false");
  await page.locator("#discover-button").click();
  await page.locator("#job-location").fill("Germany");
  await page.locator("#job-search-button").click();
  await page.locator("#job-results").getByText(sample.title).waitFor();
  await page.getByRole("button", { name: "Save job", exact: true }).click();
  await page.locator("#job-action-status").filter({ hasText: "Job saved. 1 saved." }).waitFor();
  await page.locator("#nav-saved").click();
  await page.locator("#saved-results").getByText(sample.title).waitFor();
  await page.getByRole("button", { name: "Remove", exact: true }).click();
  await page.locator("#saved-status").filter({ hasText: "Job removed. 0 saved." }).waitFor();
  await page.locator("#nav-applications").click();
  assert.equal(await page.locator("#applications-view").isVisible(), true);
  await page.locator("#nav-agent").click();
  assert.equal(await page.getByText("Job removed from shortlist.").isVisible(), true);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.locator("#sidebar-toggle").click();
  assert.equal(await page.evaluate(noHorizontalOverflow), true);
  await page.screenshot({ path: "agent-previews/mobile.png", fullPage: true });
  await page.locator("#sidebar-toggle").click();
  assert.equal(await page.locator("#sidebar-nav").isVisible(), false);
  await page.locator("#sidebar-toggle").click();
  await page.locator("#logout-button").click();
  await page.locator("#login-panel").waitFor({ state: "visible" });
  assert.equal(await page.locator("#activity-list li").count(), 0);
  assert.equal(await page.locator("#job-results .job-card").count(), 0);
  assert.deepEqual(errors, []);
}

async function run() {
  const server = spawn("python3", ["-m", "http.server", "8765", "--bind", "127.0.0.1", "--directory", "frontend"], { stdio: "ignore" });
  let browser;
  try {
    await waitForServer();
    await mkdir("agent-previews", { recursive: true });
    browser = await chromium.launch();
    const page = await browser.newPage({ viewport: { width: 1440, height: 1000 } });
    await testDashboard(page);
    console.log("Browser smoke test passed: desktop/mobile, navigation, authenticated job actions and logout.");
  } finally {
    if (browser) await browser.close();
    server.kill();
  }
}

function fail(error) {
  console.error(error);
  process.exitCode = 1;
}

run().catch(fail);
