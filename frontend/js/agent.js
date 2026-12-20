import * as api from "./agent-api.js";
import { openJobFinder, clearJobFinder } from "./jobs.js";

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

function showStatus(message) {
  status.textContent = message;
}

function clearSession(message) {
  sessionVersion++;
  clearJobFinder();
  accessToken = "";
  clearTimeout(expiryTimer);
  form.reset();
  document.getElementById("identity").textContent = "";
  document.getElementById("phase").textContent = "";
  document.getElementById("automation").textContent = "";
  document.getElementById("modules").replaceChildren();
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
  if (data.phase >= 2) openJobFinder(accessToken);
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

form.addEventListener("submit", signIn);
logoutButton.addEventListener("click", signOut);
window.addEventListener("pagehide", leavePage);
window.addEventListener("pageshow", restorePage);
clearSession(api.agentAPIAvailable ? "" : "AI Agent unavailable until a secure backend API is configured.");
