// Keep the injected function self-contained: Chrome serializes the function body.
export function applicationTarget(value) {
  try {
    const u = new URL(value);
    if (u.protocol !== "https:" || u.username || u.password || u.port) return "";
    const uuid = "[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}";
    const slug = "[a-zA-Z0-9][a-zA-Z0-9._-]{0,79}";
    if (u.hostname === "jobs.ashbyhq.com" && new RegExp("^/"+slug+"/"+uuid+"/application/?$").test(u.pathname)) return "Ashby";
    if (["jobs.lever.co","jobs.eu.lever.co"].includes(u.hostname) && new RegExp("^/"+slug+"/"+uuid+"/apply/?$").test(u.pathname)) return "Lever";
    if (["boards.greenhouse.io","job-boards.greenhouse.io","boards.eu.greenhouse.io","job-boards.eu.greenhouse.io"].includes(u.hostname) &&
        new RegExp("^/"+slug+"/jobs/[0-9]+/?$").test(u.pathname)) return "Greenhouse";
    return "";
  } catch { return ""; }
}

export function autofillApplication(expectedURL, profile, reviewedKeys = null) {
  // The popup checks the HTTPS ATS path before injecting; reject navigation races.
  if (location.href !== expectedURL || window.top !== window) return {status:"page-changed",fields:[],filled:0,files:0};
  const labels = {
    "first name":"firstName","given name":"firstName","last name":"lastName","family name":"lastName","surname":"lastName",
    "full name":"fullName","name":"fullName","email":"email","email address":"email",
    "phone":"phone","phone number":"phone","mobile number":"phone","telephone":"phone",
    "linkedin":"linkedin","linkedin profile":"linkedin","linkedin profile url":"linkedin","linkedin url":"linkedin",
    "github":"github","github profile":"github","github profile url":"github","github url":"github",
    "website":"website","personal website":"website","portfolio":"website","portfolio url":"website",
    "total years of professional experience":"years","total professional experience (years)":"years"
  };
  const autocomplete = {"given-name":"firstName","family-name":"lastName","name":"fullName","email":"email","tel":"phone"};
  const values = {...profile,fullName:[profile.firstName,profile.lastName].filter(Boolean).join(" ")};
  function normalize(value) {
    return String(value || "").toLowerCase().replace(/\s*\(required\)\s*$/,"").replace(/[\s*:]+$/,"").replace(/\s+/g," ").trim();
  }
  function visible(input) {
    return !input.disabled && !input.readOnly && !input.closest("[hidden],[inert],[aria-hidden='true']") &&
      input.getClientRects().length > 0 && getComputedStyle(input).visibility === "visible";
  }
  function keyFor(input) {
    const label = normalize(input.getAttribute("aria-label") || Array.from(input.labels || []).map(function labelText(l){return l.textContent;}).join(" "));
    const key = label ? Object.hasOwn(labels,label) && labels[label] :
      Object.hasOwn(autocomplete,input.autocomplete) && autocomplete[input.autocomplete];
    if (!key || !["text","email","tel","url","number"].includes(input.type)) return "";
    if (input.type === "email" && key !== "email" || input.type === "tel" && key !== "phone" ||
        input.type === "url" && !["linkedin","github","website"].includes(key) ||
        input.type === "number" && key !== "years") return "";
    return key;
  }
  function candidateForm(form) {
    const allInputs = Array.from(form.querySelectorAll("input"));
    // Avoid mistaking a newsletter/contact form for an application: require a resume field.
    const resumeField = allInputs.some(function resume(input) {
      if (input.type !== "file") return false;
      const label = normalize(input.getAttribute("aria-label") || Array.from(input.labels || []).map(function labelText(l){return l.textContent;}).join(" "));
      return /^(resume|cv|resume\s*\/\s*cv|resume or cv|curriculum vitae)(\s*\([^)]*\))?$/.test(label);
    });
    if (!resumeField) return null;
    const inputs = allInputs.filter(visible);
    const recognized = inputs.map(function identify(input){ return {input,key:keyFor(input)}; }).filter(function recognizedField(entry){return !!entry.key;});
    if (!recognized.some(function emailField(entry){return entry.key === "email";}) ||
        !recognized.some(function nameField(entry){return ["firstName","lastName","fullName"].includes(entry.key);})) return null;
    const fields = recognized.filter(function eligible(entry) {
      return !entry.input.value.trim() && typeof values[entry.key] === "string" && values[entry.key].trim() &&
        recognized.filter(function sameKey(other){return other.key === entry.key;}).length === 1;
    });
    return {fields,files:inputs.filter(function fileField(input){return input.type === "file";}).length};
  }
  const forms = Array.from(document.querySelectorAll("form")).map(candidateForm).filter(Boolean);
  if (forms.length !== 1) return {status:forms.length ? "ambiguous-form" : "no-supported-form",fields:[],filled:0,files:0};
  const form = forms[0];
  const keys = form.fields.map(function fieldKey(entry){return entry.key;});
  if (reviewedKeys === null) return {status:"preview",fields:keys,filled:0,files:form.files};
  if (!Array.isArray(reviewedKeys) || reviewedKeys.length !== keys.length || keys.some(function notReviewed(key){return !reviewedKeys.includes(key);})) {
    return {status:"review-again",fields:keys,filled:0,files:form.files};
  }
  const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,"value").set;
  let filled = 0;
  for (const entry of form.fields) {
    if (location.href !== expectedURL || !entry.input.isConnected || !visible(entry.input) || entry.input.value.trim()) break;
    setter.call(entry.input,values[entry.key].trim());
    if (!entry.input.validity.valid) {
      setter.call(entry.input,"");
      continue;
    }
    entry.input.dispatchEvent(new Event("input",{bubbles:true}));
    entry.input.dispatchEvent(new Event("change",{bubbles:true}));
    if (entry.input.value === values[entry.key].trim()) filled++;
  }
  return {status:"filled",fields:keys,filled,files:form.files};
}
