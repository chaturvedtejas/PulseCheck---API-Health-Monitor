const API_BASE_URL = import.meta.env.VITE_API_BASE_URL || "http://localhost:8080";
const TOKEN_KEY = "pulsecheck.session";

export function getAuthToken() {
  return sessionStorage.getItem(TOKEN_KEY);
}

export function setAuthToken(token) {
  if (token) sessionStorage.setItem(TOKEN_KEY, token);
  else sessionStorage.removeItem(TOKEN_KEY);
}

async function request(path, options = {}) {
  const { headers = {}, ...fetchOptions } = options;
  const token = getAuthToken();
  const response = await fetch(`${API_BASE_URL}${path}`, {
    ...fetchOptions,
    headers: {
      "Content-Type": "application/json",
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
      ...headers,
    },
  });

  let data = null;
  const contentType = response.headers.get("content-type") || "";
  if (contentType.includes("application/json")) {
    data = await response.json();
  }

  if (!response.ok) {
    const message = (data && data.error) || `Request failed with status ${response.status}`;
    const error = new Error(message);
    error.status = response.status;
    throw error;
  }

  return data;
}

export function login({ email, password }) {
  return request("/api/auth/login", {
    method: "POST",
    body: JSON.stringify({ email, password }),
  });
}

export function register({ email, password }) {
  return request("/api/auth/register", {
    method: "POST",
    body: JSON.stringify({ email, password }),
  });
}

export function fetchCurrentUser() {
  return request("/api/auth/me");
}

export function checkBackendHealth() {
  return request("/api/health");
}

export function fetchEndpoints() {
  return request("/api/endpoints");
}

export function createEndpoint(configuration) {
  return request("/api/endpoints", {
    method: "POST",
    body: JSON.stringify(configuration),
  });
}

export function updateEndpoint(id, configuration) {
  return request(`/api/endpoints/${encodeURIComponent(id)}`, {
    method: "PUT",
    body: JSON.stringify(configuration),
  });
}

export function checkEndpoint(id) {
  return request(`/api/endpoints/${encodeURIComponent(id)}/check`, {
    method: "POST",
  });
}

export function checkAllEndpoints() {
  return request("/api/endpoints/check-all", {
    method: "POST",
  });
}

export function fetchEndpointHistory(id, limit = 50) {
  return request(`/api/endpoints/${encodeURIComponent(id)}/history?limit=${limit}`);
}

export function deleteEndpoint(id) {
  return request(`/api/endpoints/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });
}
