export class HTTPError extends Error {
  constructor(status, message) {
    super(message);
    this.status = status;
  }
}

// A-4: GET answers are kept for 30 seconds by URL and token, so going back
// to a page does not fetch it again. Any write (POST, PUT, DELETE) clears
// the cache, and so do login and logout (clearCache), so nothing stale shows
// after a change. Each caller gets its own copy of the data.
const TTL = 30000;
const cache = new Map(); // token + " " + path -> { at, data }

export function clearCache() {
  cache.clear();
}

// request makes an API call. signal (A-5) cancels it; a cancelled call
// rejects with an AbortError, which callers ignore.
export async function request(method, path, { token, body, signal } = {}) {
  if (method !== "GET") {
    clearCache();
    try { return await call(method, path, { token, body, signal }); } finally { clearCache(); }
  }
  const key = (token || "") + " " + path;
  const hit = cache.get(key);
  if (hit && Date.now() - hit.at < TTL) return structuredClone(hit.data);
  const data = await call(method, path, { token, signal });
  cache.set(key, { at: Date.now(), data });
  return structuredClone(data);
}

async function call(method, path, { token, body, signal }) {
  const headers = { "X-Mangahub-Client": "web" };
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (token) headers["Authorization"] = "Bearer " + token;
  let res;
  try {
    res = await fetch(path, { method, headers, signal, body: body === undefined ? undefined : JSON.stringify(body) });
  } catch (err) {
    if (err.name === "AbortError") throw err;
    throw new Error("Cannot reach the server");
  }
  if (res.status === 204) return null;
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new HTTPError(res.status, data.error || res.statusText);
  return data;
}

// aborted reports whether err is a cancelled request (A-5).
export function aborted(err) {
  return err?.name === "AbortError";
}
