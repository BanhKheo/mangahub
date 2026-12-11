import { authAPI } from "./auth/api.js";
import { mangaAPI } from "./manga/api.js";
import { libraryAPI } from "./library/api.js";
import { bindAuth } from "./auth/view.js";
import { bindBrowse } from "./manga/browse.js";
import { bindChat } from "./chat/view.js";
import { request } from "./api/http.js";
import { bindLibrary } from "./library/view.js";
import { bindMangaDetail } from "./manga/detail.js";
import { readerAPI } from "./reader/api.js";
import { bindReader } from "./reader/view.js";
import { saveSession, session } from "./session.js";
import { $, el } from "./ui.js";

// Everyone can browse and open a manga. Reading, the library, chat and
// every change need an account: those go through requireLogin.
const PAGES = ["browse", "library", "chat", "manga", "reader"];
const MEMBER_PAGES = { library: "Log in to keep a library of what you read.", chat: "Log in to chat with other readers." };
let lastTab = "browse"; // where the manga page's Back button returns to
let current = "browse"; // the page on screen

const auth = authAPI(send);
const manga = mangaAPI(send);
const library = libraryAPI(send);
const login = bindAuth({
  auth,
  onLogin: (result) => { saveSession(result); render(); },
  covers: () => manga.search({ limit: 12, offset: 0 }).then((d) => d.items),
});
const chat = bindChat({ session, currentPage });
const readerApi = readerAPI(send);
const reader = bindReader({ api: readerApi, library, onBack: () => detail.refresh() });
const detail = bindMangaDetail({
  manga, library, session, requireLogin,
  reader: readerApi,
  showPage: () => show("manga"),
  discuss: (room) => show("chat", room),
  read: (m, mine, list, i) => { show("reader"); reader.open(m, mine, list, i); },
});
const openManga = detail.open;
const browse = bindBrowse({ manga, openManga });
const loadLibrary = bindLibrary({ library, openManga });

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

function logout() {
  saveSession(null);
  chat.close();
  render();
}

function render() {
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
  const page = currentPage();
  // The manga page is reloaded so it shows (or hides) the reader's own
  // library entry and admin actions; a guest cannot stay in the reader.
  if (page === "manga" || (page === "reader" && !session.token)) detail.refresh();
  else if (page !== "reader") show(!session.token && MEMBER_PAGES[page] ? "browse" : page);
}

function currentPage() {
  return current;
}

function show(page, room) {
  if (MEMBER_PAGES[page] && !session.token) {
    return login.open({ reason: MEMBER_PAGES[page], then: () => show(page, room) });
  }
  if (!["manga", "reader"].includes(page)) lastTab = page;
  if (page === "manga" || page === "reader") chat.close(); // lastTab may still say "chat"
  current = page;
  if (page === "manga") $("#manga-back span").textContent = { browse: "Home", library: "My library", chat: "Chat" }[lastTab];
  for (const b of document.querySelectorAll("#tabs button")) b.classList.toggle("active", b.dataset.page === page);
  for (const p of PAGES) $("#page-" + p).hidden = p !== page;
  if (page === "browse") browse.load();
  if (page === "library") loadLibrary();
  if (page === "chat") chat.open(room);
}

$("#manga-back").onclick = () => show(lastTab);
$("#brand").onclick = (e) => { e.preventDefault(); show("browse"); };
$("#tabs").onclick = (e) => {
  if (e.target.dataset.page) show(e.target.dataset.page);
};
// The header search lives outside the Browse page; searching shows Browse.
$("#search-form").addEventListener("submit", () => { if (currentPage() !== "browse") show("browse"); });

render();
