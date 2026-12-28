import * as api from "./agent-api.js";
import { targetCatalog, missingTargets, sourceKey, nextTargetBatch, verifyTargetBatch } from "./target-catalog.js";
import { resetVoice, speakNewReply } from "./voice.js";

let token = "";
let generation = 0;
let polling;
let loading = false;
let configured = false;
let chatBusy = false;
let writeBusy = false;
let navigateToChat;
let navigateToSources;
let activeSources = [];
let profileRevision = null;
let preparation = null;
let emailApply = null;
let portalApply = null;
let selectedDraft = null;
const applicantFields = {firstName:"profile-first",lastName:"profile-last",email:"profile-email",phone:"profile-phone",linkedin:"profile-linkedin",github:"profile-github",website:"profile-website",years:"profile-years"};
const attemptedTargets = new Set();
let canChat = false;
let refreshPending = false;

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
  resetVoice();
  clearApplicationDraft();
  clearProfileFields();
  preparation = null;
  emailApply = null;
  portalApply = null;
  el("tracking-consent").checked = false;
  for (const id of ["enable-tracking","stop-tracking","clear-tracking"]) el(id).disabled = true;
  text("tracking-summary","");
  text("tracking-status","");
  el("tracking-replies").replaceChildren();
  el("daily-reports").replaceChildren();
  el("portal-boards").value = "";
  el("portal-limit").value = 1;
  el("portal-consent").checked = false;
  el("enable-portal-apply").disabled = el("stop-portal-apply").disabled = true;
  text("portal-authorized", "");
  text("portal-apply-summary", "");
  text("portal-apply-status", "");
  el("email-recipients").value = el("email-resume-file").value = "";
  el("email-limit").value = 1;
  el("email-consent").checked = false;
  for (const id of ["save-email-resume","delete-email-resume","enable-email-apply","stop-email-apply"]) el(id).disabled = true;
  text("email-apply-summary","");
  text("email-apply-status","");
  el("preparation-limit").value = 3;
  el("preparation-consent").checked = false;
  el("save-preparation").disabled = el("stop-preparation").disabled = true;
  text("preparation-summary","");
  text("preparation-status","");
  generation++;
  token = "";
  clearInterval(polling);
  loading = configured = chatBusy = writeBusy = false;
  el("voice-console").dataset.chatBusy = "false";
  navigateToChat = navigateToSources = null;
  activeSources = [];
  attemptedTargets.clear();
  canChat = refreshPending = false;
  for (const id of ["find-career-jobs","add-starter-sources","run-discovery"]) el(id).disabled = true;
  el("starter-sources").replaceChildren();
  text("starter-status","");
  for (const id of ["chat-history","source-list","agent-runs","discovered-jobs","application-list"]) el(id).replaceChildren();
  for (const id of ["chat-history","clear-chat","resume-consent-label","discovery-consent-label","advanced-jobs","persistent-activity","application-board"]) el(id).hidden = true;
  el("chat-welcome").hidden = false;
  el("tracker-placeholder").hidden = false;
  el("agent-prompt").value = "";
  el("resume-text").value = "";
  el("resume-pdf").value = "";
  el("resume-consent").checked = false;
  el("discovery-consent").checked = false;
  el("agent-prompt").disabled = el("chat-send").disabled = true;
  el("source-form").reset();
  el("discovery-form").reset();
  text("chat-state","AI not connected");
  text("chat-status","AI chat requires server configuration. Recent chat history goes to the configured provider when you send a message.");
  for (const id of ["source-status","schedule-status","schedule-summary","resume-status","discovery-status","application-status","advanced-action-status"]) text(id,"");
}

export function openCareer(accessToken, showChat, showSources) {
  clearCareer();
  token = accessToken;
  navigateToChat = showChat;
  navigateToSources = showSources;
  for (const id of ["advanced-jobs","persistent-activity","application-board","clear-chat","resume-consent-label"]) el(id).hidden = false;
  el("tracker-placeholder").hidden = true;
  refresh();
  loadMessages();
  loadResume();
  loadApplicantProfile();
  polling = setInterval(refresh, 15000);
}

async function refresh() {
  if (!token) return;
  if (loading) { refreshPending = true; return; }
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
      canChat = false;
      el("agent-prompt").disabled = el("chat-send").disabled = true;
      el("find-career-jobs").disabled = el("run-discovery").disabled = el("add-starter-sources").disabled = true;
    }
  } finally {
    if (current === generation) {
      loading = false;
      if (refreshPending) { refreshPending = false; refresh(); }
    }
  }
}

function aiSetupMessage(status) {
  const messages = {
    missing_provider: "Set CAREER_AI_PROVIDER to groq or gemini on the server.",
    unsupported_provider: "CAREER_AI_PROVIDER must be groq or gemini.",
    invalid_model: "Set CAREER_AI_MODEL to a supported tool-calling model.",
    missing_key: "Set CAREER_AI_KEY privately on the server.",
  };
  return (messages[status] || "Configure CAREER_AI_PROVIDER, CAREER_AI_MODEL and CAREER_AI_KEY on the server.") +
    " Job discovery works independently of AI. No AI replies are simulated.";
}

function renderState(state) {
  const previouslyAvailable = canChat;
  canChat = state.aiAvailable;
  text("chat-state",canChat ? "Provider configured" : "AI not configured");
  if (!chatBusy) {
    el("agent-prompt").disabled = el("chat-send").disabled = !state.aiAvailable;
  }
  if (!configured || previouslyAvailable !== canChat) {
    text("chat-status",state.aiAvailable
      ? "Recent chat history and approved tool data are sent to the configured AI provider."
      : aiSetupMessage(state.aiStatus));
  }
  if (!configured) setFilters(state.settings);
  configured = true;
  el("extract-resume").disabled = !state.pdfAvailable;
  activeSources = state.sources;
  el("discovery-consent-label").hidden = !state.chatDiscoveryAvailable;
  if (!state.chatDiscoveryAvailable) el("discovery-consent").checked = false;
  const busy = !state.workerEnabled || state.runs.some(isActiveRun);
  el("run-discovery").disabled = busy || !state.sources.length;
  el("find-career-jobs").disabled = busy || !state.sources.length;
  el("add-starter-sources").disabled = writeBusy || !missingTargets(activeSources).length;
  renderStarterSources();
  text("schedule-summary", !state.workerEnabled ? "Discovery worker disabled on server." : state.settings.enabled ? "Recurring discovery enabled. Next due: " + new Date(state.settings.nextRunAt).toLocaleString() : "Recurring discovery is off.");
  renderSources(state.sources);
  renderRuns(state.runs);
  renderJobs(state.jobs);
  renderApplications(state.applications, state.tracking?.replies || []);
  renderPreparation(state);
  renderEmailApply(state);
  renderPortalApply(state);
  renderTracking(state);
  renderDailyReports(state.dailyReports);
}

function setFilters(settings) {
  const filters = settings.filters;
  for (const [id,value] of [["filter-location",filters.location || ""],["filter-workplace",filters.workplace || ""],["filter-min",filters.minYears],["filter-max",filters.maxYears],["filter-hours",filters.hours],["schedule-hours",settings.intervalHours]]) el(id).value = value;
  el("filter-unknown").checked = filters.includeUnknownDate;
  el("filter-unknown-experience").checked = Boolean(filters.includeUnknownExperience);
  el("schedule-enabled").checked = settings.enabled;
}

function currentFilters() {
  return {location:el("filter-location").value.trim(),workplace:el("filter-workplace").value,
    minYears:Number(el("filter-min").value),maxYears:Number(el("filter-max").value),
    hours:Number(el("filter-hours").value),includeUnknownDate:el("filter-unknown").checked,includeUnknownExperience:el("filter-unknown-experience").checked};
}
function isActiveRun(run) { return run.status === "queued" || run.status === "running"; }

function renderSources(sources) {
  const list = el("source-list");
  list.replaceChildren();
  if (!sources.length) list.append(node("p","No employer boards configured. Review the starter boards above, then verify and add them.","muted"));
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
    text("discovery-status","No discovery runs yet. Add employer boards in Sources & schedule, then search.");
    list.append(node("p","No recorded runs.","muted"));
    return;
  }
  const latest = runs[0];
  if (latest.status === "complete" && !latest.matches) {
    text("discovery-status","No matching jobs after checking " + latest.successful + " boards. Try a longer posting window, or explicitly include unknown dates/experience in Sources & filters.");
  } else {
  text("discovery-status",latest.status+" · "+latest.successful+" of "+latest.boards+" boards checked · "+latest.matches+" stored matches (up to 200). Results below are from the latest completed or partial run.");
  }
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
function renderApplications(applications, replies = []) {
  const list = el("application-list");
  // Don't replace editors while the user is typing or selecting a status.
  if (list.contains && list.contains(document.activeElement) && ["TEXTAREA","SELECT"].includes(document.activeElement.tagName)) return;
  list.replaceChildren();
  if (!applications.length) list.append(node("p","No applications queued for review.","muted"));
  for (const item of applications) {
    const card = jobCard(item.job);
    if (item.portalStatus) card.append(node("p", "Greenhouse submission: "+({sent:"API accepted; recruiter receipt unconfirmed",reserved:"reserved; do not submit again",uncertain:"uncertain — verify before manual submission",skipped:"skipped; review manually"}[item.portalStatus] || item.portalStatus),"muted"));
    if (item.emailStatus) card.append(node("p", "Email delivery: "+({sent:"Gmail accepted; employer receipt unconfirmed",reserved:"reserved; do not send again",uncertain:"uncertain — check Sent mail before manual submission",skipped:"skipped; review manually"}[item.emailStatus] || item.emailStatus),"muted"));
    for (const reply of replies.filter(function forApplication(reply) { return reply.applicationId === item.id; }).slice(0,3)) {
      card.append(node("p",replyLabel(reply.kind)+": "+reply.subject,"muted"));
    }
    const fields = node("div","","application-fields");
    const label = node("label","Application status");
    const select = node("select","");
    label.htmlFor = select.id = "application-id-"+item.id;
    for (const value of transitions(item.status)) {
      const option = node("option",value === "applied" ? (item.portalStatus === "sent" ? "Applied by portal (API accepted)" : item.emailStatus === "sent" ? "Applied by email (Gmail accepted)" : "Applied manually") : value);
      option.value = value; select.append(option);
    }
    select.value = item.status;
    const notesLabel = node("label","Notes");
    const notes = node("textarea","");
    notesLabel.htmlFor = notes.id = "application-notes-"+item.id;
    notes.value = item.notes; notes.maxLength = 2000; notes.rows = 3;
    fields.append(label,select,notesLabel,notes,button("Save status",updateApplication.bind(null,item.id,select,notes)));
    fields.append(button("Open saved application draft",openSavedDraft.bind(null,item)));
    if (["review","approved"].includes(item.status) && officialLink(item.job.applyUrl)) {
      fields.append(button("Prepare application with AI",prepareApplication.bind(null,item)));
    }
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
    if (current === generation) { writeBusy = false; el("add-starter-sources").disabled = !missingTargets(activeSources).length; }
  }
}

async function addSource(event) {
  event.preventDefault();
  const ok = await write("sources",{company:el("source-company").value,provider:el("source-provider").value,slug:el("source-slug").value,confirmed:el("source-confirm").checked},"source-status","Source verified and saved.");
  if (ok) el("source-form").reset();
}
function removeSource(id) { return write("sources/remove",{id},"source-status","Source removed."); }
function queueDiscovery(event) { event.preventDefault(); return write("discovery",currentFilters(),"schedule-status","Discovery queued; check Opportunities or Activity."); }
function findCareerJobs() {
  return write("discovery",currentFilters(),"discovery-status","Discovery queued. Results will appear automatically.");
}
function openSourceSettings() { if (navigateToSources) navigateToSources(); }

function renderStarterSources() {
  const list = el("starter-sources");
  list.replaceChildren();
  const keys = new Set(activeSources.map(sourceKey));
  list.append(node("p", (targetCatalog.length - missingTargets(activeSources).length)+" of "+targetCatalog.length+" catalog boards API verified and added.", "muted"));
  for (const target of targetCatalog) {
    const row = node("p",target.region+" · "+target.company+" · "+(keys.has(sourceKey(target)) ? "API verified" : "Not added")+(target.watchlist ? " · Go hiring watchlist (senior evidence)" : "")+" ", "muted");
    const link = node("a","ATS evidence");
    link.href = target.evidence; link.target = "_blank"; link.rel = "noopener noreferrer";
    row.append(link); list.append(row);
  }
}
async function addStarterSources() {
  if (!token || writeBusy || !window.confirm("Verify the next batch of up to 8 employer boards after reviewing the evidence? No schedule will be enabled.")) return;
  const current = generation;
  const targets = nextTargetBatch(activeSources, attemptedTargets);
  writeBusy = true;
  el("add-starter-sources").disabled = true;
  try {
    const result = await verifyTargetBatch(targets, attemptedTargets, async function verify(target) {
      await api.careerPost(token,"sources",{company:target.company,provider:target.provider,slug:target.slug,confirmed:true});
    }, function isCurrent() { return current === generation; }, function progress(target, index) {
      text("starter-status","Verifying "+target.company+" ("+index+"/"+targets.length+")…");
    });
    if (current !== generation) return;
    await refresh();
    if (current !== generation) return;
    const remaining = missingTargets(activeSources).length;
    text("starter-status",result.added+" boards verified and added. "+
      (result.failed.length ? "Not added: "+result.failed.join("; ")+". " : "")+
      (result.stopped ? "Batch paused: "+result.stopped+" " : "")+
      (remaining ? remaining+" catalog boards not added. Wait a minute before verifying the next batch." : "Find jobs across employer boards from Opportunities."));
  } finally {
    if (current === generation) {
      writeBusy = false;
      el("add-starter-sources").disabled = !missingTargets(activeSources).length;
    }
  }
}
function saveSchedule() {
  return write("settings",{enabled:el("schedule-enabled").checked,intervalHours:Number(el("schedule-hours").value),filters:currentFilters()},"schedule-status","Schedule saved.");
}
function queueApplication(id) { return write("applications",{id},"advanced-action-status","Queued for manual review. Open Applications to approve."); }
function updateApplication(id,select,notes) {
  const confirmedSubmitted = select.value === "applied";
  if (confirmedSubmitted && !window.confirm("Confirm the employer website accepted your application. This records your own submission, not an automated one.")) return;
  return write("applications/update",{id,status:select.value,notes:notes.value,confirmedSubmitted},"application-status","Application status updated.");
}

function clearApplicationDraft() {
  selectedDraft = null;
  el("application-draft").disabled = false;
  el("application-draft").value = "";
  el("draft-official-link").removeAttribute("href");
  text("application-draft-title","Application draft");
  text("application-draft-status","");
  el("application-draft-panel").hidden = true;
}

function displayDraft(item, record, content) {
  selectedDraft = {id:item.id,revision:record.revision};
  text("application-draft-title",item.job.company+" · "+item.job.title);
  el("application-draft").value = content;
  if (officialLink(item.job.applyUrl)) el("draft-official-link").href = item.job.applyUrl;
  el("save-application-draft").disabled = !["review","approved"].includes(item.status);
  el("application-draft-panel").hidden = false;
  el("application-draft-panel").scrollIntoView({block:"nearest"});
}
async function openSavedDraft(item) {
  if (!token || writeBusy) return;
  if (selectedDraft && !window.confirm("Close current draft editor? Unsaved edits will be lost.")) return;
  const current = generation;
  clearApplicationDraft();
  writeBusy = true;
  try {
    const record = await api.careerGet(token,"applications/"+item.id+"/draft");
    if (current !== generation) return;
    displayDraft(item,record,record.content);
    text("application-draft-status",record.content ? "Saved draft loaded." : "No saved draft. Prepare one with AI or write your own.");
  } catch (error) { if (current === generation) text("application-status",error.message); }
  finally { if (current === generation) writeBusy = false; }
}

async function storeDraft(remove) {
  if (!token || writeBusy || !selectedDraft) return;
  if (remove && !window.confirm("Delete this draft from the shared workspace?")) return;
  const current = generation;
  const selected = selectedDraft;
  const value = remove ? "" : el("application-draft").value;
  writeBusy = true;
  el("application-draft").disabled = true;
  try {
    const result = await api.careerPost(token,"applications/"+selected.id+"/draft",{content:value,revision:selected.revision});
    if (current !== generation || selectedDraft !== selected) return;
    selected.revision = result.revision;
    if (remove) el("application-draft").value = "";
    text("application-draft-status",remove ? "Saved draft deleted." : "Draft saved. Available on your other devices.");
  } catch (error) {
    if (current === generation && selectedDraft === selected) text("application-draft-status",error.message+" Reopen the saved draft to check for updates from another device.");
  } finally { if (current === generation) {writeBusy = false; el("application-draft").disabled = false;} }
}
function saveSharedDraft() { return storeDraft(false); }
function deleteSharedDraft() { return storeDraft(true); }

async function prepareApplication(item) {
  if (!token || writeBusy || !officialLink(item.job.applyUrl)) return;
  if (!canChat) { text("application-status","Configure the AI provider before preparing an application."); return; }
  if (!window.confirm("Send your saved resume and this job description to the configured AI provider to prepare a private draft? Nothing will be submitted.")) return;
  const current = generation;
  clearApplicationDraft();
  writeBusy = true;
  text("application-status","Preparing application draft…");
  try {
    const record = await api.careerGet(token,"applications/"+item.id+"/draft");
    if (current !== generation) return;
    if (record.content && !window.confirm("A saved draft already exists. Generate a new draft locally? Your saved version will remain until you save changes.")) return;
    const result = await api.careerPost(token,"applications/prepare",{id:item.id,resumeConsent:true});
    if (current !== generation) return;
    if (typeof result.draft !== "string" || !result.draft.trim()) throw new Error("No draft returned. Save your resume and try again.");
    displayDraft(item,record,result.draft);
    text("application-status","Draft ready for review. Check the official posting is still open before submitting.");
    text("application-draft-status","Review the draft and save it to access it on another device.");
  } catch (error) {
    if (current === generation) text("application-status",error.message+" Check that you have saved resume text.");
  } finally {
    if (current === generation) writeBusy = false;
  }
}

async function copyApplicationDraft() {
  const value = el("application-draft").value;
  if (!value.trim() || !token) return;
  const current = generation;
  try {
    await navigator.clipboard.writeText(value);
    if (current === generation) text("application-draft-status","Draft copied. Review and paste only relevant sections into the employer form.");
  } catch {
    if (current !== generation) return;
    el("application-draft").focus();
    el("application-draft").select();
    text("application-draft-status","Clipboard unavailable. Select and copy the text manually.");
  }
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
  el("voice-console").dataset.chatBusy = "true";
  el("chat-send").disabled = true;
  el("agent-prompt").disabled = true;
  text("chat-status","Waiting for AI provider…");
  try {
    const discovery = el("discovery-consent").checked ? currentFilters() : undefined;
    const messages = await api.careerPost(token,"messages",{message,resumeConsent:el("resume-consent").checked,discovery});
    if (current !== generation) return;
    renderMessages(messages);
    el("agent-prompt").value = "";
    text("chat-status","AI response received. Verify factual claims before using drafts.");
    speakNewReply(messages);
    if (discovery) refresh();
  } catch (error) { if (current === generation) text("chat-status",error.message); }
  finally {
    if (current === generation) {
      chatBusy = false;
      el("voice-console").dataset.chatBusy = "false";
      el("resume-consent").checked = false;
      el("discovery-consent").checked = false;
      el("agent-prompt").disabled = el("chat-send").disabled = !canChat;
    }
  }
}
async function clearChat() {
  if (!token || chatBusy || !window.confirm("Delete the stored conversation?")) return;
  const ok = await write("messages/clear",{},"chat-status","Conversation cleared.");
  if (ok) renderMessages([]);
}
el("source-form").addEventListener("submit",addSource);
el("discovery-form").addEventListener("submit",queueDiscovery);
el("save-schedule").addEventListener("click",saveSchedule);
el("refresh-career").addEventListener("click",refresh);
el("save-resume").addEventListener("click",saveResume);
el("extract-resume").addEventListener("click",extractResume);
el("chat-form").addEventListener("submit",sendChat);
el("clear-chat").addEventListener("click",clearChat);


el("find-career-jobs").addEventListener("click",findCareerJobs);
el("open-source-settings").addEventListener("click",openSourceSettings);
el("add-starter-sources").addEventListener("click",addStarterSources);

function downloadApplicationDraft() {
  const value = el("application-draft").value;
  if (!token || !value.trim()) return;
  const url = URL.createObjectURL(new Blob([value],{type:"text/plain;charset=utf-8"}));
  const link = document.createElement("a");
  link.href = url;
  link.download = "id7m-application-draft.txt";
  link.click();
  setTimeout(function releaseDraftURL() { URL.revokeObjectURL(url); },1000);
}

el("download-application-draft").addEventListener("click",downloadApplicationDraft);
el("copy-application-draft").addEventListener("click",copyApplicationDraft);
el("close-application-draft").addEventListener("click",clearApplicationDraft);

function clearProfileFields() {
  profileRevision = null;
  for (const id of Object.values(applicantFields)) el(id).value = "";
  el("applicant-profile-fields").disabled = true;
  text("applicant-profile-status","");
}
function profileValues() {
  const data = {};
  for (const [key,id] of Object.entries(applicantFields)) data[key] = el(id).value.trim();
  return data;
}
function displayProfile(record) {
  profileRevision = record.revision;
  for (const [key,id] of Object.entries(applicantFields)) el(id).value = record.profile[key] || "";
  el("applicant-profile-fields").disabled = false;
}
async function loadApplicantProfile() {
  if (!token || writeBusy) return;
  const current = generation;
  el("applicant-profile-fields").disabled = true;
  try {
    const record = await api.careerGet(token,"profile");
    if (current !== generation) return;
    displayProfile(record);
    text("applicant-profile-status","Private profile loaded.");
  } catch (error) { if (current === generation) text("applicant-profile-status",error.message); }
}
async function storeProfile(remove) {
  if (!token || writeBusy || profileRevision === null) return;
  if (remove && !window.confirm("Delete the saved applicant profile from the server?")) return;
  const current = generation;
  const profile = remove ? {} : profileValues();
  writeBusy = true;
  el("applicant-profile-fields").disabled = true;
  try {
    const record = await api.careerPost(token,"profile",{profile,revision:profileRevision});
    if (current !== generation) return;
    displayProfile(record);
    text("applicant-profile-status",remove ? "Saved profile deleted." : "Profile saved across devices.");
  } catch (error) { if (current === generation) text("applicant-profile-status",error.message+" Reload the saved profile before retrying."); }
  finally { if (current === generation) {writeBusy = false; el("applicant-profile-fields").disabled = false;} }
}
function saveApplicantProfile() { return storeProfile(false); }
function deleteApplicantProfile() { return storeProfile(true); }
async function copyApplicantProfile() {
  if (!token || profileRevision === null) return;
  const current = generation;
  const fields = Object.entries(profileValues()).filter(function present(pair){return pair[1];});
  try {
    await navigator.clipboard.writeText(fields.map(function line(pair){return pair[0]+": "+pair[1];}).join("\n"));
    if (current === generation) text("applicant-profile-status","Details copied. Paste only the requested field on the employer form.");
  } catch { if (current === generation) text("applicant-profile-status","Clipboard unavailable. Copy individual fields manually."); }
}

el("save-application-draft").addEventListener("click",saveSharedDraft);
el("delete-application-draft").addEventListener("click",deleteSharedDraft);
el("load-applicant-profile").addEventListener("click",loadApplicantProfile);
el("save-applicant-profile").addEventListener("click",saveApplicantProfile);
el("clear-applicant-profile").addEventListener("click",deleteApplicantProfile);
el("copy-applicant-profile").addEventListener("click",copyApplicantProfile);

function renderPreparation(state) {
  const status = state.preparation;
  el("save-preparation").disabled = !status || !state.workerEnabled || !state.aiAvailable || !state.settings.enabled;
  el("stop-preparation").disabled = !status || !status.enabled;
  if (!status) {
    text("preparation-summary","Background preparation requires the updated backend.");
    return;
  }
  if (!preparation) el("preparation-limit").value = status.dailyLimit;
  preparation = status;
  const mode = !status.enabled ? "Off" : !state.workerEnabled || !state.aiAvailable || !state.settings.enabled ? "Paused: prerequisites missing" : "Enabled (drafts only)";
  text("preparation-summary",mode+" · "+status.attempts+"/"+status.dailyLimit+" attempts in last 24h · "+status.ready+" drafts prepared · "+status.running+" running · "+status.retry+" retry pending · "+status.failed+" failed · "+status.cancelled+" stopped");
}
async function enablePreparation() {
  const limit = Number(el("preparation-limit").value);
  if (!token || !preparation || !el("preparation-consent").checked || !Number.isInteger(limit) || limit < 1 || limit > 5) {
    text("preparation-status","Confirm resume consent and choose 1–5 attempts per day.");
    return;
  }
  if (!window.confirm("Allow background AI preparation with your saved resume? No employer submissions will be made.")) return;
  if (await write("preparation",{enabled:true,dailyLimit:limit,resumeConsent:true},"preparation-status","Background drafting enabled. No applications submitted.")) el("preparation-consent").checked = false;
}
async function stopPreparation() {
  if (!token || !preparation) return;
  if (await write("preparation",{enabled:false,dailyLimit:preparation.dailyLimit,resumeConsent:false},"preparation-status","Stopped. An in-flight provider request cannot be recalled; its result is discarded.")) el("preparation-consent").checked = false;
}
el("save-preparation").addEventListener("click",enablePreparation);
el("stop-preparation").addEventListener("click",stopPreparation);

function replyLabel(kind) {
  return ({possible_interview:"Possible interview — review",possible_rejection:"Possible rejection — review",reply:"Matched recruiter reply"})[kind] || "Reply — review";
}
function renderTracking(state) {
  const status = state.tracking;
  el("enable-tracking").disabled = !status?.configured || !state.workerEnabled || status.enabled;
  el("stop-tracking").disabled = !status?.enabled;
  el("clear-tracking").disabled = !status;
  text("tracking-summary",!status ? "Requires the updated backend." : (!status.configured ? "Gmail read-only OAuth not configured" : status.enabled ? "Enabled" : "Off")+" · "+({never:"Not scanned",checking:"Checking",ok:"Last batch checked",empty:"No eligible sent applications yet",partial:"Some original messages could not be matched in Gmail",unavailable:"Last scan unavailable — check OAuth configuration"}[status.result] || "Not scanned")+(status.lastScan ? " · "+new Date(status.lastScan).toLocaleString() : ""));
  const list = el("tracking-replies");
  list.replaceChildren();
  if (!status?.replies?.length) list.append(node("p","No matched recruiter replies recorded.","muted"));
  for (const reply of status?.replies || []) {
    const card = node("div","","job-card");
    const application = state.applications.find(function matchingApplication(item) { return item.id === reply.applicationId; });
    const role = application ? application.job.company+" · "+application.job.title : "Application #"+reply.applicationId;
    card.append(node("strong",replyLabel(reply.kind)),node("p",role),node("p",reply.subject),node("p",new Date(reply.receivedAt).toLocaleString(),"muted"));
    list.append(card);
  }
}
function renderDailyReports(reports) {
  const list = el("daily-reports");
  list.replaceChildren();
  if (!reports?.length) {
    list.append(node("p","Daily reporting requires the updated backend.","muted"));
    return;
  }
  for (const [day,report] of reports.entries()) {
    const card = node("div","","job-card");
    card.append(node("strong",(day === 0 ? "Today" : "Yesterday")+" · "+report.date),
      node("p","Searches "+report.discoveryRuns+" · Matches "+report.reportedMatches+" · Drafts ready "+report.draftsReady),
      node("p","Attempts "+report.attempts+" · "+report.emailAccepted+" Gmail accepted · "+report.portalAccepted+" portal accepted"),
      node("p",report.reservedOrUnclear+" reserved/uncertain · "+report.skipped+" skipped"),
      node("p","Replies "+report.replies+" · Possible interviews "+report.possibleInterviews+" · Possible rejections "+report.possibleRejections,"muted"));
    list.append(card);
  }
}
async function enableTracking() {
  if (!el("tracking-consent").checked) {
    text("tracking-status","Confirm read-only tracking consent first.");
    return;
  }
  if (!window.confirm("Allow ID7M to check matched application email headers?")) return;
  if (await write("tracking",{enabled:true,consent:true},"tracking-status","Reply tracking enabled.")) el("tracking-consent").checked = false;
}
async function stopTracking() {
  if (await write("tracking",{enabled:false},"tracking-status","Reply tracking stopped.")) el("tracking-consent").checked = false;
}
async function clearTracking() {
  if (!window.confirm("Stop tracking and permanently delete the saved reply metadata? Previously matched replies may be found again if tracking is enabled later.")) return;
  if (await write("tracking/clear",{},"tracking-status","Reply history deleted and tracking stopped.")) el("tracking-consent").checked = false;
}
function renderPortalApply(state) {
  const status = state.portalApply;
  const boards = status?.authorizedBoards || [];
  el("enable-portal-apply").disabled = !boards.length || !status?.resumeReady || !state.preparation?.enabled || !state.settings.enabled || !state.workerEnabled;
  el("stop-portal-apply").disabled = !status?.enabled;
  text("portal-authorized", boards.length ? "Employer-authorized boards: "+boards.join(", ") : "No employer API keys configured; portal submission unavailable.");
  if (!status) {
    text("portal-apply-summary","Portal auto-apply requires the updated backend.");
    return;
  }
  if (!portalApply) {
    el("portal-boards").value = status.boards;
    el("portal-limit").value = status.dailyLimit;
  }
  portalApply = status;
  text("portal-apply-summary",(status.enabled ? "Enabled" : "Off")+" · "+status.attempts+"/"+status.dailyLimit+" combined attempts in 24h · "+status.sent+" accepted · "+status.uncertain+" reserved/uncertain · "+status.skipped+" skipped");
}
async function enablePortalApply() {
  const boards = el("portal-boards").value.trim();
  const dailyLimit = Number(el("portal-limit").value);
  if (!portalApply || !el("portal-consent").checked || !boards || !Number.isInteger(dailyLimit) || dailyLimit < 1 || dailyLimit > 3) {
    text("portal-apply-status","Select authorized board slugs, a limit of 1–3 and confirm consent.");
    return;
  }
  if (!window.confirm("Enable real automatic Greenhouse applications to these employer-authorized boards?")) return;
  if (await write("portal-apply",{enabled:true,dailyLimit,boards,consent:true},"portal-apply-status","Portal auto-apply enabled.")) el("portal-consent").checked = false;
}
async function stopPortalApply() {
  if (await write("portal-apply",{enabled:false},"portal-apply-status","Stopped. An already-started submission cannot be recalled.")) el("portal-consent").checked = false;
}
function renderEmailApply(state) {
  const status = state.emailApply;
  const enabled = status && status.enabled;
  el("save-email-resume").disabled = !status || !state.pdfAvailable;
  el("delete-email-resume").disabled = !status || !status.resumeReady;
  el("enable-email-apply").disabled = !status || !status.configured || !status.resumeReady || !state.preparation?.enabled || !state.settings.enabled || !state.workerEnabled;
  el("stop-email-apply").disabled = !enabled;
  if (!status) {
    text("email-apply-summary","Email auto-apply requires the updated backend.");
    return;
  }
  if (!emailApply) {
    el("email-recipients").value = status.recipients;
    el("email-limit").value = status.dailyLimit;
  }
  emailApply = status;
  const mode = !status.configured ? "Gmail sender not configured" : enabled ? "Enabled (eligible email applications only)" : "Off";
  text("email-apply-summary", mode+" · "+(status.resumeReady?"Original CV saved":"Original CV missing")+" · "+status.attempts+"/"+status.dailyLimit+" combined attempts in 24h · "+status.sent+" sent · "+status.uncertain+" reserved/uncertain · "+status.skipped+" skipped");
}
async function saveEmailResume() {
  const file = el("email-resume-file").files[0];
  if (!token || writeBusy || !file || file.size > 2097152) {
    text("email-apply-status","Choose a PDF up to 2 MB.");
    return;
  }
  const current = generation;
  writeBusy = true;
  try {
    await api.emailResumePDF(token,file);
    if (current !== generation) return;
    el("email-resume-file").value = "";
    el("email-consent").checked = false;
    el("portal-consent").checked = false;
    text("email-apply-status","Original CV saved privately. Sending disabled until you enable it again.");
    await refresh();
  } catch (error) {
    if (current === generation) text("email-apply-status",error.message);
  } finally {
    if (current === generation) writeBusy = false;
  }
}
async function deleteEmailResume() {
  if (!window.confirm("Delete the original CV and disable email and portal submissions?")) return;
  if (await write("email-apply/resume/delete",{},"email-apply-status","Original CV deleted; sending disabled.")) el("email-consent").checked = false;
}
async function enableEmailApply() {
  if (!emailApply || !el("email-consent").checked) {
    text("email-apply-status","Verify employer application mailboxes and confirm sending consent.");
    return;
  }
  const dailyLimit = Number(el("email-limit").value);
  const recipients = el("email-recipients").value.trim();
  if (!recipients || !Number.isInteger(dailyLimit) || dailyLimit < 1 || dailyLimit > 3) {
    text("email-apply-status","Add verified board=mailbox entries and a limit of 1–3.");
    return;
  }
  if (!window.confirm("Enable real automatic email applications using your original CV? Only explicit employer email invitations will qualify.")) return;
  if (await write("email-apply",{enabled:true,dailyLimit,recipients,consent:true},"email-apply-status","Email auto-apply enabled. No message is marked sent until Gmail accepts it.")) el("email-consent").checked = false;
}
async function stopEmailApply() {
  if (await write("email-apply",{enabled:false},"email-apply-status","Stopped. An already-started send cannot be recalled.")) el("email-consent").checked = false;
}
el("save-email-resume").addEventListener("click",saveEmailResume);
el("delete-email-resume").addEventListener("click",deleteEmailResume);
el("enable-email-apply").addEventListener("click",enableEmailApply);
el("stop-email-apply").addEventListener("click",stopEmailApply);
el("enable-portal-apply").addEventListener("click",enablePortalApply);
el("stop-portal-apply").addEventListener("click",stopPortalApply);
el("enable-tracking").addEventListener("click",enableTracking);
el("stop-tracking").addEventListener("click",stopTracking);
el("clear-tracking").addEventListener("click",clearTracking);

