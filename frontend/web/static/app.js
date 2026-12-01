import { authAPI } from "./auth/api.js";
import { mangaAPI } from "./manga/api.js";
import { libraryAPI } from "./library/api.js";
import { bindAuth } from "./auth/view.js";
import { bindBrowse } from "./manga/browse.js";
import { bindChat } from "./chat/view.js";
import { request } from "./api/http.js";
import { bindLibrary } from "./library/view.js";
import { bindMangaDetail } from "./manga/detail.js";
import { saveSession, session } from "./session.js";
import { $, el } from "./ui.js";

const auth = authAPI(send);
const manga = mangaAPI(send);
const library = libraryAPI(send);
const chat = bindChat({ session, currentPage });
const openManga = bindMangaDetail({ manga, library, session, discuss: (room) => show("chat", room) });
const search = bindBrowse({ manga, openManga });
const loadLibrary = bindLibrary({ library, openManga });
bindAuth({ auth, onLogin: (auth) => { saveSession(auth); render(); } });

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
  const loggedIn = !!session.token;
  $("#tabs").hidden = !loggedIn;
  $("#page-auth").hidden = loggedIn;
  const who = $("#who");
  who.replaceChildren();
  if (loggedIn) {
    who.append(
      el("span", { text: session.user.username + (session.user.role === "admin" ? " (admin)" : "") }),
      el("button", { text: "Log out", onclick: logout }),
    );
    show(currentPage());
  } else {
    for (const p of ["browse", "library", "chat"]) $("#page-" + p).hidden = true;
  }
}

function currentPage() {
  return document.querySelector("#tabs button.active")?.dataset.page || "browse";
}

function show(page, room) {
  for (const b of document.querySelectorAll("#tabs button")) b.classList.toggle("active", b.dataset.page === page);
  for (const p of ["browse", "library", "chat"]) $("#page-" + p).hidden = p !== page;
  if (page === "browse" && !$("#results").childElementCount) search();
  if (page === "library") loadLibrary();
  if (page === "chat") chat.open(room);
}

$("#tabs").onclick = (e) => {
  if (e.target.dataset.page) show(e.target.dataset.page);
};

render();
