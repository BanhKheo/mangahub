import { authAPI } from "./auth/api.js";
import { mangaAPI } from "./manga/api.js";
import { libraryAPI } from "./library/api.js";
import { libraryStore, trackLibrary } from "./store/library.js";
import { bindAuth } from "./auth/view.js";
import { bindExpiryWarning } from "./auth/expiry.js";
import { bindBell } from "./notify/bell.js";
import { bindBrowse } from "./manga/browse.js";
import { bindChat } from "./chat/view.js";
import { clearCache, request } from "./api/http.js";
import { bindHeader } from "./header/header.js";
import { bindSearch } from "./header/search.js";
import { bindHome } from "./home/view.js";
import { bindHoverCard } from "./manga/hovercard.js";
import { historyAPI } from "./history/api.js";
import { bindHistory } from "./history/history.js";
import { fillIcons } from "./icons/icons.js";
import { bindLibrary } from "./library/view.js";
import { bindMangaDetail, chapterLabel } from "./manga/detail.js";
import { readerAPI } from "./reader/api.js";
import { bindReader } from "./reader/view.js";
import { currentPath, navigate, notFound, paths, resolve, route, setPath, start } from "./routing/router.js";
import { saveSession, session } from "./session.js";
import { $ } from "./ui/dom.js";
import { bindShortcuts } from "./ui/shortcuts.js";
import { bindSettingsPage } from "./settings/view.js";
import { applyTheme } from "./theme/theme.js";
import { toast } from "./ui/toast.js";

// Everyone can browse and open a manga. Reading, the library, chat and
// every change need an account: member routes and requireLogin ask a guest
// to sign in first, then carry on.
const PAGES = ["home", "browse", "library", "chat", "manga", "reader", "settings", "notfound"];
const TITLES = { home: "MangaHub", browse: "Browse · MangaHub", library: "My library · MangaHub", chat: "Chat · MangaHub", settings: "Settings · MangaHub", notfound: "Page not found · MangaHub" };
const BACK_LABELS = { home: "Home", browse: "Browse", library: "My library", chat: "Chat", settings: "Settings", notfound: "Home" };
let current = "home";    // the page on screen
let shownPath = "";      // the URL of the page on screen; a cancelled sign-in returns here
let backTo = { path: "/", page: "home" }; // where the manga page's Back link goes

const auth = authAPI(send);
const manga = mangaAPI(send);
const library = trackLibrary(libraryAPI(send));
const login = bindAuth({
  auth,
  onLogin: (result) => { saveSession(result); clearCache(); libraryStore.clear(); library.load(); signedInChanged(); resolve(); },
  covers: () => manga.search({ limit: 12, offset: 0 }).then((d) => d.items),
});
const chat = bindChat({ session, manga, currentPage: () => current });
const readerApi = readerAPI(send);
const readingHistory = bindHistory({ api: historyAPI(send), session });
const reader = bindReader({ api: readerApi, manga, library, readingHistory });
const detail = bindMangaDetail({
  manga, library, session, requireLogin,
  reader: readerApi,
  showPage: () => show("manga"),
  showNotFound: (text) => showNotFound(text),
  discuss: (room) => navigate(paths.chat(room)),
});
const browse = bindBrowse({ manga });
const home = bindHome({ manga, library, session, requireLogin });
// F-5: a release clears the GET cache, so chapter counts are fresh.
const bell = bindBell({ session, onRelease: () => clearCache() });
const header = bindHeader({ session, login, logout, bell });
// F-3: "Stay signed in" before the token runs out.
const expiry = bindExpiryWarning({ session, auth, onRenew: (result) => { saveSession(result); expiry.schedule(); } });

// signedInChanged updates everything that follows the session.
function signedInChanged() {
  header.render();
  bell.start();
  expiry.schedule();
}
bindSearch({ manga });
bindHoverCard({ library, requireLogin });
const libraryPage = bindLibrary({ library, readingHistory });
const settingsPage = bindSettingsPage({ session, logout: () => logout() });

// requireLogin runs action now for a member, or after a guest logs in.
function requireLogin(reason, action) {
  if (session.token) return action();
  login.open({ reason, then: action });
}

// send makes an API call with the session's token. When the token has
// expired (401), the sign-in dialog opens over the page and the call is
// retried after the login (F-2); closing the dialog ends the session.
let relogin = null; // shared by every call that hit the expired token

async function send(method, path, body, { signal } = {}) {
  const { token } = session;
  try {
    return await request(method, path, { token, body, signal });
  } catch (err) {
    if (err.status !== 401 || !token) throw err;
    if (token === session.token) expire();
    if (relogin) await relogin;
    if (!session.token) throw new Error("Your session expired, please log in again");
    return request(method, path, { token: session.token, body, signal });
  }
}

function expire() {
  saveSession(null);
  clearCache();
  libraryStore.clear();
  chat.close();
  signedInChanged();
  relogin = new Promise((resolve, reject) => login.open({
    reason: "Your session expired. Sign in again to carry on where you were.",
    then: () => { relogin = null; resolve(); },
    cancel: () => {
      relogin = null;
      reject(new Error("Your session expired, please log in again"));
      toast("Your session expired, so you are signed out.");
      leaveMemberPage();
    },
  }));
}

function logout() {
  saveSession(null);
  clearCache();
  libraryStore.clear();
  chat.close();
  signedInChanged();
  leaveMemberPage();
}

// Without an account a member page cannot stay on screen: the reader falls
// back to its manga page and the library and chat to Home.
function leaveMemberPage() {
  const path = currentPath();
  if (current === "reader") navigate("/manga/" + path.split("/")[2], { replace: true });
  else if (current === "library" || current === "chat") navigate("/", { replace: true });
  else resolve();
}

// show puts page on screen. Pages other than the manga page and the reader
// are tabs: the manga page's Back link returns to the last one.
function show(page) {
  header.close();
  if (page !== "chat") chat.close();
  if (page !== "reader" && current === "reader") reader.leave();
  if (page !== "manga" && page !== "reader") {
    if (page !== "notfound") backTo = { path: currentPath(), page };
    document.title = TITLES[page];
  }
  if (page === "manga") {
    $("#manga-back").href = "#" + backTo.path;
    $("#manga-back span").textContent = BACK_LABELS[backTo.page];
  }
  shownPath = currentPath();
  for (const a of document.querySelectorAll("#tabs a")) {
    if (a.dataset.page === page) a.setAttribute("aria-current", "page");
    else a.removeAttribute("aria-current");
  }
  const changed = page !== current;
  current = page;
  for (const p of PAGES) $("#page-" + p).hidden = p !== page;
  // A-6: a new page moves focus to its heading, so a screen reader announces
  // it. Not on the first load, where the skip link comes first.
  if (changed && shownOnce) focusPending = page;
  shownOnce = true;
  if (focusPending === page) requestAnimationFrame(() => focusPage(page));
}

let shownOnce = false;
let focusPending = null;
function focusPage(page) {
  if (focusPending !== page || current !== page) return;
  const section = $("#page-" + page);
  // The manga page's h1 arrives with its data; the next show() tries again.
  let target = section.querySelector("h1");
  if (!target && page === "manga") return;
  if (!target && page !== "reader") target = section.querySelector("h2");
  target ||= section;
  if (document.activeElement && section.contains(document.activeElement) && document.activeElement !== document.body) { focusPending = null; return; }
  target.tabIndex = -1;
  target.focus({ preventScroll: true });
  focusPending = null;
}

// member wraps a route that needs an account. A guest gets the sign-in
// dialog over the page they were on (Home on a first load); signing in
// re-runs the route, and closing the dialog puts the old URL back.
function member(reason, handler) {
  return (params, query) => {
    if (session.token) return handler(params, query);
    const back = shownPath || "/";
    if (!shownPath) showHome();
    login.open({
      reason: typeof reason === "function" ? reason(params) : reason,
      cancel: () => setPath(back),
    });
  };
}

function showHome() {
  show("home");
  home.load();
}

// The reason names the chapter when the guest came from its manga page.
function readReason({ id, chapter }) {
  const m = detail.current();
  const ch = m && m.id === id ? detail.chaptersOf(id).find((c) => c.id === chapter) : null;
  return ch ? "Sign in to read " + m.title + " " + chapterLabel(ch).toLowerCase() + "." : "Sign in to read this chapter.";
}

route("/", showHome);
route("/browse", (params, query) => {
  show("browse");
  return browse.show(query);
});
route("/manga/:id", ({ id }, query) => {
  const path = currentPath();
  return detail.open(id, () => currentPath() === path, { start: query.start === "1" });
});
route("/read/:id/:chapter", member(readReason, async ({ id, chapter }) => {
  const path = currentPath();
  let found;
  try {
    found = await reader.prepare(id, chapter, { lang: detail.lang(), loaded: detail.chaptersOf(id), total: detail.totalOf(id) });
  } catch (err) {
    if (err.status === 404) return showNotFound("There is no manga with this id, so this chapter cannot open.");
    return toast(err.message, "error", { action: { label: "Try again", run: resolve } });
  }
  if (currentPath() !== path) return; // the reader moved on while this loaded
  if (!found) {
    toast("That chapter is not in the " + detail.langName() + " chapter list.", "error");
    return navigate(paths.manga(id), { replace: true });
  }
  show("reader");
  reader.openChapter(chapter);
}));
route("/library", member("Sign in to keep a library of what you read.", (params, query) => {
  const again = current === "library"; // a tab change redraws without a request
  show("library");
  return libraryPage.show(query, { quiet: again });
}));
route("/chat/:room?", member("Sign in to chat with other readers.", ({ room }) => {
  show("chat");
  chat.open(room);
}));
route("/settings", () => {
  show("settings");
  settingsPage.show();
});
notFound(() => showNotFound());

// The not-found page (P-9): bad routes, and a manga id the server does not
// know. The URL stays, so it can be corrected.
function showNotFound(text = "The link may be wrong, or the page was moved.") {
  show("notfound");
  $("#nf-text").textContent = text;
}
$("#nf-search").onsubmit = (e) => {
  e.preventDefault();
  navigate(paths.browse({ q: $("#nf-q").value.trim() }));
};

// The skip link's "#main" would be read as a route; move focus instead.
$(".skip").onclick = (e) => { e.preventDefault(); $("#main").focus(); };

applyTheme();
fillIcons();
bindShortcuts();
signedInChanged();
if (session.token) library.load();
start();
