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

async function request(path, method, token, body) {
  if (!agentAPIAvailable) {
    throw new Error("A secure live API is required.");
  }
  const headers = { Accept: "application/json" };
  if (token) headers.Authorization = "Bearer " + token;
  if (body) headers["Content-Type"] = "application/json";
  const response = await fetch(configuredBase + path, {
    method,
    headers,
    body: body ? JSON.stringify(body) : undefined,
    cache: "no-store",
    credentials: "omit",
    redirect: "error",
    signal: AbortSignal.timeout(15000),
  });
  if (!response.ok) {
    const messages = {
      400: "Invalid login request.",
      401: "Invalid credentials or expired session.",
      403: "Access denied.",
      429: "Too many login attempts. Try again in a minute.",
      503: "Admin login is not configured.",
    };
    if (path.startsWith("/admin/jobs")) {
      if (response.status === 503) throw new Error("This job feature is not configured on the backend.");
      if (response.status === 400) throw new Error("Invalid job or filters.");
      if (response.status === 409) throw new Error("Saved jobs limit reached.");
    }
    throw new Error(messages[response.status] || "Request failed. Please try again.");
  }
  return response.status === 204 ? null : response.json();
}

export function login(email, password) {
  return request("/auth/login", "POST", "", { email, password });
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
