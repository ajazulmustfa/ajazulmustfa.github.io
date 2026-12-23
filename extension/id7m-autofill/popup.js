import { applicationTarget, autofillApplication } from "./fill.js";

const form = document.getElementById("profile");
const status = document.getElementById("status");
const target = document.getElementById("target");
const permitted = document.getElementById("permitted");
const preview = document.getElementById("preview");
const fill = document.getElementById("fill");
const fields = ["firstName","lastName","email","phone","linkedin","github","website","years"];
const names = {firstName:"First name",lastName:"Last name",fullName:"Full name",email:"Email",phone:"Phone",linkedin:"LinkedIn",github:"GitHub",website:"Portfolio",years:"Total professional experience"};
let activeTab = null;
let reviewed = null;
let busy = false;

function updateButtons() {
  preview.disabled = busy || !activeTab || !permitted.checked;
  fill.disabled = preview.disabled || !reviewed || !reviewed.keys.length;
}
function resetReview() {
  reviewed = null;
  updateButtons();
}
function profileValues() {
  const values = {};
  for (const key of fields) values[key] = form.elements.namedItem(key).value.trim();
  return values;
}
function validProfile() {
  if (!form.reportValidity()) return false;
  for (const key of ["linkedin","github","website"]) {
    const input = form.elements.namedItem(key);
    if (input.value && !/^https:\/\//i.test(input.value)) {
      status.textContent = "Use HTTPS profile and portfolio links.";
      input.focus();
      return false;
    }
  }
  return true;
}
async function initialize() {
  try {
    const saved = (await chrome.storage.local.get("id7mProfile")).id7mProfile || {};
    for (const key of fields) if (typeof saved[key] === "string") form.elements.namedItem(key).value = saved[key];
    const [tab] = await chrome.tabs.query({active:true,currentWindow:true});
    const provider = applicationTarget(tab?.url);
    if (provider && Number.isInteger(tab.id)) {
      activeTab = {id:tab.id,url:tab.url};
      target.textContent = provider + " official application page";
    } else {
      target.textContent = "Open a supported official application page first.";
    }
  } catch {
    target.textContent = "Could not read this tab or local profile.";
  }
  updateButtons();
}
async function saveProfile(event) {
  event.preventDefault();
  if (!validProfile()) return;
  try {
    await chrome.storage.local.set({id7mProfile:profileValues()});
    status.textContent = "Profile saved locally.";
  } catch { status.textContent = "Could not save profile."; }
}
async function clearProfile() {
  try {
    await chrome.storage.local.remove("id7mProfile");
    form.reset();
    resetReview();
    status.textContent = "Local profile removed.";
  } catch { status.textContent = "Could not clear profile."; }
}
async function runFill(isPreview) {
  if (busy || !activeTab || !permitted.checked || !validProfile() || (!isPreview && !reviewed)) return;
  const profile = profileValues();
  if (!isPreview && JSON.stringify(profile) !== reviewed.profile) {
    resetReview();
    status.textContent = "Profile changed; preview again.";
    return;
  }
  const keys = isPreview ? null : reviewed.keys;
  busy = true;
  updateButtons();
  try {
    const [tab] = await chrome.tabs.query({active:true,currentWindow:true});
    if (tab?.id !== activeTab.id || tab.url !== activeTab.url || !applicationTarget(tab.url)) throw new Error("Page changed");
    const [injection] = await chrome.scripting.executeScript({target:{tabId:tab.id},func:autofillApplication,args:[tab.url,profile,keys]});
    const result = injection?.result;
    reviewed = null;
    if (result?.status === "preview") {
      reviewed = {keys:result.fields,profile:JSON.stringify(profile)};
      status.textContent = result.fields.length ? "Ready: "+result.fields.map(function label(key){return names[key];}).join(", ")+". Click Fill reviewed fields to proceed." : "No empty matching fields with available profile values.";
    } else if (result?.status === "filled") {
      status.textContent = result.filled+" field(s) filled. Review values, upload your resume manually and submit yourself.";
    } else if (result?.status === "review-again") {
      status.textContent = "Form changed; preview again.";
    } else {
      status.textContent = "No single supported visible application form found. Fill manually.";
    }
    if (result?.files) status.textContent += " Resume/file upload is manual.";
  } catch {
    reviewed = null;
    status.textContent = "Cannot access the selected form. Reopen the extension on the application page.";
  } finally {
    busy = false;
    updateButtons();
  }
}
function previewFields() { return runFill(true); }
function fillFields() { return runFill(false); }
form.addEventListener("submit",saveProfile);
form.addEventListener("input",resetReview);
document.getElementById("clear").addEventListener("click",clearProfile);
permitted.addEventListener("change",resetReview);
preview.addEventListener("click",previewFields);
fill.addEventListener("click",fillFields);
initialize();
