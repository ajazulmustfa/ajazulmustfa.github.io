const configuredBase = (window.PORTFOLIO_API_BASE || "").trim().replace(/\/$/, "");

function validBase(base) {
  if (base === "/api/v1") {
    return window.location.protocol === "https:" ||
      (window.location.protocol === "http:" && ["localhost", "127.0.0.1", "[::1]"].includes(window.location.hostname));
  }
  try {
    const url = new URL(base);
    return url.protocol === "https:" && url.pathname === "/api/v1" &&
      !url.username && !url.password && !url.search && !url.hash;
  } catch {
    return false;
  }
}

export const agentAPIAvailable = validBase(configuredBase);

async function request(path, method, token, body, raw = false) {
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
    signal: AbortSignal.timeout(path === "/admin/career/messages" && method === "POST" ? 35000 : 15000),
  });
  if (!response.ok) {
    const messages = {
      400: "Invalid login request.",
      401: "Invalid credentials or expired session.",
      403: "Access denied.",
      429: "Too many login attempts. Try again in a minute.",
      503: "Admin login is not configured.",
    };
    if (path.startsWith("/auth/password/")) {
      const passwordErrors = {
        400: "Invalid request. Use a different password with at least 12 characters (maximum 72 UTF-8 bytes).",
        401: "Invalid email, current password, or reset code.",
        404: "Password management requires the updated backend.",
        429: "Too many attempts. Wait a minute and try again.",
        503: "Password management or email delivery is not configured.",
      };
      throw new Error(passwordErrors[response.status] || "Password request failed. Please try again.");
    }
    if (path.startsWith("/admin/jobs")) {
      if (response.status === 503) throw new Error("This job feature is not configured on the backend.");
      if (response.status === 400) throw new Error("Invalid job or filters.");
      if (response.status === 409) throw new Error("Saved jobs limit reached.");
    }
    if (path.startsWith("/admin/career")) {
      const careerErrors = {400:"Invalid request, unavailable board, or unsupported PDF.",409:"Operation already active, duplicated or limit reached.",502:"AI provider unavailable. Check configuration and quota.",503:"Career feature is not configured."};
      throw new Error(careerErrors[response.status] || messages[response.status] || "Career request failed.");
    }
    const error = new Error(messages[response.status] || "Request failed. Please try again.");
    error.status = response.status;
    throw error;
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

export function requestPasswordReset(email) {
  return request("/auth/password/forgot", "POST", "", { email });
}

export function resetPassword(email, code, newPassword) {
  return request("/auth/password/reset", "POST", "", { email, code, new_password: newPassword });
}

export function changePassword(email, currentPassword, newPassword) {
  return request("/auth/password/change", "POST", "", { email, current_password: currentPassword, new_password: newPassword });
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
