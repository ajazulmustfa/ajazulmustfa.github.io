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
let approvedRegistrations = [];
let isOwner = true;
let phase = 2;
let resume = "";
let messages = [];
let releaseIdentity = null;
let identityGate = null;
let chatGate = null;
const advancedJob = { ...sample, id: 11, provider:"ashby", date:sample.publishedAt,dateKind:"published or republished" };
const careerState = {sources:[],runs:[],jobs:[],applications:[],aiAvailable:true,chatDiscoveryAvailable:true,pdfAvailable:false,workerEnabled:true,
  tracking:{enabled:false,configured:true,lastScan:null,result:"never",replies:[]},
  dailyReports:[{date:"2026-12-24",discoveryRuns:1,reportedMatches:3,draftsReady:1,attempts:1,emailAccepted:1,portalAccepted:0,reservedOrUnclear:0,skipped:0,replies:0,possibleInterviews:0,possibleRejections:0},
    {date:"2026-12-23",discoveryRuns:2,reportedMatches:5,draftsReady:2,attempts:2,emailAccepted:0,portalAccepted:1,reservedOrUnclear:0,skipped:1,replies:0,possibleInterviews:0,possibleRejections:0}],
  portalApply:{enabled:false,authorizedBoards:["example"],resumeReady:true,dailyLimit:1,boards:"",attempts:0,sent:0,uncertain:0,skipped:0},
  emailApply:{enabled:false,configured:true,resumeReady:true,dailyLimit:1,recipients:"",attempts:0,sent:0,uncertain:0,skipped:0},
  preparation:{enabled:false,dailyLimit:3,attempts:0,ready:0,running:0,retry:0,failed:0,cancelled:0},
  settings:{enabled:false,intervalHours:24,filters:{location:"",workplace:"",minYears:2,maxYears:3,hours:72,includeUnknownDate:false}}};

let savedProfile = {profile:{},revision:0};
let savedDraft = {content:"",revision:0};
function mockCareer(route,path) {
  const method = route.request().method();
  const body = method === "POST" ? route.request().postDataJSON() : null;
  if(path.endsWith("/state")) return careerState;
  if(path.endsWith("/profile")) {
    if(method==="POST") { assert.equal(body.revision,savedProfile.revision); savedProfile={profile:body.profile,revision:body.revision+1}; }
    return savedProfile;
  }
  if(path.endsWith("/applications/1/draft")) {
    if(method==="POST") { assert.equal(body.revision,savedDraft.revision); savedDraft={content:body.content,revision:body.revision+1}; }
    return savedDraft;
  }
  if(path.endsWith("/sources")) {
    assert.equal(body.confirmed,true);
    careerState.sources.push({...body,id:careerState.sources.length+1,verifiedAt:sample.publishedAt});
  } else if(path.endsWith("/tracking")) {
    if(body.enabled) assert.equal(body.consent,true);
    careerState.tracking={...careerState.tracking,...body};
    if(body.enabled) careerState.tracking.replies=[{applicationId:1,kind:"possible_interview",subject:"Interview invitation <b>fixture</b>",receivedAt:"2026-12-24T04:00:00Z"}];
  } else if(path.endsWith("/tracking/clear")) {
    careerState.tracking={...careerState.tracking,enabled:false,replies:[]};
  } else if(path.endsWith("/portal-apply")) {
    careerState.portalApply={...careerState.portalApply,...body};
  } else if(path.endsWith("/email-apply")) {
    if(body.enabled) {
      assert.equal(body.consent,true);
      assert.equal(body.dailyLimit,1);
      assert.equal(body.recipients,"ashby:example=careers@example.com");
    }
    careerState.emailApply={...careerState.emailApply,...body};
  } else if(path.endsWith("/preparation")) {
    assert.equal(body.resumeConsent,body.enabled);
    assert.equal(body.dailyLimit,3);
    careerState.preparation={...careerState.preparation,enabled:body.enabled};
  } else if(path.endsWith("/settings")) {
    careerState.settings = {...body,nextRunAt:sample.publishedAt};
  } else if(path.endsWith("/discovery")) {
    assert.equal(body.hours,72);
    careerState.runs = [{id:1,status:"complete",createdAt:sample.publishedAt,boards:1,successful:1,matches:1,warnings:[]}];
    careerState.jobs = [advancedJob];
  } else if(path.endsWith("/applications")) {
    assert.equal(body.id,11);
    careerState.applications = [{id:1,job:advancedJob,status:"review",notes:""}];
  } else if(path.endsWith("/applications/prepare")) {
    assert.equal(body.id,1);
    assert.equal(body.resumeConsent,true);
    return {draft:"Eligibility review: Go evidence. Cover letter draft (test only)."};
  } else if(path.endsWith("/applications/update")) {
    if (body.status === "applied") assert.equal(body.confirmedSubmitted,true);
    careerState.applications[0].status=body.status;
  } else if(path.endsWith("/resume")) {
    if(method==="POST") resume=body.content;
    return {content:resume};
  } else if(path.endsWith("/messages")) {
    if(method==="POST") {
      if (body.message === "Find Go jobs now") {
        assert.equal(body.resumeConsent,false);
        assert.equal(body.discovery.minYears,2);
        assert.equal(body.discovery.maxYears,3);
        assert.equal(body.discovery.hours,72);
        careerState.runs.unshift({id:2,status:"queued",createdAt:sample.publishedAt,boards:0,successful:0,matches:0,warnings:[]});
        messages.push({role:"user",content:body.message},{role:"assistant",content:"Fresh Go job search queued successfully."});
        return messages;
      }
      assert.equal(body.resumeConsent,true);
      assert.equal(body.discovery,undefined);
      messages=[{role:"user",content:body.message},{role:"assistant",content:"Mock provider response for browser test."}];
    }
    return messages;
  } else throw new Error("Unexpected V1 test route: "+path);
  return {status:"success"};
}

async function mockAPI(route) {
  const path = new URL(route.request().url()).pathname;
  if (!path.endsWith("/login") && !["/auth/forgot-password","/auth/register","/auth/reset-password"].some(function matches(suffix){return path.endsWith(suffix);})) {
    assert.equal(route.request().headers().authorization, "Bearer test-token");
  }
  let json;
  if (path.endsWith("/login")) json = { access_token: "test-token", expires_in: 900 };
  else if (path.endsWith("/me")) {
    if(identityGate)await identityGate;
    json = { email: "admin@example.test", role: "admin", owner: isOwner };
  }
  else if (path.endsWith("/auth/forgot-password")) {
    assert.equal(route.request().postDataJSON().email,"admin@example.test");
    json={status:"accepted"};
  } else if(path.endsWith("/auth/register")) {
    const body=route.request().postDataJSON();
    assert.deepEqual(body,{name:"New Administrator",email:"new@example.test"});
    approvedRegistrations=[{id:42,name:body.name,email:body.email,status:"pending"}];
    json={status:"accepted"};
  } else if(path.endsWith("/auth/reset-password")) {
    assert.deepEqual(route.request().postDataJSON(),{token:"A".repeat(43),password:"test-new-password"});
    json={status:"success"};
  } else if(path.endsWith("/auth/registrations/decision")) {
    assert.deepEqual(route.request().postDataJSON(),{id:42,action:"approve"});
    approvedRegistrations[0].status="approved";
    json={status:"success",account:approvedRegistrations[0]};
  } else if(path.endsWith("/auth/registrations")) {
    json={accounts:approvedRegistrations,mailConfigured:true};
  } else if (path.endsWith("/agent")) {
    json = { phase, automation: "disabled", modules: [
      { name: "Job finder", status: "available" },
      { name: "Resume matching", status: "planned" },
      { name: "Application tracker", status: "planned" },
      { name: "Application automation", status: "planned" },
    ] };
  } else if (path.includes("/career/")) {
    if(chatGate&&path.endsWith("/messages")&&route.request().method()==="POST")await chatGate;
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

// Read both elements in one browser task, not two asynchronous visibility snapshots.
async function waitForVisibleFace(page,canvasId,fallbackId) {
  await page.waitForFunction(function faceVisible(ids){
    const canvas=document.getElementById(ids.canvasId);
    const fallback=document.getElementById(ids.fallbackId);
    function visible(node){
      if(!node||node.hidden)return false;
      const rect=node.getBoundingClientRect();
      const style=getComputedStyle(node);
      return rect.width>0&&rect.height>0&&style.visibility==="visible"&&style.display!=="none";
    }
    return (canvas?.dataset.rendered==="true"&&visible(canvas))||visible(fallback);
  },{canvasId,fallbackId},{timeout:10000});
}

// Check real drag input and the rendered orbit, including reduced-motion mode.
async function testOrbitControls(page,canvasId) {
  const supported=await page.evaluate(function webglAvailable(){
    const gl=document.createElement("canvas").getContext("webgl2");
    if(!gl)return false;
    gl.getExtension("WEBGL_lose_context")?.loseContext();
    return true;
  });
  if(!supported){
    console.log("WebGL2 unavailable; existing visible fallback checks apply.");
    return;
  }
  const canvas=page.locator("#"+canvasId);
  await page.waitForFunction(function rendered(id){
    return document.getElementById(id)?.dataset.rendered==="true";
  },canvasId,{timeout:15000});
  await page.emulateMedia({reducedMotion:"reduce"});
  await canvas.scrollIntoViewIfNeeded();
  const bounds=await canvas.boundingBox();
  const y=bounds.y+bounds.height*.5;
  const left=bounds.x+bounds.width*.25,right=bounds.x+bounds.width*.75;
  async function halfTurn(){
    await page.mouse.move(left,y);
    await page.mouse.down();
    await page.mouse.move(right,y,{steps:8});
    await page.mouse.up();
  }
  await canvas.focus();
  await page.keyboard.press("Home");
  await halfTurn();
  await page.waitForFunction(function turned(id){
    return Math.abs(Number(document.getElementById(id).dataset.orbitYaw)-Math.PI)<.08;
  },canvasId);
  await halfTurn();
  await page.waitForFunction(function fullTurn(id){
    const angle=Number(document.getElementById(id).dataset.orbitYaw);
    return Math.min(angle,2*Math.PI-angle)<.08;
  },canvasId);
  await page.keyboard.press("ArrowRight");
  await page.waitForFunction(function keyboardTurn(id){
    const angle=Number(document.getElementById(id).dataset.orbitYaw);
    return Math.abs(angle-Math.PI/12)<.08;
  },canvasId);
  await page.mouse.dblclick(bounds.x+bounds.width*.5,y);
  await page.waitForFunction(function reset(id){
    return Number(document.getElementById(id).dataset.orbitYaw)===0;
  },canvasId);
  assert.equal(await canvas.evaluate(function baseHidden(node){
    return getComputedStyle(node.parentElement.querySelector(".holo-base")).display==="none";
  }),true);
  await page.emulateMedia({reducedMotion:"no-preference"});
}

async function testLoginDesign(page) {
  await waitForVisibleFace(page,"login-robot-avatar","login-avatar-fallback");
  assert.equal(await page.locator('a[href$="credits.html"],script[src*="human-avatar"]').count(),0);
  assert.equal(await page.locator('img[src*="id7m-real-portrait"],video[src*="id7m-idle"]').count(),0);
  assert.equal(await page.evaluate(noHorizontalOverflow),true);
  for(const viewport of [{width:1440,height:900},{width:1280,height:720}]){
    await page.setViewportSize(viewport);
    assert.equal(await page.locator("#login-panel").evaluate(function fullScreen(node){
      const rect=node.getBoundingClientRect();
      return rect.x===0&&rect.y===0&&Math.abs(rect.width-innerWidth)<2&&rect.height>=innerHeight-2&&document.documentElement.scrollHeight<=innerHeight+2;
    }),true);
  }
  await page.setViewportSize({width:1440,height:1000});
  await testOrbitControls(page,"login-robot-avatar");
  await page.screenshot({path:"agent-previews/login-desktop.png",fullPage:true});
  await page.setViewportSize({width:390,height:844});
  assert.equal(await page.evaluate(noHorizontalOverflow),true);
  await waitForVisibleFace(page,"login-robot-avatar","login-avatar-fallback");
  assert.equal(await page.locator("#login-button").isVisible(),true);
  await page.screenshot({path:"agent-previews/login-mobile.png",fullPage:true});
  await page.setViewportSize({width:1440,height:1000});
}

function installVoiceMocks() {
  class FakeRecognition {
    start() {
      window.mockRecognition = this;
      this.onstart();
    }
    abort() { this.aborted = true; if (this.onend) this.onend(); }
  }
  class FakeUtterance { constructor(text) { this.text = text; } }
  Object.defineProperty(window,"SpeechRecognition",{value:FakeRecognition,configurable:true});
  Object.defineProperty(window,"SpeechSynthesisUtterance",{value:FakeUtterance,configurable:true});
  Object.defineProperty(window,"speechSynthesis",{value:{
    getVoices() { return []; },
    speak(utterance) { window.mockUtterance=utterance; utterance.onstart(); },
    cancel() { window.mockUtterance=null; }
  },configurable:true});
}

async function testVoiceConsole(page) {
  await page.waitForFunction(function avatarLoaded() {
    const status=document.getElementById("avatar-render-status").textContent;
    return status.includes("active")||status.includes("unavailable");
  });
  await waitForVisibleFace(page,"robot-avatar","avatar-fallback");
  assert.equal(await page.locator('a[href$="credits.html"],script[src*="human-avatar"]').count(),0);
  await testOrbitControls(page,"robot-avatar");
  assert.equal(await page.locator("#portrait-test").count(),0);
  await page.locator("#voice-test").click();
  assert.equal(await page.locator("#voice-console").getAttribute("data-voice-state"),"speaking");
  await page.locator("#holo-state").filter({hasText:"Speaking"}).waitFor();
  assert.equal(await page.evaluate(function locale(){return window.mockUtterance.lang;}),"hi-IN");
  await page.locator("#voice-read").click();
  assert.equal(await page.locator("#voice-console").getAttribute("data-voice-state"),"idle");
  await page.locator("#voice-mic").click();
  assert.equal(await page.locator("#voice-console").getAttribute("data-voice-state"),"listening");
  await page.locator("#holo-state").filter({hasText:"Listening"}).waitFor();
  await page.emulateMedia({reducedMotion:"reduce"});
  assert.equal(await page.locator(".voice-wave i").first().evaluate(function animation(node){return getComputedStyle(node).animationName;}),"none");
  await page.emulateMedia({reducedMotion:"no-preference"});
  await page.evaluate(function transcript(){
    const result=[{transcript:"open saved jobs"}]; result.isFinal=true;
    window.mockRecognition.onresult({resultIndex:0,results:[result]});
    window.mockRecognition.onend();
  });
  assert.equal(await page.locator("#voice-transcript").inputValue(),"open saved jobs");
  assert.equal(await page.locator("#agent-view").isVisible(),true);
  await page.locator("#voice-use").click();
  await page.locator("#saved-view").waitFor();
  await page.locator("#nav-agent").click();
  await page.locator("#voice-mic").click();
  await page.evaluate(function deny(){window.mockRecognition.onerror({error:"not-allowed"});});
  await page.locator("#voice-status").filter({hasText:"denied"}).waitFor();
  await page.locator("#voice-transcript").fill("Find Go jobs");
  await page.locator("#voice-use").click();
  await page.locator("#voice-status").filter({hasText:"AI provider is not ready"}).waitFor();
  await page.locator("#voice-transcript").fill("");
}

async function testDashboard(page) {
  const errors = [];
  function recordError(error) { errors.push(error.message); }
  page.on("pageerror", recordError);
  await page.addInitScript(installVoiceMocks);
  await page.route(/\/(?:auth|admin)\//, mockAPI);
  await page.goto("http://127.0.0.1:8765/agent/");
  await page.locator("#login-button").waitFor({ state: "visible" });
  assert.equal(await page.locator("#dashboard").isVisible(), false);
  await testLoginDesign(page);
  await page.locator("#email").fill("admin@example.test");
  await page.locator("#password").fill("test-only");
  await page.locator("#login-button").click();
  await page.locator("#dashboard").waitFor({ state: "visible" });
  assert.equal(await page.locator(".agent-mark.holo-icon").isVisible(), true);
  await page.getByText("Saved jobs loaded: 0.").waitFor();
  await testVoiceConsole(page);
  await page.locator("#nav-applications").click();
  // Simulate a real browser reload: do not fill or submit the login form.
  const expiresAt = await page.evaluate(function readExpiry() {
    return JSON.parse(sessionStorage.getItem("id7m.admin.session.v1")).expiresAt;
  });
  identityGate = new Promise(function hold(resolve){releaseIdentity=resolve;});
  const dashboardRequest=page.waitForRequest(function dashboardRoute(request){return new URL(request.url()).pathname.endsWith("/admin/agent");});
  try {
    await page.reload({waitUntil:"domcontentloaded"});
    // Dashboard request must begin while /auth/me is still deliberately blocked.
    await dashboardRequest;
    assert.equal(await page.locator("#dashboard").isVisible(),false);
    assert.equal(await page.locator("#restore-screen").isVisible(),true);
  } finally {
    releaseIdentity();identityGate=null;releaseIdentity=null;
  }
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
  for(const viewport of [{width:1440,height:900},{width:1280,height:720}]){
    await page.setViewportSize(viewport);
    assert.equal(await page.evaluate(function fits(){return document.documentElement.scrollHeight<=innerHeight+2;}),true);
    await waitForVisibleFace(page,"robot-avatar","avatar-fallback");
  }
  await page.setViewportSize({width:1440,height:1000});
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
  await page.locator("#voice-transcript").fill("private draft");
  await page.locator("#voice-mic").click();
  await page.locator("#logout-button").click();
  assert.equal(await page.locator("#voice-transcript").inputValue(),"");
  assert.equal(await page.locator("#voice-console").getAttribute("data-voice-state"),"idle");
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
  await page.addInitScript(installVoiceMocks);
  await page.route(/\/(?:auth|admin)\//,mockAPI);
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
  await page.locator("#starter-sources").getByText("Canonical", {exact:false}).waitFor();
  page.once("dialog", function approveStarter(dialog) { return dialog.accept(); });
  await page.locator("#add-starter-sources").click();
  await page.locator("#starter-status").filter({hasText:"8 boards verified and added"}).waitFor();
  assert.equal(careerState.sources.length,9);
  page.once("dialog", function approveNextBatch(dialog) { return dialog.accept(); });
  await page.locator("#add-starter-sources").click();
  await page.locator("#starter-status").filter({hasText:"8 boards verified and added"}).waitFor();
  await page.locator("#source-list").getByText("Extreme Networks",{exact:true}).waitFor();
  assert.equal(careerState.sources.length,17);
  await page.locator("#schedule-enabled").check();
  await page.locator("#save-schedule").click();
  await page.locator("#schedule-status").filter({hasText:"Schedule saved"}).waitFor();
  await page.locator("#schedule-summary").filter({hasText:"Recurring discovery enabled"}).waitFor();
  await page.locator("#nav-opportunities").click();
  await page.locator("#find-career-jobs").click();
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
  await page.locator("#nav-applications").click();
  await page.locator("#preparation-consent").check();
  page.once("dialog", function authorizePreparation(dialog) { return dialog.accept(); });
  await page.locator("#save-preparation").click();
  await page.locator("#preparation-summary").filter({hasText:"Enabled (drafts only)"}).waitFor();
  assert.equal(careerState.applications[0].status,"approved");
  await page.locator("#email-recipients").fill("ashby:example=careers@example.com");
  await page.locator("#email-consent").check();
  page.once("dialog", function approveEmailApply(dialog) { return dialog.accept(); });
  await page.locator("#enable-email-apply").click();
  await page.locator("#email-apply-summary").filter({hasText:"Enabled (eligible email applications only)"}).waitFor();
  assert.equal(careerState.applications[0].status,"approved");
  await page.locator("#stop-email-apply").click();
  await page.locator("#email-apply-summary").filter({hasText:"Off ·"}).waitFor();
  await page.locator("#portal-boards").fill("example");
  await page.locator("#portal-consent").check();
  page.once("dialog", function approvePortalApply(dialog) { return dialog.accept(); });
  await page.locator("#enable-portal-apply").click();
  await page.locator("#portal-apply-summary").filter({hasText:"Enabled ·"}).waitFor();
  await page.locator("#stop-portal-apply").click();
  await page.locator("#portal-apply-summary").filter({hasText:"Off ·"}).waitFor();
  await page.locator("#daily-reports").filter({hasText:"1 Gmail accepted"}).waitFor();
  await page.locator("#enable-tracking").click();
  await page.locator("#tracking-status").filter({hasText:"Confirm read-only tracking consent"}).waitFor();
  await page.locator("#tracking-consent").check();
  page.once("dialog", function approveTracking(dialog) { return dialog.accept(); });
  await page.locator("#enable-tracking").click();
  await page.locator("#tracking-summary").filter({hasText:"Enabled ·"}).waitFor();
  await page.locator("#tracking-replies").filter({hasText:"Interview invitation <b>fixture</b>"}).waitFor();
  assert.equal(await page.locator("#tracking-replies b").count(),0);
  assert.equal(careerState.applications[0].status,"approved");
  await page.locator(".report-panel").screenshot({path:"agent-previews/daily-report.png"});
  await page.setViewportSize({width:390,height:844});
  assert.equal(await page.evaluate(noHorizontalOverflow),true);
  await page.locator(".tracking-panel").screenshot({path:"agent-previews/recruiter-mobile.png"});
  await page.setViewportSize({width:1440,height:1000});
  await page.locator("#stop-tracking").click();
  await page.locator("#tracking-summary").filter({hasText:"Off ·"}).waitFor();
  page.once("dialog", function clearMatchedReplies(dialog) { return dialog.accept(); });
  await page.locator("#clear-tracking").click();
  await page.locator("#tracking-replies").filter({hasText:"No matched recruiter replies"}).waitFor();
  await page.locator("#stop-preparation").click();
  await page.locator("#preparation-summary").filter({hasText:"Off ·"}).waitFor();
  assert.equal(careerState.preparation.enabled,false);
  await page.locator("#profile-first").fill("Test");
  await page.locator("#save-applicant-profile").click();
  await page.locator("#applicant-profile-status").filter({hasText:"Profile saved across devices"}).waitFor();
  await page.locator("#profile-first").fill("Unsaved edit");
  await page.locator("#load-applicant-profile").click();
  await page.locator("#applicant-profile-status").filter({hasText:"Private profile loaded"}).waitFor();
  assert.equal(await page.locator("#profile-first").inputValue(),"Test");
  page.once("dialog", function approveDraft(dialog) { return dialog.accept(); });
  await page.getByRole("button",{name:"Prepare application with AI"}).click();
  await page.locator("#application-draft-panel").waitFor();
  assert.match(await page.locator("#application-draft").inputValue(), /Cover letter draft/);
  assert.equal(await page.locator("#draft-official-link").getAttribute("href"),sample.applyUrl);
  assert.equal(careerState.applications[0].status,"approved");
  await page.locator("#save-application-draft").click();
  await page.locator("#application-draft-status").filter({hasText:"Draft saved"}).waitFor();
  await page.locator("#close-application-draft").click();
  await page.getByRole("button",{name:"Open saved application draft"}).click();
  await page.locator("#application-draft-status").filter({hasText:"Saved draft loaded"}).waitFor();
  assert.match(await page.locator("#application-draft").inputValue(), /Cover letter draft/);
  await page.locator("#application-id-1").selectOption("applied");
  page.once("dialog", function confirmSubmission(dialog) { return dialog.accept(); });
  await page.getByRole("button",{name:"Save status"}).click();
  await page.locator("#application-status").filter({hasText:"Application status updated"}).waitFor();
  assert.equal(careerState.applications[0].status,"applied");
  await page.locator("#nav-agent").click();
  await page.locator("#voice-transcript").fill("Review opportunity 11");
  await page.locator("#voice-use").click();
  assert.equal(await page.locator("#agent-prompt").inputValue(),"Review opportunity 11");
  await page.locator("#voice-auto").check();
  await page.locator("#resume-consent").check();
  let releaseChat;
  chatGate=new Promise(function holdChat(resolve){releaseChat=resolve;});
  try {
    await page.locator("#chat-send").click();
    await page.locator("#holo-state").filter({hasText:"Thinking"}).waitFor();
  } finally {
    releaseChat();chatGate=null;
  }
  await page.getByText("Mock provider response for browser test.").waitFor();
  await page.locator("#holo-state").filter({hasText:"Speaking"}).waitFor();
  assert.equal(await page.evaluate(function reply(){return window.mockUtterance.text;}),"Mock provider response for browser test.");
  await page.locator("#voice-read").click();
  await page.locator("#agent-prompt").fill("Find Go jobs now");
  await page.locator("#discovery-consent").check();
  await page.locator("#chat-send").click();
  await page.getByText("Fresh Go job search queued successfully.").waitFor();
  assert.equal(await page.locator("#discovery-consent").isChecked(),false);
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
  assert.equal(await page.locator("#application-draft").inputValue(),"");
  assert.equal(await page.locator("#profile-first").inputValue(),"");
  assert.equal(await page.locator("#daily-reports").textContent(),"");
  assert.equal(await page.locator("#tracking-replies").textContent(),"");
}

async function testAccountManagement(page) {
  await page.route(/\/(?:auth|admin)\//,mockAPI);
  await page.goto("http://127.0.0.1:8765/agent/");
  await page.locator("#login-button").waitFor();
  await page.locator("#show-password").click();
  assert.equal(await page.locator("#password").getAttribute("type"),"text");
  await page.locator("#show-password").click();
  await page.locator("#email").fill("admin@example.test");
  await page.locator("#forgot-password-link").click();
  assert.equal(await page.locator("#recovery-email").inputValue(),"admin@example.test");
  await page.locator("#forgot-password-form button[type=submit]").click();
  await page.getByText("If this email has an active account", {exact:false}).waitFor();
  await page.locator("#return-login").click();
  await page.locator("#register-account-link").click();
  await page.locator("#registration-name").fill("New Administrator");
  await page.locator("#registration-email").fill("new@example.test");
  await page.locator("#register-account-form button[type=submit]").click();
  await page.getByText("Request received.",{exact:false}).waitFor();
  await page.goto("http://127.0.0.1:8765/agent/?recovery=1#reset="+"A".repeat(43));
  await page.locator("#reset-password-form").waitFor();
  assert.equal(new URL(page.url()).hash,"");
  await page.locator("#new-password").fill("test-new-password");
  await page.locator("#confirm-password").fill("test-new-password");
  await page.locator("#reset-password-form button[type=submit]").click();
  await page.getByText("Password saved.",{exact:false}).waitFor();
  await page.locator("#email").fill("admin@example.test");
  await page.locator("#password").fill("test-only");
  await page.locator("#login-button").click();
  await page.locator("#nav-registrations").waitFor();
  await page.locator("#nav-registrations").click();
  await page.getByText("New Administrator",{exact:true}).waitFor();
  await page.getByRole("button",{name:"Approve",exact:true}).click();
  await page.getByText("Awaiting activation",{exact:true}).waitFor();
  await page.locator("#logout-button").click();
  assert.equal(await page.locator("#registration-list").textContent(),"");
  isOwner=false;
  await page.locator("#email").fill("admin@example.test");
  await page.locator("#password").fill("test-only");
  await page.locator("#login-button").click();
  await page.locator("#dashboard").waitFor();
  assert.equal(await page.locator("#nav-registrations").isVisible(),false);
  assert.equal(await page.locator("[data-owner-integration]").first().isVisible(),false);
  await page.locator("#logout-button").click();
  isOwner=true;
}

async function run() {
  const server = spawn("python3", ["-m", "http.server", "8765", "--bind", "127.0.0.1", "--directory", "frontend"], { stdio: "ignore" });
  let browser;
  try {
    await waitForServer();
    await mkdir("agent-previews", { recursive: true });
    browser = await chromium.launch(process.env.CHROMIUM_EXECUTABLE ? {executablePath:process.env.CHROMIUM_EXECUTABLE} : {});
    const accounts = await browser.newPage({ viewport: { width: 1440, height: 900 } });
    await testAccountManagement(accounts);
    await accounts.close();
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





