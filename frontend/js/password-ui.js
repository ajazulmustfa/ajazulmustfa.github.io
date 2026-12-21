import * as api from "./agent-api.js";

const forms = ["login","forgot","reset","change"];
const copy = {
  login: ["Welcome back.", "Sign in with your administrator account."],
  forgot: ["Forgot password?", "Request a one-time code sent to the administrator email."],
  reset: ["Reset password", "Enter the emailed code and choose a new password. The code expires in 10 minutes."],
  change: ["Change password", "Confirm your existing password and choose a new one."],
};
let busy = false;
let generation = 0;
let showStatus;
let onUpdated;

function el(id) { return document.getElementById(id); }

function showMode(mode, address = "") {
  const config = copy[mode];
  for (const name of forms) el(name+"-form").hidden = name !== mode;
  el("back-to-sign-in").hidden = mode === "login";
  el("login-title").textContent = config[0];
  el("login-description").textContent = config[1];
  if (mode !== "login") el(mode+"-email").value = address;
}

function updateVisibility(control, ids) {
  for (const id of ids) el(id).type = el(control).checked ? "text" : "password";
}

function bindVisibility(control, ids) {
  function toggle() { updateVisibility(control, ids); }
  el(control).addEventListener("change", toggle);
}

const visibilityGroups = [
  ["show-password", ["password"]],
  ["show-reset-password", ["reset-new-password","reset-confirm-password"]],
  ["show-change-password", ["current-password","change-new-password","change-confirm-password"]],
];

function clearRecoveryFields() {
  for (const name of ["forgot","reset","change"]) el(name+"-form").reset();
  for (const [control, ids] of visibilityGroups) {
    el(control).checked = false;
    updateVisibility(control, ids);
  }
}

export function resetPasswordUI() {
  generation++;
  busy = false;
  clearRecoveryFields();
  for (const id of ["forgot-password","change-password","have-reset-code","resend-code","back-to-sign-in","send-reset-code","reset-submit","change-submit"]) el(id).disabled = false;
  showMode("login");
}

function navigate(mode, address) {
  if (!api.agentAPIAvailable) { showStatus("A secure backend API is required."); return; }
  if (busy || el("login-button").disabled) return;
  clearRecoveryFields();
  el("password").value = "";
  showMode(mode,address);
  showStatus("");
}

function openForgot() { navigate("forgot",el("email").value); }
function openChange() { navigate("change",el("email").value); }
function openReset() { navigate("reset",el("forgot-email").value); }
function resendReset() { navigate("forgot",el("reset-email").value); }
function backToLogin() { navigate("login"); }

function validPasswords(value, confirmation) {
  if (value !== confirmation) {
    showStatus("New passwords do not match.");
    return false;
  }
  if (Array.from(value).length < 12 || new TextEncoder().encode(value).length > 72) {
    showStatus("Use at least 12 characters and at most 72 UTF-8 bytes.");
    return false;
  }
  return true;
}

function setBusy(value) {
  busy = value;
  for (const id of ["forgot-password","change-password","have-reset-code","resend-code","back-to-sign-in","send-reset-code","reset-submit","change-submit"]) el(id).disabled = value;
}

async function sendCode(event) {
  event.preventDefault();
  if (busy || !api.agentAPIAvailable) return;
  const email = el("forgot-email").value;
  const current = generation;
  setBusy(true);
  showStatus("Requesting reset code…");
  try {
    await api.requestPasswordReset(email);
    if (current !== generation) return;
    clearRecoveryFields();
    showMode("reset",email);
    showStatus("If the account is eligible, a reset code will arrive by email. Check your inbox and spam folder.");
  } catch (error) {
    if (current === generation) showStatus(error.message);
  } finally {
    if (current === generation) setBusy(false);
  }
}

async function submitReset(event) {
  event.preventDefault();
  if (busy || !api.agentAPIAvailable) return;
  const email = el("reset-email").value;
  const code = el("reset-code").value.trim();
  const password = el("reset-new-password").value;
  if (!validPasswords(password,el("reset-confirm-password").value)) return;
  const current = generation;
  el("reset-code").value = el("reset-new-password").value = el("reset-confirm-password").value = "";
  setBusy(true);
  showStatus("Updating password…");
  try {
    await api.resetPassword(email,code,password);
    if (current === generation) onUpdated();
  } catch (error) {
    if (current === generation) showStatus(error.message);
  } finally {
    if (current === generation) setBusy(false);
  }
}

async function submitChange(event) {
  event.preventDefault();
  if (busy || !api.agentAPIAvailable) return;
  const email = el("change-email").value;
  const currentPassword = el("current-password").value;
  const password = el("change-new-password").value;
  if (!validPasswords(password,el("change-confirm-password").value)) return;
  const current = generation;
  el("current-password").value = el("change-new-password").value = el("change-confirm-password").value = "";
  setBusy(true);
  showStatus("Updating password…");
  try {
    await api.changePassword(email,currentPassword,password);
    if (current === generation) onUpdated();
  } catch (error) {
    if (current === generation) showStatus(error.message);
  } finally {
    if (current === generation) setBusy(false);
  }
}

export function bindPasswordUI(statusHandler, updatedHandler) {
  showStatus = statusHandler;
  onUpdated = updatedHandler;
  for (const [control, ids] of visibilityGroups) bindVisibility(control, ids);
  el("forgot-password").addEventListener("click",openForgot);
  el("change-password").addEventListener("click",openChange);
  el("have-reset-code").addEventListener("click",openReset);
  el("resend-code").addEventListener("click",resendReset);
  el("back-to-sign-in").addEventListener("click",backToLogin);
  el("forgot-form").addEventListener("submit",sendCode);
  el("reset-form").addEventListener("submit",submitReset);
  el("change-form").addEventListener("submit",submitChange);
}
