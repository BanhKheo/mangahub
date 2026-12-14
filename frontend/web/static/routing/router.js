// A small hash router (A-1, F-4). Routes look like "/manga/:id" or
// "/chat/:room?". Hash URLs need no rewrite rule on the Go server, which
// serves one index.html at /ui/.
//
// Scroll: each history entry gets a key in history.state. A new entry starts
// at the top; going Back or Forward to an entry puts the scroll back where
// it was.

const routes = [];
let fallback = () => {};
let shown = null;             // { path, key } of the route on screen
const scrolls = new Map();    // history entry key -> scrollY when it was left
let controller = new AbortController(); // cancels the requests of the route on screen (A-5)

// routeSignal is aborted as soon as another route runs. A page passes it to
// the requests it makes for this URL, so leaving the page cancels them.
export function routeSignal() {
  return controller.signal;
}

export function route(pattern, handler) {
  const names = [];
  const source = pattern.split("/").filter(Boolean).map((part) => {
    if (!part.startsWith(":")) return "/" + part.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
    const optional = part.endsWith("?");
    names.push(part.slice(1, optional ? -1 : undefined));
    return optional ? "(?:/([^/]+))?" : "/([^/]+)";
  }).join("");
  routes.push({ re: new RegExp("^" + source + "/?$"), names, handler });
}

// notFound handles a hash no route matches.
export function notFound(handler) {
  fallback = handler;
}

// navigate goes to path ("/manga/12"). replace swaps the current history
// entry instead of adding one.
export function navigate(path, { replace = false } = {}) {
  if (location.hash === "#" + path) return resolve();
  if (replace) location.replace("#" + path);
  else location.hash = path;
}

// setPath changes the URL without running a route, for example to put back
// the previous URL when a guest cancels the sign-in a member route asked for.
export function setPath(path) {
  history.replaceState(history.state, "", "#" + path);
  if (shown) shown.path = path;
}

export function currentPath() {
  return parse().path;
}

function parse() {
  const raw = location.hash.slice(1) || "/";
  const q = raw.indexOf("?");
  const path = q < 0 ? raw : raw.slice(0, q);
  return {
    path: path.startsWith("/") ? path : "/" + path,
    query: Object.fromEntries(new URLSearchParams(q < 0 ? "" : raw.slice(q + 1))),
  };
}

// resolve runs the route for the current hash. It runs on every hash change
// and can be called again to re-render the current route (after a login).
export async function resolve() {
  if (shown) scrolls.set(shown.key, window.scrollY);
  controller.abort();
  controller = new AbortController();
  let key = history.state?.mhKey;
  if (!key) {
    key = Date.now().toString(36) + Math.random().toString(36).slice(2, 6);
    history.replaceState({ ...history.state, mhKey: key }, "");
  }
  const { path, query } = parse();
  shown = { path, key };

  const found = match(path);
  const run = found ? () => found.handler(found.params, query) : () => fallback(path, query);
  try { await run(); } catch (err) { console.error(err); }
  if (shown.key === key) window.scrollTo(0, scrolls.get(key) ?? 0);
}

// match finds the route for path: { handler, params } or null. A malformed
// %-escape counts as no match.
export function match(path) {
  for (const r of routes) {
    const m = r.re.exec(path);
    if (!m) continue;
    try {
      const params = {};
      r.names.forEach((name, i) => { if (m[i + 1] != null) params[name] = decodeURIComponent(m[i + 1]); });
      return { handler: r.handler, params };
    } catch { return null; }
  }
  return null;
}

export function start() {
  history.scrollRestoration = "manual";
  window.addEventListener("hashchange", resolve);
  return resolve();
}

// Paths for links, so pages do not build URLs by hand.
export const paths = {
  // browse takes filters ({ q, genre, status, page, view }); empty ones are left out.
  browse: (filters = {}) => {
    const keep = ([k, v]) => v !== "" && v != null && !(k === "page" && Number(v) === 1);
    const qs = new URLSearchParams(Object.entries(filters).filter(keep));
    return "/browse" + (qs.size ? "?" + qs : "");
  },
  // manga with start opens the title and goes straight to the next chapter.
  manga: (id, { start = false } = {}) => "/manga/" + encodeURIComponent(id) + (start ? "?start=1" : ""),
  // library takes { tab, sort, view }; the defaults are left out.
  library: (opts = {}) => {
    const defaults = { tab: "", sort: "updated", view: "grid" };
    const qs = new URLSearchParams(Object.entries(opts).filter(([k, v]) => v && v !== defaults[k]));
    return "/library" + (qs.size ? "?" + qs : "");
  },
  read: (mangaId, chapterId) => "/read/" + encodeURIComponent(mangaId) + "/" + encodeURIComponent(chapterId),
  chat: (room) => "/chat" + (room ? "/" + encodeURIComponent(room) : ""),
};
