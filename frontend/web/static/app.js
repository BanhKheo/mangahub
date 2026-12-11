import { authAPI } from "./auth/api.js";
import { mangaAPI } from "./manga/api.js";
import { libraryAPI } from "./library/api.js";
import { bindAuth } from "./auth/view.js";
import { bindBrowse } from "./manga/browse.js";
import { bindChat } from "./chat/view.js";
import { request } from "./api/http.js";
import { bindHeader } from "./header/header.js";
import { bindSearch } from "./header/search.js";
import { bindHome } from "./home/view.js";
import { bindHoverCard } from "./manga/hovercard.js";
import { fillIcons } from "./icons/icons.js";
import { bindLibrary } from "./library/view.js";
import { bindMangaDetail, chapterLabel } from "./manga/detail.js";
import { readerAPI } from "./reader/api.js";
import { bindReader } from "./reader/view.js";
import { currentPath, navigate, notFound, paths, resolve, route, setPath, start } from "./routing/router.js";
import { saveSession, session } from "./session.js";
import { $ } from "./ui/dom.js";
import { toast } from "./ui/toast.js";

// Everyone can browse and open a manga. Reading, the library, chat and
// every change need an account: member routes and requireLogin ask a guest
// to sign in first, then carry on.
const PAGES = ["home", "browse", "library", "chat", "manga", "reader"];
const TITLES = { home: "MangaHub", browse: "Browse · MangaHub", library: "My library · MangaHub", chat: "Chat · MangaHub" };
const BACK_LABELS = { home: "Home", browse: "Browse", library: "My library", chat: "Chat" };
let current = "home";    // the page on screen
let shownPath = "";      // the URL of the page on screen; a cancelled sign-in returns here
let backTo = { path: "/", page: "home" }; // where the manga page's Back link goes

const auth = authAPI(send);
const manga = mangaAPI(send);
const library = libraryAPI(send);
const login = bindAuth({
  auth,
  onLogin: (result) => { saveSession(result); header.render(); resolve(); },
  covers: () => manga.search({ limit: 12, offset: 0 }).then((d) => d.items),
});
const chat = bindChat({ session, currentPage: () => current });
const readerApi = readerAPI(send);
const reader = bindReader({ api: readerApi, manga, library });
const detail = bindMangaDetail({
  manga, library, session, requireLogin,
  reader: readerApi,
  showPage: () => show("manga"),
  discuss: (room) => navigate(paths.chat(room)),
});
const browse = bindBrowse({ manga });
const home = bindHome({ manga, library, session, requireLogin });
const header = bindHeader({ session, login, logout });
bindSearch({ manga });
bindHoverCard({ library, requireLogin });
const loadLibrary = bindLibrary({ library });

// requireLogin runs action now for a member, or after a guest logs in.
function requireLogin(reason, action) {
  if (session.token) return action();
  login.open({ reason, then: action });
}

// send makes an API call with the session's token. When the token has
// expired (401), the sign-in dialog opens over the page and the call is
// retried after the login (F-2); closing the dialog ends the session.
let relogin = null; // shared by every call that hit the expired token

async function send(method, path, body) {
  const { token } = session;
  try {
    return await request(method, path, { token, body });
  } catch (err) {
    if (err.status !== 401 || !token) throw err;
    if (token === session.token) expire();
    if (relogin) await relogin;
    if (!session.token) throw new Error("Your session expired, please log in again");
    return request(method, path, { token: session.token, body });
  }
}

function expire() {
  saveSession(null);
  chat.close();
  header.render();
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
  chat.close();
  header.render();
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
  if (page !== "manga" && page !== "reader") {
    backTo = { path: currentPath(), page };
    document.title = TITLES[page];
  }
  if (page === "manga") {
    $("#manga-back").href = "#" + backTo.path;
    $("#manga-back span").textContent = BACK_LABELS[backTo.page];
  }
  current = page;
  shownPath = currentPath();
  for (const a of document.querySelectorAll("#tabs a")) {
    if (a.dataset.page === page) a.setAttribute("aria-current", "page");
    else a.removeAttribute("aria-current");
  }
  for (const p of PAGES) $("#page-" + p).hidden = p !== page;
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
    found = await reader.prepare(id, chapter, { lang: detail.lang(), loaded: detail.chaptersOf(id) });
  } catch (err) {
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
route("/library", member("Sign in to keep a library of what you read.", () => {
  show("library");
  return loadLibrary();
}));
route("/chat/:room?", member("Sign in to chat with other readers.", ({ room }) => {
  show("chat");
  chat.open(room);
}));
notFound(() => navigate("/", { replace: true }));

// The skip link's "#main" would be read as a route; move focus instead.
$(".skip").onclick = (e) => { e.preventDefault(); $("#main").focus(); };

fillIcons();
header.render();
start();
