import * as api from "./agent-api.js";

const panel = document.getElementById("job-finder");
const form = document.getElementById("job-search-form");
const searchButton = document.getElementById("job-search-button");
const jobStatus = document.getElementById("job-status");
const results = document.getElementById("job-results");
const savedStatus = document.getElementById("saved-status");
const savedResults = document.getElementById("saved-results");

let token = "";
let version = 0;
let savedAvailable = false;
let saving = false;

export function clearJobFinder() {
  version++;
  token = "";
  savedAvailable = false;
  saving = false;
  panel.hidden = true;
  form.reset();
  results.replaceChildren();
  savedResults.replaceChildren();
  jobStatus.textContent = "";
  savedStatus.textContent = "";
  searchButton.disabled = false;
}

export function openJobFinder(accessToken) {
  clearJobFinder();
  token = accessToken;
  panel.hidden = false;
  loadSavedJobs();
}

async function findJobs(event) {
  event.preventDefault();
  if (!token || searchButton.disabled) return;
  const current = version;
  searchButton.disabled = true;
  results.replaceChildren();
  jobStatus.textContent = "Searching configured employer job boards…";

  try {
    const location = document.getElementById("job-location").value.trim();
    const workplace = document.getElementById("job-workplace").value;
    const response = await api.searchJobs(token, location, workplace);
    if (current !== version) return;
    for (const job of response.jobs) {
      results.append(createJobCard(job, false));
    }
    const coverage = response.successful + " of " + response.boards + " boards checked.";
    let message = response.jobs.length + " matching jobs. " + coverage;
    if (response.successful === 0) message = "No boards could be reached. Try again later.";
    if (response.warnings.length) message += " " + response.warnings.join("; ");
    jobStatus.textContent = message;
  } catch (error) {
    if (current === version) jobStatus.textContent = error.message;
  } finally {
    if (current === version) searchButton.disabled = false;
  }
}

async function loadSavedJobs() {
  const current = version;
  savedStatus.textContent = "Loading saved jobs…";
  try {
    const jobs = await api.savedJobs(token);
    if (current !== version) return;
    savedAvailable = true;
    renderSavedJobs(jobs);
  } catch (error) {
    if (current === version) savedStatus.textContent = error.message;
  }
}

function renderSavedJobs(jobs) {
  savedResults.replaceChildren();
  for (const job of jobs) {
    savedResults.append(createJobCard(job, true));
  }
  savedStatus.textContent = jobs.length ? jobs.length + " saved jobs." : "No saved jobs yet.";
}

async function changeSavedJob(job, remove, button) {
  if (!token || saving) return;
  if (!savedAvailable) {
    savedStatus.textContent = "Saved jobs are unavailable. Check backend configuration.";
    return;
  }
  const current = version;
  saving = true;
  button.disabled = true;
  try {
    const jobs = remove
      ? await api.removeSavedJob(token, job.applyUrl)
      : await api.saveJob(token, job);
    if (current !== version) return;
    renderSavedJobs(jobs);
    if (!remove) savedStatus.textContent = "Job saved.";
  } catch (error) {
    if (current === version) savedStatus.textContent = error.message;
  } finally {
    if (current === version) {
      saving = false;
      button.disabled = false;
    }
  }
}

function createJobCard(job, saved) {
  const card = document.createElement("article");
  card.className = "job-card";
  const title = document.createElement("h3");
  title.textContent = job.title;
  card.append(title);
  addJobText(card, job.company + " · " + (job.location || "Location not stated"));
  addJobText(card, (job.workplace || "Workplace not stated") + " · " + job.experience);
  addJobText(card, "Last published: " + new Date(job.publishedAt).toLocaleString());

  const actions = document.createElement("div");
  actions.className = "job-actions";
  if (isOfficialLink(job.applyUrl)) {
    const link = document.createElement("a");
    link.href = job.applyUrl;
    link.target = "_blank";
    link.rel = "noopener noreferrer";
    link.textContent = "Official application";
    actions.append(link);
  }
  const button = document.createElement("button");
  button.type = "button";
  button.className = "secondary";
  button.textContent = saved ? "Remove" : "Save job";
  button.addEventListener("click", changeSavedJob.bind(null, job, saved, button));
  actions.append(button);
  card.append(actions);
  return card;
}

function addJobText(card, value) {
  const paragraph = document.createElement("p");
  paragraph.className = "muted";
  paragraph.textContent = value;
  card.append(paragraph);
}

function isOfficialLink(value) {
  try {
    const url = new URL(value);
    return url.protocol === "https:" && url.host === "jobs.ashbyhq.com" &&
      !url.username && !url.password;
  } catch {
    return false;
  }
}

form.addEventListener("submit", findJobs);
