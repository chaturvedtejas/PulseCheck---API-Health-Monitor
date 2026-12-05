const API_BASE_URL = "http://localhost:8080";

async function request(path, options = {}) {
  const response = await fetch(`${API_BASE_URL}${path}`, {
    headers: {
      "Content-Type": "application/json",
      ...options.headers,
    },
    ...options,
  });

  let data = null;
  const contentType = response.headers.get("content-type") || "";
  if (contentType.includes("application/json")) {
    data = await response.json();
  }

  if (!response.ok) {
    const message =
      (data && data.error) ||
      `Request failed with status ${response.status}`;
    const error = new Error(message);
    error.status = response.status;
    throw error;
  }

  return data;
}

export function checkBackendHealth() {
  return request("/api/health");
}

export function fetchEndpoints() {
  return request("/api/endpoints");
}

export function createEndpoint({ name, url }) {
  return request("/api/endpoints", {
    method: "POST",
    body: JSON.stringify({ name, url }),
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

export function deleteEndpoint(id) {
  return request(`/api/endpoints/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });
}
