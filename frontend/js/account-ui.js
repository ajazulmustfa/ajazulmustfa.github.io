import * as api from "./agent-api.js";

function node(id) {return document.getElementById(id);}
let mode = "login", resetToken = "", generation = 0, ownerToken = null, ownerGeneration = 0;
let requestedUsers = false, busy = false, ownerBusy = false;

function setStatus(message) {
  const status = node("status");
  status.textContent = message;
  status.hidden = !message;
}

function clearPasswords() {
  node("new-password").value = "";
  node("confirm-password").value = "";
  node("password").type = "password";
  node("show-password").textContent = "Show";
  node("show-password").setAttribute("aria-pressed","false");
}

function switchForm(next) {
  generation++;
  busy = false;
  mode = next;
  const forms = ["login","forgot-password","register-account","reset-password"];
  for (const name of forms) {
    const form = node(name+"-form");
    form.hidden = name !== next;
    if(name !== "login") form.querySelector("button[type=submit]").disabled = !api.agentAPIAvailable;
  }
  node("register-account-link").hidden = next !== "login";
  node("return-login").hidden = next === "login";
  const headings = {
    login:["Welcome back.","Sign in with your administrator account."],
    "forgot-password":["Reset password","We will send a recovery link if your email has an active account."],
    "register-account":["Request access","The owner must approve your request before you can activate your account."],
    "reset-password":["Set password","Choose a new password of at least 12 characters (maximum 72 UTF-8 bytes)."]
  };
  node("login-title").textContent = headings[next][0];
  node("login-description").textContent = headings[next][1];
  clearPasswords();
  node("password").value = "";
  if(next !== "reset-password") resetToken = "";
  setStatus("");
}

function openForgot() {
  node("recovery-email").value = node("email").value;
  switchForm("forgot-password");
  node("recovery-email").focus();
}

function openRegister() {
  switchForm("register-account");
  node("registration-name").focus();
}

function returnLogin() {
  switchForm("login");
  node("email").focus();
}

function togglePassword() {
  const input = node("password"), visible = input.type === "password";
  input.type = visible ? "text" : "password";
  node("show-password").textContent = visible ? "Hide" : "Show";
  node("show-password").setAttribute("aria-pressed",String(visible));
}

async function submitAccountForm(event) {
  event.preventDefault();
  if (busy || !api.agentAPIAvailable) return;
  const form = event.currentTarget, current = generation;
  const button = form.querySelector("button[type=submit]");
  const action = mode;
  if (action === "reset-password") {
    const value = node("new-password").value;
    const size = new TextEncoder().encode(value).length;
    if (size < 12 || size > 72 || value !== node("confirm-password").value || !resetToken) {
      setStatus("Use 12–72 UTF-8 bytes and matching passwords. If the link expired, request a new one.");
      return;
    }
  }
  busy = true;
  button.disabled = true;
  setStatus("Working…");
  try {
    if (action === "forgot-password") {
      await api.forgotPassword(node("recovery-email").value);
      if(current === generation) setStatus("If this email has an active account, a reset link will be sent. Check your inbox and spam folder.");
    } else if (action === "register-account") {
      await api.registerAccount(node("registration-name").value,node("registration-email").value);
      if(current === generation) {
        switchForm("login");
        setStatus("Request received. If approved, an activation link will be sent to your email.");
      }
    } else if (action === "reset-password") {
      let secret = node("new-password").value;
      clearPasswords();
      try { await api.resetPassword(resetToken,secret); }
      finally { secret = ""; }
      if(current === generation) {
        switchForm("login");
        setStatus("Password saved. Sign in with your new password.");
      }
    }
  } catch(error) {
    if(current === generation) setStatus(error.message || "Account request failed.");
  } finally {
    if(current === generation) {
      busy = false;
      button.disabled = false;
    }
  }
}

export function resetAccountUI() {
  switchForm("login");
  node("forgot-password-form").reset();
  node("register-account-form").reset();
  ownerGeneration++;
  ownerToken = null;
  ownerBusy = false;
  node("registration-list").replaceChildren();
  node("registration-status").textContent = "";
  node("refresh-registrations").disabled = false;
  node("nav-registrations").hidden = true;
}

export function initAccountUI() {
  node("forgot-password-link").addEventListener("click",openForgot);
  node("register-account-link").addEventListener("click",openRegister);
  node("return-login").addEventListener("click",returnLogin);
  node("show-password").addEventListener("click",togglePassword);
  for (const id of ["forgot-password-form","register-account-form","reset-password-form"]) {
    node(id).addEventListener("submit",submitAccountForm);
  }
  node("refresh-registrations").addEventListener("click",loadRegistrations);
  const fragment = (window.location.hash || "").slice(1);
  if (fragment === "registrations") requestedUsers = true;
  const match = /^(reset|activate)=([A-Za-z0-9_-]{43})$/.exec(fragment);
  if (requestedUsers || /^(reset|activate)=/.test(fragment)) {
    window.history.replaceState(null,"",window.location.pathname+window.location.search);
  }
  if (!match) return false;
  switchForm("reset-password");
  resetToken = match[2];
  return true;
}

export function setAccountOwner(user, token) {
  ownerGeneration++;
  ownerToken = user.owner === true ? token : null;
  node("nav-registrations").hidden = !ownerToken;
  node("identity-role").textContent = user.owner === true ? "Super Admin" : "Administrator";
  // Legacy owner-only backend does not return the owner field.
  for(const item of document.querySelectorAll("[data-owner-integration]")) item.hidden = user.owner === false;
  const openUsers = requestedUsers && Boolean(ownerToken);
  requestedUsers = false;
  return openUsers;
}

function accountAction(label, account, action) {
  const button = document.createElement("button");
  button.type = "button";
  button.textContent = label;
  button.className = action === "approve" || action === "resend" ? "" : "secondary";
  button.addEventListener("click",decide.bind(null,account.id,action));
  return button;
}

function renderRegistrations(accounts) {
  const list = node("registration-list");
  list.replaceChildren();
  for(const account of accounts) {
    const row = document.createElement("article");
    row.className = "account-request";
    const heading = document.createElement("div"), name = document.createElement("h3"), tag = document.createElement("span");
    heading.className = "account-request-heading";
    name.textContent = account.name;
    tag.className = "tag";
    tag.textContent = account.status === "approved" ? "Awaiting activation" : account.status;
    heading.append(name,tag);
    const email = document.createElement("p");
    email.className = "muted";
    email.textContent = account.email;
    const actions = document.createElement("div");actions.className = "job-actions";
    if (account.status === "pending" || account.status === "rejected") actions.append(accountAction("Approve",account,"approve"));
    if (account.status === "pending" || account.status === "approved") actions.append(accountAction("Reject",account,"reject"));
    if (account.status === "approved") actions.append(accountAction("Resend activation",account,"resend"));
    if (account.status === "active") actions.append(accountAction("Block access",account,"block"));
    if (account.status === "blocked") actions.append(accountAction("Restore access",account,"approve"));
    row.append(heading,email,actions);
    list.append(row);
  }
}

export async function loadRegistrations() {
  if (!ownerToken || ownerBusy) return;
  const current = ownerGeneration;
  ownerBusy = true;
  node("refresh-registrations").disabled = true;
  node("registration-status").textContent = "Loading registration requests…";
  try {
    const data = await api.registrations(ownerToken);
    if(current !== ownerGeneration) return;
    renderRegistrations(data.accounts);
    node("registration-status").textContent = data.mailConfigured === false
      ? "Email sender not configured. Requests are saved, but activation requires a working sender."
      : data.accounts.length ? "" : "No registration requests.";
  } catch(error) {
    if(current === ownerGeneration) node("registration-status").textContent = error.message;
  } finally {
    if(current === ownerGeneration) {
      ownerBusy = false;
      node("refresh-registrations").disabled = false;
    }
  }
}

async function decide(id,action) {
  if(!ownerToken || ownerBusy) return;
  if ((action === "block" || action === "reject") && !window.confirm(action === "block" ? "Block this administrator and invalidate their sessions?" : "Reject this access request?")) return;
  const current = ownerGeneration;
  ownerBusy = true;
  let feedback = "";
  node("registration-status").textContent = "Saving decision…";
  try {
    await api.decideRegistration(ownerToken,id,action);
    feedback = action === "approve" || action === "resend" ? "Activation email accepted by the email provider." : "Decision saved.";
  } catch(error) {
    feedback = error.message || "Unable to save decision.";
  } finally {
    if(current === ownerGeneration) {
      ownerBusy = false;
      await loadRegistrations();
      if(current === ownerGeneration) node("registration-status").textContent = feedback;
    }
  }
}
