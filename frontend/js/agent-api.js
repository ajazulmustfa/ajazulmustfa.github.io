const rawBase = (window.PORTFOLIO_API_BASE || "").trim();
const configuredBase = rawBase.replace(/\/$/, "");

function validBase(base) {
  if (base === "/" || base === "/api/v1") {
    return window.location.protocol === "https:" ||
      (window.location.protocol === "http:" && ["localhost", "127.0.0.1", "[::1]"].includes(window.location.hostname));
  }
  try {
    const url = new URL(base);
    return url.protocol === "https:" && (url.pathname === "/" || url.pathname === "/api/v1") &&
      !url.username && !url.password && !url.search && !url.hash;
  } catch {
    return false;
  }
}

export const agentAPIAvailable = validBase(rawBase === "/" ? rawBase : configuredBase);

async function request(path, method, token, body, raw = false, options = {}) {
  if (!agentAPIAvailable) {
    throw new Error("A secure live API is required.");
  }
  if (typeof token === "function") token = await token();
  const headers = { Accept: "application/json" };
  if (token) headers.Authorization = "Bearer " + token;
  if (body) headers["Content-Type"] = raw ? "application/pdf" : "application/json";
  const response = await fetch(configuredBase + path, {
    method,
    headers,
    body: body ? (raw ? body : JSON.stringify(body)) : undefined,
    cache: "no-store",
    credentials: "omit",
    redirect: "error",
    signal: options.signal ? AbortSignal.any([options.signal,AbortSignal.timeout(options.timeout || 15000)]) : AbortSignal.timeout(options.timeout || (["/admin/career/messages", "/admin/career/applications/prepare"].includes(path) && method === "POST" ? 35000 : 15000)),
  });
  if (!response.ok) {
    const messages = {
      400: "Invalid login request.",
      401: "Invalid credentials or expired session.",
      403: "Access denied.",
      429: "Too many login attempts. Try again in a minute.",
      503: "Admin login is not configured.",
    };
    if (["/auth/forgot-password","/auth/reset-password","/auth/register","/auth/registrations","/auth/registrations/decision"].includes(path)) {
      const accountMessages = {400:"Invalid details or expired link. Request a fresh link and use a password of 12–72 bytes.",401:"Your session expired. Sign in again.",403:"Owner access required.",409:"Account status, limit or cooldown prevents this action.",429:"Too many requests. Try again in a minute.",502:"Account saved, but activation email could not be sent. Check the server sender configuration and retry.",503:"Account management is unavailable."};
      const error = new Error(accountMessages[response.status] || "Account request failed.");
      error.status = response.status;
      throw error;
    }
    if (path.startsWith("/admin/jobs")) {
      if (response.status === 503) throw new Error(path.startsWith("/admin/jobs?") ? "Legacy Ashby JOB_BOARDS are not configured. Use employer discovery in Opportunities." : "Saved jobs are not configured on the backend.");
      if (response.status === 400) throw new Error("Invalid job or filters.");
      if (response.status === 409) throw new Error("Saved jobs limit reached.");
    }
    if (path.startsWith("/admin/career")) {
      const payload = await response.json().catch(function invalidResponse() { return {}; });
      const safeMessages = [
        "Board unavailable or no sources configured",
        "Career database is not configured",
        "AI provider rejected credentials; check server key and permissions",
        "AI provider rate limit or quota reached; retry later or review your free quota",
        "AI provider rejected model or tool request; check model compatibility",
        "AI provider unavailable; check configuration or quota",
      ];
      const careerErrors = {429:"Too many requests. Try again in a minute.",404:"Career API is missing; check backend release.",400:"Invalid request, unavailable board, or unsupported PDF.",409:"Operation already active, duplicated or limit reached.",502:"AI provider unavailable. Check configuration and quota.",503:"Career feature is not configured."};
      const error = new Error(safeMessages.includes(payload?.error) ? payload.error : careerErrors[response.status] || messages[response.status] || "Career request failed.");
      error.status = response.status;
      throw error;
    }
    const error = new Error(messages[response.status] || "Request failed. Please try again.");
    error.status = response.status;
    throw error;
  }
  if(options.video){
    if(response.headers.get("Content-Type")?.split(";")[0] !== "video/mp4")throw new Error("Renderer did not return video.");
    const blob=await response.blob();
    if(!blob.size||blob.size>24*1024*1024)throw new Error("Invalid animation size.");
    return blob;
  }
  return response.status === 204 ? null : response.json();
}

export function login(email, password) {
  return request("/auth/login", "POST", "", { email, password });
}

// A deployed legacy backend has no tab endpoint; preserve its normal login.
export async function tabLogin(email, password) {
  try {
    return await request("/auth/tab/login", "POST", "", { email, password });
  } catch (error) {
    if (error.status !== 404) throw error;
    return login(email, password);
  }
}

export function refreshTab(renewal) {
  return request("/auth/tab/refresh", "POST", renewal);
}

export function endTab(renewal) {
  return request("/auth/tab/logout", "POST", renewal);
}

export function identity(token) {
  return request("/auth/me", "GET", token);
}

export function dashboard(token) {
  return request("/admin/agent", "GET", token);
}

export function logout(token) {
  return request("/auth/logout", "POST", token);
}

export function searchJobs(token, location, workplace) {
  const query = new URLSearchParams({ location, workplace });
  return request("/admin/jobs?" + query, "GET", token);
}

export function savedJobs(token) {
  return request("/admin/jobs/saved", "GET", token);
}

export function saveJob(token, job) {
  return request("/admin/jobs/saved", "POST", token, job);
}

export function removeSavedJob(token, applyUrl) {
  return request("/admin/jobs/saved/remove", "POST", token, { applyUrl });
}

export function careerGet(token,path) {
  return request("/admin/career/" + path,"GET",token);
}
export function careerPost(token,path,body) {
  return request("/admin/career/" + path,"POST",token,body);
}
export function careerPDF(token,file) {
  return request("/admin/career/resume/pdf","POST",token,file,true);
}


export function avatarStatus(token) {return request("/admin/avatar/status","GET",token);}
export function renderAvatar(token,text,language,signal) {
  return request("/admin/avatar/render","POST",token,{text,language},false,{video:true,timeout:180000,signal});
}

export function emailResumePDF(token,file) {
  return request("/admin/career/email-apply/resume","POST",token,file,true);
}

export function forgotPassword(email) {
  return request("/auth/forgot-password","POST","",{email});
}

export function resetPassword(token,password) {
  return request("/auth/reset-password","POST","",{token,password});
}

export function registerAccount(name,email) {
  return request("/auth/register","POST","",{name,email});
}

export function registrations(token) {
  return request("/auth/registrations","GET",token);
}

export function decideRegistration(token,id,action) {
  return request("/auth/registrations/decision","POST",token,{id,action});
}
