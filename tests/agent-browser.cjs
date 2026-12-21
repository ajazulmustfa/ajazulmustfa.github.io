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
let phase = 2;
let resume = "";
let messages = [];
const advancedJob = { ...sample, id: 11, provider:"ashby", date:sample.publishedAt,dateKind:"published or republished" };
const careerState = {sources:[],runs:[],jobs:[],applications:[],aiAvailable:true,pdfAvailable:false,workerEnabled:true,
  settings:{enabled:false,intervalHours:24,filters:{location:"",workplace:"",minYears:2,maxYears:3,hours:72,includeUnknownDate:false}}};

function mockCareer(route,path) {
  const method = route.request().method();
  const body = method === "POST" ? route.request().postDataJSON() : null;
  if(path.endsWith("/state")) return careerState;
  if(path.endsWith("/sources")) {
    assert.equal(body.confirmed,true);
    careerState.sources = [{...body,id:1,verifiedAt:sample.publishedAt}];
  } else if(path.endsWith("/settings")) {
    careerState.settings = {...body,nextRunAt:sample.publishedAt};
  } else if(path.endsWith("/discovery")) {
    assert.equal(body.hours,72);
    careerState.runs = [{id:1,status:"complete",createdAt:sample.publishedAt,boards:1,successful:1,matches:1,warnings:[]}];
    careerState.jobs = [advancedJob];
  } else if(path.endsWith("/applications")) {
    assert.equal(body.id,11);
    careerState.applications = [{id:1,job:advancedJob,status:"review",notes:""}];
  } else if(path.endsWith("/applications/update")) {
    careerState.applications[0].status=body.status;
  } else if(path.endsWith("/resume")) {
    if(method==="POST") resume=body.content;
    return {content:resume};
  } else if(path.endsWith("/messages")) {
    if(method==="POST") {
      assert.equal(body.resumeConsent,true);
      messages=[{role:"user",content:body.message},{role:"assistant",content:"Mock provider response for browser test."}];
    }
    return messages;
  } else throw new Error("Unexpected V1 test route: "+path);
  return {status:"success"};
}

async function mockAPI(route) {
  const path = new URL(route.request().url()).pathname;
  if (!path.endsWith("/login")) {
    assert.equal(route.request().headers().authorization, "Bearer test-token");
  }
  let json;
  if (path.endsWith("/login")) json = { access_token: "test-token", expires_in: 900 };
  else if (path.endsWith("/me")) json = { email: "admin@example.test", role: "admin" };
  else if (path.endsWith("/agent")) {
    json = { phase, automation: "disabled", modules: [
      { name: "Job finder", status: "available" },
      { name: "Resume matching", status: "planned" },
      { name: "Application tracker", status: "planned" },
      { name: "Application automation", status: "planned" },
    ] };
  } else if (path.includes("/career/")) {
    json = mockCareer(route,path);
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

async function testPasswordControls(page) {
  const calls = [];
  async function passwordRoutes(route) {
    const path = new URL(route.request().url()).pathname;
    assert.ok(path.includes("/auth/password/"));
    calls.push({path,body:route.request().postDataJSON()});
    await route.fulfill({status:204});
  }
  await page.route("**/api/v1/**",passwordRoutes);
  await page.goto("http://127.0.0.1:8765/agent/");
  await page.locator("#login-button").waitFor({state:"visible"});
  await page.locator("#password").fill("private-test-password");
  await page.locator("#show-password").check();
  assert.equal(await page.locator("#password").getAttribute("type"),"text");
  await page.locator("#show-password").uncheck();
  assert.equal(await page.locator("#password").getAttribute("type"),"password");
  await page.locator("#email").fill("admin@example.test");
  await page.locator("#change-password").click();
  assert.equal(await page.locator("#password").inputValue(),"");
  await page.locator("#current-password").fill("old-test-password");
  await page.locator("#change-new-password").fill("new-test-password");
  await page.locator("#change-confirm-password").fill("mismatch-test-password");
  await page.locator("#change-submit").click();
  await page.locator("#status").filter({hasText:"do not match"}).waitFor();
  assert.equal(calls.length,0);
  await page.locator("#change-confirm-password").fill("new-test-password");
  await page.locator("#change-submit").click();
  await page.locator("#status").filter({hasText:"Password updated"}).waitFor();
  assert.equal(await page.locator("#login-form").isVisible(),true);
  assert.equal(calls[0].path,"/api/v1/auth/password/change");
  await page.locator("#forgot-password").click();
  await page.locator("#forgot-email").fill("admin@example.test");
  await page.locator("#send-reset-code").click();
  await page.locator("#reset-form").waitFor({state:"visible"});
  await page.locator("#reset-code").fill("a".repeat(43));
  await page.locator("#reset-new-password").fill("reset-test-password");
  await page.locator("#reset-confirm-password").fill("reset-test-password");
  await page.locator("#reset-submit").click();
  await page.locator("#status").filter({hasText:"Password updated"}).waitFor();
  assert.equal(calls[1].path,"/api/v1/auth/password/forgot");
  assert.equal(calls[2].path,"/api/v1/auth/password/reset");
  assert.equal(await page.locator("#reset-code").inputValue(),"");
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
  await page.locator("#nav-applications").click();
  // Simulate a real browser reload: do not fill or submit the login form.
  const expiresAt = await page.evaluate(function readExpiry() {
    return JSON.parse(sessionStorage.getItem("id7m.admin.session.v1")).expiresAt;
  });
  await page.reload();
  await page.locator("#dashboard").waitFor({state:"visible"});
  await page.locator("#applications-view").waitFor({state:"visible"});
  assert.equal(await page.evaluate(function readExpiry() {
    return JSON.parse(sessionStorage.getItem("id7m.admin.session.v1")).expiresAt;
  }), expiresAt);
  assert.equal(await page.locator("#login-panel").isVisible(), false);
  assert.equal(await page.locator("#applications-view").isVisible(), true);
  await page.locator("#nav-agent").click();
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
  assert.equal(await page.evaluate(function hasStoredSession() {
    return sessionStorage.getItem("id7m.admin.session.v1");
  }), null);
  await page.locator("#status").filter({hasText:"Signed out."}).waitFor();
  await page.reload();
  await page.locator("#login-button").waitFor({state:"visible"});
  assert.equal(await page.locator("#dashboard").isVisible(), false);
  assert.equal(await page.locator("#activity-list li").count(), 0);
  assert.equal(await page.locator("#job-results .job-card").count(), 0);
  assert.deepEqual(errors, []);
}

async function testCareerV1(page) {
  phase = 3;
  await page.route("**/api/v1/**",mockAPI);
  await page.goto("http://127.0.0.1:8765/agent/");
  await page.locator("#email").fill("admin@example.test");
  await page.locator("#password").fill("test-only");
  await page.locator("#login-button").click();
  await page.getByText("Provider configured").waitFor();
  await page.locator("#nav-sources").click();
  await page.locator("#source-company").fill("Example");
  await page.locator("#source-slug").fill("example");
  await page.locator("#source-confirm").check();
  await page.locator("#source-submit").click();
  await page.locator("#source-list").getByText("Example",{exact:true}).waitFor();
  await page.locator("#schedule-enabled").check();
  await page.locator("#save-schedule").click();
  await page.locator("#schedule-status").filter({hasText:"Schedule saved"}).waitFor();
  await page.locator("#schedule-summary").filter({hasText:"Recurring discovery enabled"}).waitFor();
  await page.locator("#run-discovery").click();
  await page.locator("#schedule-status").filter({hasText:"Discovery queued"}).waitFor();
  await page.locator("#nav-opportunities").click();
  await page.locator("#discovered-jobs").getByText(sample.title).waitFor();
  await page.getByRole("button",{name:"Queue for review",exact:true}).click();
  await page.locator("#advanced-action-status").filter({hasText:"Queued for manual review"}).waitFor();
  await page.locator("#nav-applications").click();
  await page.locator("#application-id-1").selectOption("approved");
  await page.getByRole("button",{name:"Save status"}).click();
  await page.locator("#application-status").filter({hasText:"Application status updated"}).waitFor();
  await page.locator("#nav-resume").click();
  await page.locator("#resume-text").fill("Golang backend developer");
  await page.locator("#save-resume").click();
  await page.locator("#resume-status").filter({hasText:"Resume text saved"}).waitFor();
  await page.locator("#nav-agent").click();
  await page.locator("#agent-prompt").fill("Review opportunity 11");
  await page.locator("#resume-consent").check();
  await page.locator("#chat-send").click();
  await page.getByText("Mock provider response for browser test.").waitFor();
  await page.screenshot({path:"agent-previews/v1-desktop.png",fullPage:true});
  await page.setViewportSize({width:390,height:844});
  const overflow = await page.evaluate(function findOverflow() {
    return Array.from(document.querySelectorAll("body *")).filter(function isOverflowing(node) {
      return node.getBoundingClientRect().right > innerWidth + 1;
    }).map(function describe(node) { return node.tagName + "#" + node.id + "." + node.className; });
  });
  assert.equal(await page.evaluate(noHorizontalOverflow),true,JSON.stringify(overflow));
  await page.screenshot({path:"agent-previews/v1-mobile.png",fullPage:true});
  await page.locator("#logout-button").click();
  assert.equal(await page.locator("#chat-history article").count(),0);
  assert.equal(await page.locator("#resume-text").inputValue(),"");
}

async function run() {
  const server = spawn("python3", ["-m", "http.server", "8765", "--bind", "127.0.0.1", "--directory", "frontend"], { stdio: "ignore" });
  let browser;
  try {
    await waitForServer();
    await mkdir("agent-previews", { recursive: true });
    browser = await chromium.launch();
    const passwordPage = await browser.newPage({ viewport: { width: 1440, height: 1000 } });
    await testPasswordControls(passwordPage);
    await passwordPage.close();
    const page = await browser.newPage({ viewport: { width: 1440, height: 1000 } });
    await testDashboard(page);
    const v1 = await browser.newPage({ viewport: { width: 1440, height: 1000 } });
    await testCareerV1(v1);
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
