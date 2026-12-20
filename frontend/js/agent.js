import * as api from "./agent-api.js";
import { openJobFinder, clearJobFinder } from "./jobs.js";
import { openCareer, clearCareer } from "./career.js";

const loginPanel = document.getElementById("login-panel");
const dashboardPanel = document.getElementById("dashboard");
const form = document.getElementById("login-form");
const email = document.getElementById("email");
const password = document.getElementById("password");
const loginButton = document.getElementById("login-button");
const logoutButton = document.getElementById("logout-button");
const status = document.getElementById("status");

let accessToken = "";
let expiryTimer;
let sessionVersion = 0;
let sidebarCollapsed = false;
let activity = [];

const sections = [
  { view: "agent-view", nav: "nav-agent", heading: "agent-heading" },
  { view: "opportunities-view", nav: "nav-opportunities", heading: "jobs-title" },
  { view: "saved-view", nav: "nav-saved", heading: "saved-title" },
  { view: "sources-view", nav: "nav-sources", heading: "sources-title" },
  { view: "resume-view", nav: "nav-resume", heading: "resume-title" },
  { view: "applications-view", nav: "nav-applications", heading: "applications-title" },
];

function showSection(view, focusHeading = true) {
  for (const section of sections) {
    const active = section.view === view;
    document.getElementById(section.view).hidden = !active;
    const nav = document.getElementById(section.nav);
    if (active) nav.setAttribute("aria-current", "page");
    else nav.removeAttribute("aria-current");
    if (active && focusHeading) document.getElementById(section.heading).focus();
  }
}

function navigateTo(view) {
  if (dashboardPanel.hidden) return;
  if ((view === "opportunities-view" || view === "saved-view") &&
      document.getElementById("job-finder").hidden) return;
  showSection(view);
}

function setSidebar(collapsed) {
  sidebarCollapsed = collapsed;
  dashboardPanel.setAttribute("data-collapsed", String(collapsed));
  const toggle = document.getElementById("sidebar-toggle");
  toggle.setAttribute("aria-expanded", String(!collapsed));
}

function toggleSidebar() {
  setSidebar(!sidebarCollapsed);
}

function setJobNavigation(available) {
  for (const id of ["nav-opportunities", "nav-saved", "discover-button", "saved-button"]) {
    document.getElementById(id).hidden = !available;
  }
}

function recordActivity(message) {
  activity.unshift({ message, at: new Date() });
  activity = activity.slice(0, 8);
  renderActivity();
}

function renderActivity() {
  const list = document.getElementById("activity-list");
  list.replaceChildren();
  for (const item of activity) {
    const entry = document.createElement("li");
    const message = document.createElement("strong");
    message.textContent = item.message;
    const time = document.createElement("time");
    time.dateTime = item.at.toISOString();
    time.textContent = item.at.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
    entry.append(message, time);
    list.append(entry);
  }
}

function bindNavigation() {
  for (const section of sections) {
    document.getElementById(section.nav).addEventListener("click", navigateTo.bind(null, section.view));
  }
  document.getElementById("discover-button").addEventListener("click", navigateTo.bind(null, "opportunities-view"));
  document.getElementById("saved-button").addEventListener("click", navigateTo.bind(null, "saved-view"));
  document.getElementById("find-more-button").addEventListener("click", navigateTo.bind(null, "opportunities-view"));
  document.getElementById("sidebar-toggle").addEventListener("click", toggleSidebar);
}

function showStatus(message) {
  status.textContent = message;
  status.hidden = !message;
}

function clearSession(message) {
  sessionVersion++;
  clearJobFinder();
  clearCareer();
  document.getElementById("nav-sources").hidden = true;
  document.getElementById("nav-resume").hidden = true;
  accessToken = "";
  clearTimeout(expiryTimer);
  form.reset();
  document.getElementById("identity").textContent = "";
  document.getElementById("phase").textContent = "";
  document.getElementById("automation").textContent = "";
  document.getElementById("modules").replaceChildren();
  activity = [];
  renderActivity();
  showSection("agent-view", false);
  setSidebar(false);
  setJobNavigation(false);
  dashboardPanel.hidden = true;
  loginPanel.hidden = false;
  loginButton.disabled = !api.agentAPIAvailable;
  logoutButton.disabled = false;
  showStatus(message);
}

function expireSession() {
  clearSession("Session expired. Please sign in again.");
}

function renderDashboard(user, data) {
  document.getElementById("identity").textContent = user.email;
  document.getElementById("phase").textContent = data.phase;
  document.getElementById("automation").textContent = data.automation;
  const modules = document.getElementById("modules");
  modules.replaceChildren();
  for (const item of data.modules) {
    modules.append(createModuleCard(item));
  }
  loginPanel.hidden = true;
  dashboardPanel.hidden = false;
  showSection("agent-view", false);
  setJobNavigation(data.phase >= 2);
  recordActivity("Signed in securely.");
  if (data.phase >= 2) openJobFinder(accessToken, recordActivity);
  if (data.phase >= 3) {
    document.getElementById("nav-sources").hidden = false;
    document.getElementById("nav-resume").hidden = false;
    openCareer(accessToken, navigateTo.bind(null,"agent-view"));
  }
  document.getElementById("dashboard-title").focus();
  showStatus("");
}

function createModuleCard(item) {
  const card = document.createElement("article");
  card.className = "panel module";

  const title = document.createElement("h3");
  title.textContent = item.name;
  const detail = document.createElement("p");
  detail.textContent = item.status;
  detail.setAttribute("data-status", item.status);

  card.append(title, detail);
  return card;
}

function startSession(session, startedAt) {
  if (!session.access_token || !Number.isFinite(session.expires_in) || session.expires_in <= 0) {
    throw new Error("Invalid session response.");
  }
  accessToken = session.access_token;
  const remaining = Math.min(session.expires_in, 900) * 1000 - (Date.now() - startedAt);
  if (remaining <= 0) {
    expireSession();
    return false;
  }
  expiryTimer = setTimeout(expireSession, remaining);
  return true;
}

async function signIn(event) {
  event.preventDefault();
  if (!api.agentAPIAvailable || loginButton.disabled) return;
  loginButton.disabled = true;
  showStatus("Signing in…");
  const version = ++sessionVersion;
  const startedAt = Date.now();
  const enteredPassword = password.value;
  password.value = "";
  try {
    const session = await api.login(email.value, enteredPassword);
    if (version !== sessionVersion) return;
    if (!startSession(session, startedAt)) return;
    const user = await api.identity(accessToken);
    if (version !== sessionVersion) return;
    if (user.role !== "admin") throw new Error("Administrator access required.");
    const data = await api.dashboard(accessToken);
    if (version !== sessionVersion) return;
    form.reset();
    renderDashboard(user, data);
  } catch (error) {
    if (version === sessionVersion) clearSession(error.message || "Unable to sign in.");
  }
}

async function signOut() {
  if (!accessToken) return;
  const token = accessToken;
  clearSession("Signing out…");
  loginButton.disabled = true;
  const version = sessionVersion;
  try {
    await api.logout(token);
    if (version === sessionVersion) showStatus("Signed out.");
  } catch {
    if (version === sessionVersion) {
      showStatus("Local session cleared. Server logout could not be confirmed.");
    }
  } finally {
    if (version === sessionVersion) loginButton.disabled = !api.agentAPIAvailable;
  }
}

function leavePage() {
  clearSession("");
}

function restorePage(event) {
  if (event.persisted) clearSession("Please sign in again.");
}

bindNavigation();
form.addEventListener("submit", signIn);
logoutButton.addEventListener("click", signOut);
window.addEventListener("pagehide", leavePage);
window.addEventListener("pageshow", restorePage);
clearSession(api.agentAPIAvailable ? "" : "AI Agent unavailable until a secure backend API is configured.");
