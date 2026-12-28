import * as api from "./agent-api.js";
import { openJobFinder, clearJobFinder } from "./jobs.js";
import { openCareer, clearCareer } from "./career.js";
import { stopVoice } from "./voice.js";
import { initAccountUI, resetAccountUI, setAccountOwner, loadRegistrations } from "./account-ui.js";

const loginPanel = document.getElementById("login-panel");
const dashboardPanel = document.getElementById("dashboard");
const form = document.getElementById("login-form");
const email = document.getElementById("email");
const password = document.getElementById("password");
const loginButton = document.getElementById("login-button");
const logoutButton = document.getElementById("logout-button");
const status = document.getElementById("status");

const sessionStorageKey = "id7m.admin.session.v1";
const maxSessionMilliseconds = 15 * 60 * 1000;
const maxTabMilliseconds = 24 * 60 * 60 * 1000;
const viewStorageKey = "id7m.admin.view.v1";
let accessToken = "";
let activeSession = null;
let renewPromise = null;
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
  { view: "registrations-view", nav: "nav-registrations", heading: "registrations-title" },
];

function showSection(view, focusHeading = true) {
  if (view !== "agent-view") {stopVoice();}
  for (const section of sections) {
    const active = section.view === view;
    document.getElementById(section.view).hidden = !active;
    const nav = document.getElementById(section.nav);
    if (active) nav.setAttribute("aria-current", "page");
    else nav.removeAttribute("aria-current");
    if (active && focusHeading) document.getElementById(section.heading).focus();
  }
  if (view === "registrations-view") loadRegistrations();
}

function navigateTo(view) {
  if (dashboardPanel.hidden) return;
  if (!availableView(view)) return;
  showSection(view);
  try { window.sessionStorage.setItem(viewStorageKey, view); } catch { /* optional storage */ }
}

function availableView(view) {
  const section = sections.find(function matchSection(section) { return section.view === view; });
  return Boolean(section && !document.getElementById(section.nav).hidden);
}

function restoreView() {
  let view = "agent-view";
  try { view = window.sessionStorage.getItem(viewStorageKey) || view; } catch { /* optional storage */ }
  showSection(availableView(view) ? view : "agent-view", false);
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
  document.getElementById("restore-screen").hidden = true;
  status.textContent = message;
  status.hidden = !message;
}

// Keep only an already verified, short-lived bearer token in this tab's storage.
// Storage can be unavailable in privacy-restricted browsers; sign-in still works.
function forgetStoredSession() {
  try {
    window.sessionStorage.removeItem(sessionStorageKey);
    window.sessionStorage.removeItem(viewStorageKey);
  } catch { /* optional storage */ }
}

function rememberSession(session) {
  try {
    window.sessionStorage.setItem(sessionStorageKey, JSON.stringify(session));
  } catch { /* page-memory session continues */ }
}

function readStoredSession() {
  try {
    const raw = window.sessionStorage.getItem(sessionStorageKey);
    if (!raw) return null;
    const session = JSON.parse(raw);
    const now = Date.now();
    const renewable = session && typeof session.refreshToken === "string" &&
      session.refreshToken.length === 66 && Number.isFinite(session.sessionExpiresAt) &&
      session.sessionExpiresAt > now && session.sessionExpiresAt <= now + maxTabMilliseconds;
    if (!session || typeof session.token !== "string" || !session.token ||
        session.token.length > 4096 || !Number.isFinite(session.expiresAt) ||
        session.expiresAt > now + maxSessionMilliseconds ||
        (!renewable && (session.refreshToken || session.expiresAt <= now))) {
      forgetStoredSession();
      return null;
    }
    return session;
  } catch {
    forgetStoredSession();
    return null;
  }
}

function clearSession(message, preserveStoredSession = false) {
  sessionVersion++;
  if (!preserveStoredSession) forgetStoredSession();
  clearJobFinder();
  clearCareer();
  resetAccountUI();
  document.getElementById("nav-sources").hidden = true;
  document.getElementById("nav-resume").hidden = true;
  accessToken = "";
  activeSession = null;
  renewPromise = null;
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
  const version = sessionVersion;
  function tokenProvider() { return getSessionToken(version); }
  if (data.phase >= 2) openJobFinder(tokenProvider, recordActivity);
  if (data.phase >= 3) {
    document.getElementById("nav-sources").hidden = false;
    document.getElementById("nav-resume").hidden = false;
    openCareer(tokenProvider, navigateTo.bind(null,"agent-view"), navigateTo.bind(null,"sources-view"));
  }
  const openUsers = setAccountOwner(user, tokenProvider);
  restoreView();
  if (openUsers) navigateTo("registrations-view");
  else document.getElementById("dashboard-title").focus();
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

function validToken(response) {
  return response && typeof response.access_token === "string" && response.access_token &&
    response.access_token.length <= 4096 && Number.isFinite(response.expires_in) && response.expires_in > 0;
}

function sessionFromLogin(response, startedAt) {
  if (!validToken(response)) throw new Error("Invalid session response.");
  const session = { token: response.access_token, expiresAt: startedAt + Math.min(response.expires_in * 1000, maxSessionMilliseconds) };
  if (response.refresh_token !== undefined) {
    if (typeof response.refresh_token !== "string" || response.refresh_token.length !== 66 ||
        !Number.isFinite(response.session_expires_in) || response.session_expires_in <= 0) throw new Error("Invalid tab session response.");
    session.refreshToken = response.refresh_token;
    session.sessionExpiresAt = startedAt + Math.min(response.session_expires_in * 1000, maxTabMilliseconds);
  }
  return session;
}

function scheduleSession(version, retryDelay) {
  clearTimeout(expiryTimer);
  if (!activeSession || version !== sessionVersion) return;
  const now = Date.now();
  const end = activeSession.refreshToken ? activeSession.sessionExpiresAt : activeSession.expiresAt;
  if (end <= now) { expireSession(); return; }
  const delay = activeSession.refreshToken && end - now > 60000
    ? Math.min(end - now, retryDelay ?? Math.max(1000, activeSession.expiresAt - now - 60000))
    : end - now;
  expiryTimer = setTimeout(function sessionTimer() {
    if (version !== sessionVersion || !activeSession) return;
    if (!activeSession.refreshToken || Date.now() >= activeSession.sessionExpiresAt) {
      expireSession();
      return;
    }
    getSessionToken(version).then(function reschedule() {
      if (version === sessionVersion && activeSession) scheduleSession(version);
    }).catch(function retry(error) {
      if (version === sessionVersion && activeSession && error.status !== 401 && error.status !== 403) scheduleSession(version, 30000);
    });
  }, delay);
}

function installSession(session, version) {
  activeSession = session;
  accessToken = session.token;
  scheduleSession(version);
}

async function renewSession(version) {
  if (renewPromise) return renewPromise;
  const session = activeSession;
  if (!session?.refreshToken || session.sessionExpiresAt <= Date.now()) {
    expireSession();
    throw new Error("Session expired. Please sign in again.");
  }
  const startedAt = Date.now();
  async function refresh() {
    try {
      const response = await api.refreshTab(session.refreshToken);
      if (version !== sessionVersion) throw new Error("Session closed.");
      if (!validToken(response)) throw new Error("Invalid session response.");
      const expiresAt = Math.min(session.sessionExpiresAt, startedAt + Math.min(response.expires_in * 1000, maxSessionMilliseconds));
      if (expiresAt <= Date.now()) { expireSession(); throw new Error("Session expired."); }
      installSession({ ...session, token: response.access_token, expiresAt }, version);
      rememberSession(activeSession);
      return accessToken;
    } catch (error) {
      if (version === sessionVersion && (error.status === 401 || error.status === 403)) expireSession();
      throw error;
    } finally {
      if (version === sessionVersion) renewPromise = null;
    }
  }
  renewPromise = refresh();
  return renewPromise;
}

async function getSessionToken(version) {
  if (version !== sessionVersion || !activeSession) throw new Error("Session closed.");
  const now = Date.now();
  if (activeSession.refreshToken && activeSession.sessionExpiresAt > now) {
    if (activeSession.expiresAt <= now || (activeSession.expiresAt - now <= 60000 && activeSession.sessionExpiresAt - now > 60000)) return renewSession(version);
    return activeSession.token;
  }
  if (activeSession.expiresAt <= now || activeSession.refreshToken) {
    expireSession();
    throw new Error("Session expired. Please sign in again.");
  }
  return activeSession.token;
}

async function verifySession(token, version) {
  // Both requests independently validate the bearer token on the server.
  // Start together to avoid paying two sequential network round trips.
  const [user, data] = await Promise.all([api.identity(token), api.dashboard(token)]);
  if (version !== sessionVersion) return null;
  if (user.role !== "admin") {
    const error = new Error("Administrator access required.");
    error.status = 403;
    throw error;
  }

  return { user, data };
}

async function signIn(event) {
  event.preventDefault();
  if (!api.agentAPIAvailable || loginButton.disabled) return;
  forgetStoredSession();
  loginButton.disabled = true;
  showStatus("Signing in…");
  const version = ++sessionVersion;
  const startedAt = Date.now();
  const enteredPassword = password.value;
  password.value = "";
  try {
    const response = await api.tabLogin(email.value, enteredPassword);
    if (version !== sessionVersion) return;
    installSession(sessionFromLogin(response, startedAt), version);
    const token = await getSessionToken(version);
    const verified = await verifySession(token, version);
    if (!verified || version !== sessionVersion) return;
    rememberSession(activeSession);
    form.reset();
    renderDashboard(verified.user, verified.data);
  } catch (error) {
    if (version === sessionVersion) clearSession(error.message || "Unable to sign in.");
  }
}

async function restoreSession() {
  if (!api.agentAPIAvailable) {
    forgetStoredSession();
    return;
  }
  const session = readStoredSession();
  if (!session) return;
  loginButton.disabled = true;
  loginPanel.hidden = true;
  showStatus("");
  document.getElementById("restore-screen").hidden = false;
  const version = ++sessionVersion;
  try {
    // Delay scheduling until verification so a reload and timer cannot race.
    activeSession = session;
    accessToken = session.token;
    const token = await getSessionToken(version);
    const verified = await verifySession(token, version);
    if (!verified || version !== sessionVersion) return;
    scheduleSession(version);
    form.reset();
    renderDashboard(verified.user, verified.data);
  } catch (error) {
    if (version !== sessionVersion) return;
    if (error.status === 401 || error.status === 403 || !activeSession) {
      clearSession(error.message || "Unable to restore session.");
    } else {
      clearSession("Unable to verify session. Refresh to retry or sign in again.", true);
    }
  }
}

async function signOut() {
  if (!activeSession) return;
  const session = activeSession;
  clearSession("Signing out…");
  loginButton.disabled = true;
  const version = sessionVersion;
  try {
    if (session.refreshToken) await api.endTab(session.refreshToken);
    else await api.logout(session.token);
    if (version === sessionVersion) showStatus("Signed out.");
  } catch {
    if (version === sessionVersion) showStatus("Local session cleared. Server logout could not be confirmed.");
  } finally {
    if (version === sessionVersion) loginButton.disabled = !api.agentAPIAvailable;
  }
}

function leavePage() {
  // Hide private data on navigation, including the back/forward cache.
  // Retain the previously verified token for a same-tab reload only.
  clearSession("", true);
}

function restorePage(event) {
  if (!event.persisted) return;
  clearSession("", true);
  return restoreSession();
}

bindNavigation();
form.addEventListener("submit", signIn);
logoutButton.addEventListener("click", signOut);
window.addEventListener("pagehide", leavePage);
window.addEventListener("pageshow", restorePage);
clearSession(api.agentAPIAvailable ? "" : "AI Agent unavailable until a secure backend API is configured.", true);
if (initAccountUI()) forgetStoredSession();
else restoreSession();




