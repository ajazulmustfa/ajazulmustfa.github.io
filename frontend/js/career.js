import * as api from "./agent-api.js";
import { catalogBoardURL, catalogReviewedOn, catalogSourceKey, catalogTargets, targetCatalog } from "./target-catalog.js";

let token = "";
let generation = 0;
let polling;
let loading = false;
let configured = false;
let chatBusy = false;
let writeBusy = false;
let navigateToChat;
let catalogSources = [];

function el(id) { return document.getElementById(id); }
function text(id, value) { el(id).textContent = value; }
function node(tag, value, className = "") {
  const item = document.createElement(tag);
  item.textContent = value;
  if (className) item.className = className;
  return item;
}
function button(value, handler) {
  const item = node("button", value, "secondary");
  item.type = "button";
  item.addEventListener("click", handler);
  return item;
}

export function clearCareer() {
  generation++;
  token = "";
  clearInterval(polling);
  loading = configured = chatBusy = writeBusy = false;
  navigateToChat = null;
  for (const id of ["chat-history","source-list","agent-runs","discovered-jobs","application-list"]) el(id).replaceChildren();
  for (const id of ["chat-history","clear-chat","resume-consent-label","advanced-jobs","persistent-activity","application-board"]) el(id).hidden = true;
  el("chat-welcome").hidden = false;
  el("tracker-placeholder").hidden = false;
  el("agent-prompt").value = "";
  el("resume-text").value = "";
  el("resume-pdf").value = "";
  el("resume-consent").checked = false;
  el("agent-prompt").disabled = el("chat-send").disabled = true;
  el("source-form").reset();
  catalogSources = [];
  el("catalog-query").value = el("catalog-region").value = "";
  el("catalog-company").replaceChildren();
  el("catalog-detail").replaceChildren();
  el("catalog-use").disabled = true;
  text("catalog-count", "");
  el("discovery-form").reset();
  text("chat-state","AI not connected");
  text("chat-status","AI chat requires server configuration. Recent chat history goes to the configured provider when you send a message.");
  for (const id of ["source-status","schedule-status","schedule-summary","resume-status","discovery-status","application-status","advanced-action-status"]) text(id,"");
}

export function openCareer(accessToken, showChat) {
  clearCareer();
  token = accessToken;
  navigateToChat = showChat;
  for (const id of ["advanced-jobs","persistent-activity","application-board","clear-chat","resume-consent-label"]) el(id).hidden = false;
  el("tracker-placeholder").hidden = true;
  refresh();
  loadMessages();
  loadResume();
  polling = setInterval(refresh, 15000);
}

async function refresh() {
  if (!token || loading) return;
  const current = generation;
  loading = true;
  try {
    const state = await api.careerGet(token,"state");
    if (current !== generation) return;
    renderState(state);
  } catch (error) {
    if (current === generation) {
      text("discovery-status",error.message);
      text("source-status",error.message);
      text("chat-status","Career service unavailable. " + error.message);
      el("agent-prompt").disabled = el("chat-send").disabled = true;
    }
  } finally {
    if (current === generation) loading = false;
  }
}

function renderState(state) {
  text("chat-state",state.aiAvailable ? "Provider configured" : "AI not configured");
  if (!chatBusy) {
    el("agent-prompt").disabled = el("chat-send").disabled = !state.aiAvailable;
  }
  if (!configured) {
    text("chat-status",state.aiAvailable
      ? "Recent chat history and approved tool data are sent to the configured AI provider."
      : "Configure an AI provider on the server. No AI responses are simulated.");
    setFilters(state.settings);
  }
  configured = true;
  el("extract-resume").disabled = !state.pdfAvailable;
  el("run-discovery").disabled = !state.workerEnabled || state.runs.some(isActiveRun);
  text("schedule-summary", !state.workerEnabled ? "Discovery worker disabled on server." : state.settings.enabled ? "Recurring discovery enabled. Next due: " + new Date(state.settings.nextRunAt).toLocaleString() : "Recurring discovery is off.");
  renderSources(state.sources);
  catalogSources = state.sources;
  renderCatalog();
  renderRuns(state.runs);
  renderJobs(state.jobs);
  renderApplications(state.applications);
}

function setFilters(settings) {
  const filters = settings.filters;
  for (const [id,value] of [["filter-location",filters.location || ""],["filter-workplace",filters.workplace || ""],["filter-min",filters.minYears],["filter-max",filters.maxYears],["filter-hours",filters.hours],["schedule-hours",settings.intervalHours]]) el(id).value = value;
  el("filter-unknown").checked = filters.includeUnknownDate;
  el("schedule-enabled").checked = settings.enabled;
}

function currentFilters() {
  return {location:el("filter-location").value.trim(),workplace:el("filter-workplace").value,
    minYears:Number(el("filter-min").value),maxYears:Number(el("filter-max").value),
    hours:Number(el("filter-hours").value),includeUnknownDate:el("filter-unknown").checked};
}
function isActiveRun(run) { return run.status === "queued" || run.status === "running"; }

function selectedTarget() {
  return catalogTargets(el("catalog-region").value, el("catalog-query").value, catalogSources)
    .find(function matchSelection(target) { return catalogSourceKey(target) === el("catalog-company").value; });
}

function catalogLink(label, url) {
  const link = node("a", label);
  link.href = url;
  link.target = "_blank";
  link.rel = "noopener noreferrer";
  return link;
}

function renderCatalog() {
  const select = el("catalog-company");
  const selected = select.value;
  const matches = catalogTargets(el("catalog-region").value, el("catalog-query").value, catalogSources);
  select.replaceChildren(new Option("Select an employer", ""));
  for (const target of matches) {
    select.append(new Option(target.company + (target.configured ? " (configured)" : ""), catalogSourceKey(target)));
  }
  if (matches.some(function keepSelection(target) { return catalogSourceKey(target) === selected; })) select.value = selected;
  text("catalog-count", matches.length + " of " + targetCatalog.length + " researched employers · reviewed " + catalogReviewedOn + ".");
  renderCatalogDetail();
}

function renderCatalogDetail() {
  const target = selectedTarget();
  const detail = el("catalog-detail");
  detail.replaceChildren();
  el("catalog-use").disabled = !target || target.configured;
  if (!target) return;
  detail.append(node("p", target.region + " · " + target.provider + " / " + target.slug, "muted"),
    node("p", target.note),
    catalogLink("Official ATS board", catalogBoardURL(target)),
    catalogLink("Role evidence (may be closed)", target.evidence),
    node("p", target.configured ? "Already configured." : "Not configured. API reachability has not been checked for this entry.", "muted"));
}

function useCatalogTarget() {
  const target = selectedTarget();
  if (!target || target.configured || !token) return;
  el("source-company").value = target.company;
  el("source-provider").value = target.provider;
  el("source-slug").value = target.slug;
  el("source-confirm").checked = false;
  el("source-confirm").focus();
  text("source-status", "Review the board, confirm permission, then verify and add.");
}

function renderSources(sources) {
  const list = el("source-list");
  list.replaceChildren();
  if (!sources.length) list.append(node("p","No advanced sources configured. The existing manual Ashby finder is still available.","muted"));
  for (const source of sources) {
    const row = node("div","","source-row");
    const detail = node("div","");
    detail.append(node("strong",source.company),node("p",source.provider+" / "+source.slug+" · API verified "+new Date(source.verifiedAt).toLocaleDateString(),"muted"));
    row.append(detail,button("Remove",removeSource.bind(null,source.id)));
    list.append(row);
  }
}

function renderRuns(runs) {
  const list = el("agent-runs");
  list.replaceChildren();
  if (!runs.length) {
    text("discovery-status","No discovery runs yet. Configure sources and queue a run.");
    list.append(node("p","No recorded runs.","muted"));
    return;
  }
  const latest = runs[0];
  text("discovery-status",latest.status+" · "+latest.successful+" of "+latest.boards+" boards checked · "+latest.matches+" stored matches (up to 200). Results below are from the latest completed or partial run.");
  for (const warning of (latest.warnings || []).slice(0,10)) el("discovery-status").append(node("span"," "+warning+"."));
  for (const run of runs.slice(0,6)) list.append(node("p",new Date(run.createdAt).toLocaleString()+" · "+run.status+" · "+run.matches+" matches","muted"));
}

function officialLink(value) {
  try {
    const u = new URL(value);
    return u.protocol === "https:" && !u.username && !u.password &&
      ["jobs.ashbyhq.com","boards.greenhouse.io","job-boards.greenhouse.io","boards.eu.greenhouse.io","job-boards.eu.greenhouse.io","jobs.lever.co","jobs.eu.lever.co"].includes(u.host);
  } catch { return false; }
}

function jobCard(job) {
  const card = node("article","","job-card");
  card.append(node("h3",job.title),node("p",job.company+" · "+(job.location || "Location unknown"),"muted"),
    node("p",(job.workplace || "Workplace unknown")+" · "+job.experience,"muted"),
    node("p",job.provider+" · "+(job.date ? job.dateKind+": "+new Date(job.date).toLocaleDateString() : "Posting date unknown"),"muted"));
  if (officialLink(job.applyUrl)) {
    const link = node("a","Official job page");
    link.href = job.applyUrl; link.target = "_blank"; link.rel = "noopener noreferrer"; link.className = "back";
    card.append(link);
  }
  return card;
}

function renderJobs(jobs) {
  const list = el("discovered-jobs"); list.replaceChildren();
  if (!jobs.length) list.append(node("p","No stored matching opportunities.","muted"));
  for (const job of jobs) {
    const card = jobCard(job);
    const actions = node("div","","job-actions");
    actions.append(button("Queue for review",queueApplication.bind(null,job.id)),button("Ask AI",askAboutJob.bind(null,job.id)));
    card.append(actions); list.append(card);
  }
}

function askAboutJob(id) {
  if (navigateToChat) navigateToChat();
  el("agent-prompt").value = "Review opportunity ID "+id+" against my resume if accessible. Explain evidence and gaps, and draft a truthful recruiter message.";
  el("agent-prompt").focus();
}

function transitions(status) {
  const next = {review:["approved","withdrawn"],approved:["applied","withdrawn"],applied:["interview","rejected","withdrawn"],interview:["rejected","withdrawn"]};
  return [status,...(next[status] || [])];
}
function renderApplications(applications) {
  const list = el("application-list");
  // Don't replace editors while the user is typing or selecting a status.
  if (list.contains && list.contains(document.activeElement) && ["TEXTAREA","SELECT"].includes(document.activeElement.tagName)) return;
  list.replaceChildren();
  if (!applications.length) list.append(node("p","No applications queued for review.","muted"));
  for (const item of applications) {
    const card = jobCard(item.job);
    const fields = node("div","","application-fields");
    const label = node("label","Application status");
    const select = node("select","");
    label.htmlFor = select.id = "application-id-"+item.id;
    for (const value of transitions(item.status)) {
      const option = node("option",value === "applied" ? "Applied manually" : value);
      option.value = value; select.append(option);
    }
    select.value = item.status;
    const notesLabel = node("label","Notes");
    const notes = node("textarea","");
    notesLabel.htmlFor = notes.id = "application-notes-"+item.id;
    notes.value = item.notes; notes.maxLength = 2000; notes.rows = 3;
    fields.append(label,select,notesLabel,notes,button("Save status",updateApplication.bind(null,item.id,select,notes)));
    card.append(fields); list.append(card);
  }
}

async function write(path,body,statusId,success) {
  if (!token || writeBusy) return false;
  const current = generation;
  writeBusy = true;
  text(statusId,"Working…");
  try {
    await api.careerPost(token,path,body);
    if (current !== generation) return false;
    text(statusId,success);
    await refresh();
    return current === generation;
  } catch (error) {
    if (current === generation) text(statusId,error.message);
    return false;
  } finally {
    if (current === generation) writeBusy = false;
  }
}

async function addSource(event) {
  event.preventDefault();
  const ok = await write("sources",{company:el("source-company").value,provider:el("source-provider").value,slug:el("source-slug").value,confirmed:el("source-confirm").checked},"source-status","Source verified and saved.");
  if (ok) el("source-form").reset();
}
function removeSource(id) { return write("sources/remove",{id},"source-status","Source removed."); }
function queueDiscovery(event) { event.preventDefault(); return write("discovery",currentFilters(),"schedule-status","Discovery queued; check Opportunities or Activity."); }
function saveSchedule() {
  return write("settings",{enabled:el("schedule-enabled").checked,intervalHours:Number(el("schedule-hours").value),filters:currentFilters()},"schedule-status","Schedule saved.");
}
function queueApplication(id) { return write("applications",{id},"advanced-action-status","Queued for manual review. Open Applications to approve."); }
function updateApplication(id,select,notes) {
  if (select.value === "applied" && !window.confirm("Confirm you manually submitted the application on the employer website.")) return;
  return write("applications/update",{id,status:select.value,notes:notes.value},"application-status","Application status updated.");
}

async function loadResume() {
  const current = generation;
  try {
    const data = await api.careerGet(token,"resume");
    if (current === generation) el("resume-text").value = data.content;
  } catch (error) { if (current === generation) text("resume-status",error.message); }
}
function saveResume() {
  if (!el("resume-text").value.trim() && !window.confirm("Remove stored resume text?")) return;
  return write("resume",{content:el("resume-text").value},"resume-status","Resume text saved.");
}
async function extractResume() {
  if (!token || writeBusy) return;
  const file = el("resume-pdf").files[0];
  if (!file || file.size > 2*1024*1024) { text("resume-status","Select a PDF smaller than 2 MB."); return; }
  const current = generation;
  writeBusy = true; text("resume-status","Extracting text…");
  try {
    const result = await api.careerPDF(token,file);
    if (current !== generation) return;
    el("resume-text").value = result.content;
    text("resume-status","Review the extracted text, then save it.");
  } catch (error) { if (current === generation) text("resume-status",error.message); }
  finally { if (current === generation) writeBusy = false; }
}

function renderMessages(messages) {
  const list = el("chat-history");
  list.replaceChildren();
  list.hidden = messages.length === 0;
  el("chat-welcome").hidden = messages.length > 0;
  for (const message of messages) {
    const entry = node("article","","chat-message");
    entry.setAttribute("data-role",message.role);
    entry.append(node("strong",message.role === "user" ? "You" : "ID7M"),node("p",message.content));
    list.append(entry);
  }
  list.scrollTop = list.scrollHeight;
}
async function loadMessages() {
  const current = generation;
  try {
    const messages = await api.careerGet(token,"messages");
    if (current === generation) renderMessages(messages);
  } catch (error) { if (current === generation) text("chat-status",error.message); }
}
async function sendChat(event) {
  event.preventDefault();
  if (!token || chatBusy || el("agent-prompt").disabled) return;
  const message = el("agent-prompt").value.trim();
  if (!message) return;
  const current = generation;
  chatBusy = true;
  el("chat-send").disabled = true;
  el("agent-prompt").disabled = true;
  text("chat-status","Waiting for AI provider…");
  try {
    const messages = await api.careerPost(token,"messages",{message,resumeConsent:el("resume-consent").checked});
    if (current !== generation) return;
    renderMessages(messages);
    el("agent-prompt").value = "";
    text("chat-status","AI response received. Verify factual claims before using drafts.");
  } catch (error) { if (current === generation) text("chat-status",error.message); }
  finally {
    if (current === generation) {
      chatBusy = false;
      el("resume-consent").checked = false;
      el("agent-prompt").disabled = el("chat-send").disabled = false;
    }
  }
}
async function clearChat() {
  if (!token || chatBusy || !window.confirm("Delete the stored conversation?")) return;
  const ok = await write("messages/clear",{},"chat-status","Conversation cleared.");
  if (ok) renderMessages([]);
}
el("catalog-query").addEventListener("input",renderCatalog);
el("catalog-region").addEventListener("change",renderCatalog);
el("catalog-company").addEventListener("change",renderCatalogDetail);
el("catalog-use").addEventListener("click",useCatalogTarget);
el("source-form").addEventListener("submit",addSource);
el("discovery-form").addEventListener("submit",queueDiscovery);
el("save-schedule").addEventListener("click",saveSchedule);
el("refresh-career").addEventListener("click",refresh);
el("save-resume").addEventListener("click",saveResume);
el("extract-resume").addEventListener("click",extractResume);
el("chat-form").addEventListener("submit",sendChat);
el("clear-chat").addEventListener("click",clearChat);
