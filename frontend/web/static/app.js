import { authAPI } from "./auth/api.js";
import { mangaAPI } from "./manga/api.js";
import { libraryAPI } from "./library/api.js";
import { bindAuth } from "./auth/view.js";
import { bindBrowse } from "./manga/browse.js";
import { bindChat } from "./chat/view.js";
import { request } from "./api/http.js";
import { fillIcons } from "./icons/icons.js";
import { bindLibrary } from "./library/view.js";
import { bindMangaDetail, chapterLabel } from "./manga/detail.js";
import { readerAPI } from "./reader/api.js";
import { bindReader } from "./reader/view.js";
import { currentPath, navigate, notFound, paths, resolve, route, setPath, start } from "./routing/router.js";
import { saveSession, session } from "./session.js";
import { $, el, toast } from "./ui.js";

// Everyone can browse and open a manga. Reading, the library, chat and
// every change need an account: member routes and requireLogin ask a guest
// to sign in first, then carry on.
const PAGES = ["browse", "library", "chat", "manga", "reader"];
const TITLES = { browse: "MangaHub", library: "My library · MangaHub", chat: "Chat · MangaHub" };
const BACK_LABELS = { browse: "Home", library: "My library", chat: "Chat" };
let current = "browse";  // the page on screen
let shownPath = "";      // the URL of the page on screen; a cancelled sign-in returns here
let backTo = { path: "/", page: "browse" }; // where the manga page's Back link goes

const auth = authAPI(send);
const manga = mangaAPI(send);
const library = libraryAPI(send);
const login = bindAuth({
  auth,
  onLogin: (result) => { saveSession(result); renderHeader(); resolve(); },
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
const loadLibrary = bindLibrary({ library });

// requireLogin runs action now for a member, or after a guest logs in.
function requireLogin(reason, action) {
  if (session.token) return action();
  login.open({ reason, then: action });
}

async function send(method, path, body) {
  const { token } = session;
  try {
    return await request(method, path, { token, body });
  } catch (err) {
    if (err.status === 401 && token && token === session.token) {
      logout();
      throw new Error("Your session expired, please log in again");
    }
    throw err;
  }
}

// After a logout a member page cannot stay on screen: the reader falls back
// to its manga page and the library and chat to Browse.
function logout() {
  saveSession(null);
  chat.close();
  renderHeader();
  const path = currentPath();
  if (current === "reader") navigate("/manga/" + path.split("/")[2], { replace: true });
  else if (current === "library" || current === "chat") navigate("/", { replace: true });
  else resolve();
}

function renderHeader() {
  const who = $("#who");
  who.replaceChildren();
  if (session.token) {
    who.append(el("span", { class: "name", text: session.user.username }));
    if (session.user.role === "admin") who.append(el("span", { class: "pill", text: "admin" }));
    who.append(el("button", { class: "pill-btn", text: "Log out", onclick: logout }));
  } else {
    who.append(
      el("button", { class: "pill-btn ghost", text: "Create account", onclick: () => login.open({ register: true }) }),
      el("button", { class: "primary pill-btn", text: "Sign in", onclick: () => login.open() }),
    );
  }
}

// show puts page on screen. Pages other than the manga page and the reader
// are tabs: the manga page's Back link returns to the last one.
function show(page) {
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
// dialog over the page they were on (Browse on a first load); signing in
// re-runs the route, and closing the dialog puts the old URL back.
function member(reason, handler) {
  return (params, query) => {
    if (session.token) return handler(params, query);
    const back = shownPath || "/";
    if (!shownPath) showBrowse();
    login.open({
      reason: typeof reason === "function" ? reason(params) : reason,
      cancel: () => setPath(back),
    });
  };
}

function showBrowse() {
  show("browse");
  browse.load();
}

// The reason names the chapter when the guest came from its manga page.
function readReason({ id, chapter }) {
  const m = detail.current();
  const ch = m && m.id === id ? detail.chaptersOf(id).find((c) => c.id === chapter) : null;
  return ch ? "Sign in to read " + m.title + " " + chapterLabel(ch).toLowerCase() + "." : "Sign in to read this chapter.";
}

route("/", showBrowse);
route("/browse", showBrowse);
route("/manga/:id", ({ id }) => {
  const path = currentPath();
  return detail.open(id, () => currentPath() === path);
});
route("/read/:id/:chapter", member(readReason, async ({ id, chapter }) => {
  const path = currentPath();
  let found;
  try {
    found = await reader.prepare(id, chapter, { lang: detail.lang(), loaded: detail.chaptersOf(id) });
  } catch (err) { return toast(err.message, "error"); }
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
// The header search lives outside the Browse page; searching shows Browse.
$("#search-form").addEventListener("submit", () => { if (current !== "browse") navigate("/"); });

fillIcons();
renderHeader();
start();
