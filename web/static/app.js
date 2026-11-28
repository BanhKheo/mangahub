// MangaHub web client: REST calls for data, a WebSocket for chat.
"use strict";

const PAGE_SIZE = 24;
const STATUSES = [
  ["reading", "Reading"], ["completed", "Completed"], ["plan_to_read", "Plan to read"],
  ["on_hold", "On hold"], ["dropped", "Dropped"],
];
const $ = (sel) => document.querySelector(sel);

const state = {
  token: load("mh_token"),
  user: JSON.parse(load("mh_user") || "null"),
  offset: 0,
  total: 0,
  ws: null,
  room: "general",
  reconnect: null,
};

function load(key) {
  try { return localStorage.getItem(key); } catch { return null; }
}
function store(key, value) {
  try { value == null ? localStorage.removeItem(key) : localStorage.setItem(key, value); } catch { /* private mode */ }
}

// el builds an element; text is always set with textContent so user data never becomes HTML.
function el(tag, props = {}, ...children) {
  const node = document.createElement(tag);
  for (const [k, v] of Object.entries(props)) {
    if (k === "class") node.className = v;
    else if (k === "text") node.textContent = v;
    else if (k.startsWith("on")) node.addEventListener(k.slice(2), v);
    else node.setAttribute(k, v);
  }
  for (const c of children) if (c != null) node.append(c);
  return node;
}

function toast(message, kind = "") {
  const t = el("div", { class: "toast " + kind, text: message });
  $("#toasts").append(t);
  setTimeout(() => t.remove(), 4000);
}

async function api(method, path, body) {
  const headers = { "X-Mangahub-Client": "web" };
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (state.token) headers["Authorization"] = "Bearer " + state.token;
  let res;
  try {
    res = await fetch(path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
  } catch {
    throw new Error("Cannot reach the server");
  }
  if (res.status === 204) return null;
  const data = await res.json().catch(() => ({}));
  if (res.status === 401 && state.token) {
    logout();
    throw new Error("Your session expired, please log in again");
  }
  if (!res.ok) throw new Error(data.error || res.statusText);
  return data;
}

// ---------- auth ----------

function setSession(auth) {
  state.token = auth.token;
  state.user = auth.user;
  store("mh_token", auth.token);
  store("mh_user", JSON.stringify(auth.user));
  render();
}

function logout() {
  state.token = null;
  state.user = null;
  store("mh_token", null);
  store("mh_user", null);
  if (state.ws) state.ws.close();
  render();
}

function formData(form) {
  return Object.fromEntries(new FormData(form).entries());
}

$("#show-login").onclick = () => toggleAuth(true);
$("#show-register").onclick = () => toggleAuth(false);
function toggleAuth(login) {
  $("#login-form").hidden = !login;
  $("#register-form").hidden = login;
  $("#show-login").classList.toggle("active", login);
  $("#show-register").classList.toggle("active", !login);
}

$("#login-form").onsubmit = async (e) => {
  e.preventDefault();
  try {
    setSession(await api("POST", "/auth/login", formData(e.target)));
    toast("Welcome back, " + state.user.username + "!");
  } catch (err) { toast(err.message, "error"); }
};

$("#register-form").onsubmit = async (e) => {
  e.preventDefault();
  try {
    setSession(await api("POST", "/auth/register", formData(e.target)));
    toast("Account created. Welcome, " + state.user.username + "!");
  } catch (err) { toast(err.message, "error"); }
};

// ---------- layout ----------

function render() {
  const loggedIn = !!state.token;
  $("#tabs").hidden = !loggedIn;
  $("#page-auth").hidden = loggedIn;
  const who = $("#who");
  who.replaceChildren();
  if (loggedIn) {
    who.append(
      el("span", { text: state.user.username + (state.user.role === "admin" ? " (admin)" : "") }),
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

function show(page) {
  for (const b of document.querySelectorAll("#tabs button")) b.classList.toggle("active", b.dataset.page === page);
  for (const p of ["browse", "library", "chat"]) $("#page-" + p).hidden = p !== page;
  if (page === "browse" && !$("#results").childElementCount) search();
  if (page === "library") loadLibrary();
  if (page === "chat" && !state.ws) connectChat(state.room);
}

$("#tabs").onclick = (e) => {
  if (e.target.dataset.page) show(e.target.dataset.page);
};

// ---------- browse ----------

function cover(m) {
  if (m.cover_url) return el("img", { class: "cover", src: m.cover_url, alt: "", loading: "lazy", referrerpolicy: "no-referrer" });
  return el("div", { class: "cover", text: m.title.slice(0, 1).toUpperCase() });
}

function chapterText(n, total) {
  return n + "/" + (total > 0 ? total : "?");
}

async function search() {
  const f = formData($("#search-form"));
  const q = new URLSearchParams({ q: f.q, genre: f.genre, status: f.status, limit: PAGE_SIZE, offset: state.offset });
  try {
    const data = await api("GET", "/manga?" + q);
    state.total = data.total;
    $("#result-count").textContent = data.total ? data.total + " manga found" : "No manga found. Try broader search terms.";
    $("#results").replaceChildren(...data.items.map((m) =>
      el("button", { class: "manga card", onclick: () => openManga(m.id) },
        cover(m),
        el("div", { class: "meta" },
          el("span", { class: "title", text: m.title }),
          el("span", { class: "sub", text: m.author }),
          el("span", {}, el("span", { class: "pill " + m.status, text: m.status }), " ",
            el("span", { class: "sub", text: (m.total_chapters || "?") + " ch." })),
        ))));
    const page = Math.floor(state.offset / PAGE_SIZE) + 1;
    const pages = Math.max(1, Math.ceil(data.total / PAGE_SIZE));
    $("#page-info").textContent = "Page " + page + " of " + pages;
    $("#prev-page").disabled = state.offset === 0;
    $("#next-page").disabled = state.offset + PAGE_SIZE >= data.total;
  } catch (err) { toast(err.message, "error"); }
}

$("#search-form").onsubmit = (e) => { e.preventDefault(); state.offset = 0; search(); };
$("#search-form").onchange = (e) => { if (e.target.tagName === "SELECT") { state.offset = 0; search(); } };
$("#prev-page").onclick = () => { state.offset = Math.max(0, state.offset - PAGE_SIZE); search(); };
$("#next-page").onclick = () => { state.offset += PAGE_SIZE; search(); };

// ---------- manga detail ----------

async function openManga(id) {
  let m;
  try { m = await api("GET", "/manga/" + encodeURIComponent(id)); } catch (err) { return toast(err.message, "error"); }
  const body = $("#detail-body");
  const mine = m.my_entry;
  const chapterInput = el("input", { type: "number", min: 0, value: mine ? mine.current_chapter : 0, "aria-label": "Chapter" });
  const statusSelect = el("select", { "aria-label": "Status" },
    ...STATUSES.map(([v, label]) => el("option", { value: v, text: label })));
  statusSelect.value = mine ? mine.status : "reading";

  const actions = el("div", { class: "actions" });
  if (mine) {
    actions.append(
      el("label", { text: "Chapter " }, chapterInput),
      statusSelect,
      el("button", { class: "primary", text: "Save progress", onclick: async () => {
        try {
          await api("PUT", "/users/progress", { manga_id: m.id, current_chapter: Number(chapterInput.value), status: statusSelect.value });
          toast("Progress saved and synced");
          openManga(m.id);
        } catch (err) { toast(err.message, "error"); }
      } }),
      el("button", { text: "Remove", onclick: async () => {
        try { await api("DELETE", "/users/library/" + encodeURIComponent(m.id)); toast("Removed from library"); openManga(m.id); } catch (err) { toast(err.message, "error"); }
      } }),
    );
  } else {
    actions.append(statusSelect, el("button", { class: "primary", text: "Add to library", onclick: async () => {
      try { await api("POST", "/users/library", { manga_id: m.id, status: statusSelect.value }); toast("Added to your library"); openManga(m.id); } catch (err) { toast(err.message, "error"); }
    } }));
  }
  actions.append(el("button", { text: "Discuss in chat", onclick: () => {
    $("#detail").close();
    state.room = m.id;
    show("chat");
    switchRoom(m.id);
  } }));
  if (state.user && state.user.role === "admin" && m.status !== "completed") {
    actions.append(el("button", { text: "Release next chapter", onclick: async () => {
      try {
        const r = await api("POST", "/manga/" + encodeURIComponent(m.id) + "/release");
        toast(r.title + " chapter " + r.total_chapters + " released; followers notified over UDP");
        openManga(m.id);
      } catch (err) { toast(err.message, "error"); }
    } }));
  }

  body.replaceChildren(
    el("div", { class: "detail-head" }, cover(m),
      el("div", {},
        el("h2", { text: m.title }),
        el("div", { class: "muted", text: m.author }),
        el("div", { class: "tags" }, ...m.genres.map((g) => el("span", { class: "pill", text: g }))),
        el("div", {}, el("span", { class: "pill " + m.status, text: m.status }), " ",
          el("span", { class: "muted", text: (m.total_chapters || "unknown") + " chapters" })))),
    el("p", { text: m.description }),
    mine ? el("div", { class: "mine" },
      el("strong", { text: "Your progress: " }),
      el("span", { text: "chapter " + chapterText(mine.current_chapter, mine.total_chapters) + ", " + mine.status.replaceAll("_", " ") +
        (mine.rating ? ", rated " + mine.rating + "/10" : "") })) : null,
    actions,
  );
  if (!$("#detail").open) $("#detail").showModal();
}

// ---------- library ----------

async function loadLibrary() {
  const box = $("#library");
  let data;
  try {
    data = await api("GET", "/users/library?status=" + encodeURIComponent($("#library-filter").value));
  } catch (err) { return toast(err.message, "error"); }
  if (!data.items.length) {
    box.replaceChildren(el("p", { class: "muted", text: "Your library is empty. Browse manga and add some!" }));
    return;
  }
  const groups = STATUSES.map(([status, label]) => {
    const items = data.items.filter((e) => e.status === status);
    if (!items.length) return null;
    return el("div", { class: "lib-group" },
      el("h2", { text: label + " (" + items.length + ")" }),
      ...items.map(libraryRow));
  });
  box.replaceChildren(...groups.filter(Boolean));
}

function libraryRow(e) {
  const chapter = el("input", { type: "number", min: 0, value: e.current_chapter, "aria-label": "Chapter" });
  const rating = el("select", { "aria-label": "Rating" }, el("option", { value: 0, text: "No rating" }),
    ...[10, 9, 8, 7, 6, 5, 4, 3, 2, 1].map((n) => el("option", { value: n, text: n + "/10" })));
  rating.value = e.rating;
  const save = async (body) => {
    try {
      await api("PUT", "/users/progress", { manga_id: e.manga_id, ...body });
      toast("Saved " + e.manga_title);
      loadLibrary();
    } catch (err) { toast(err.message, "error"); }
  };
  chapter.onchange = () => save({ current_chapter: Number(chapter.value) });
  rating.onchange = () => save({ rating: Number(rating.value) });
  const pct = e.total_chapters > 0 ? Math.min(100, (100 * e.current_chapter) / e.total_chapters) : 0;
  return el("div", { class: "lib-row card" },
    el("div", { class: "t-cell" },
      el("div", { class: "t", text: e.manga_title, onclick: () => openManga(e.manga_id) }),
      el("div", { class: "bar" }, el("div", { style: "width:" + pct + "%" }))),
    el("span", { class: "muted", text: chapterText(e.current_chapter, e.total_chapters) }),
    chapter,
    el("button", { text: "+1", title: "Read the next chapter", onclick: () => save({ current_chapter: e.current_chapter + 1 }) }),
    rating);
}

$("#library-filter").onchange = loadLibrary;

// ---------- chat ----------

function connectChat(room) {
  clearTimeout(state.reconnect);
  const proto = location.protocol === "https:" ? "wss://" : "ws://";
  const ws = new WebSocket(proto + location.host + "/ws/chat");
  state.ws = ws;
  setChatState("connecting");
  ws.onopen = () => ws.send(JSON.stringify({ type: "join", token: state.token, room }));
  ws.onmessage = (ev) => handleChat(JSON.parse(ev.data));
  ws.onclose = () => {
    if (state.ws !== ws) return;
    state.ws = null;
    setChatState("offline");
    // Reconnect while logged in (UC-027); history comes back on join.
    if (state.token) state.reconnect = setTimeout(() => { if (currentPage() === "chat") connectChat(state.room); }, 3000);
  };
}

function switchRoom(room) {
  if (state.ws && state.ws.readyState === WebSocket.OPEN) state.ws.send(JSON.stringify({ type: "switch", room }));
  else if (!state.ws) connectChat(room);
}

function setChatState(s) {
  const pill = $("#chat-state");
  pill.textContent = s;
  pill.className = "pill " + (s === "online" ? "online" : "");
}

function handleChat(msg) {
  switch (msg.type) {
    case "joined":
      state.room = msg.room;
      setChatState("online");
      $("#chat-room").textContent = "#" + msg.room;
      $("#chat-log").replaceChildren(...(msg.history || []).map(chatLine));
      scrollChat();
      refreshUsers();
      break;
    case "users":
      $("#chat-users").replaceChildren(...msg.users.map((u) => el("li", { text: u.username + (u.room !== state.room ? " (#" + u.room + ")" : "") })));
      break;
    case "error":
      toast(msg.message, "error");
      break;
    default:
      $("#chat-log").append(chatLine(msg));
      scrollChat();
      if (msg.type === "system") refreshUsers();
  }
}

function refreshUsers() {
  if (state.ws && state.ws.readyState === WebSocket.OPEN) state.ws.send(JSON.stringify({ type: "users" }));
}

function chatLine(m) {
  const time = el("span", { class: "time", text: new Date(m.timestamp * 1000).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" }) });
  if (m.type === "system") return el("div", { class: "line system" }, time, el("span", { text: m.message }));
  if (m.type === "pm") {
    const label = m.username === state.user.username ? "to " + m.to : "from " + m.username;
    return el("div", { class: "line pm" }, time, el("span", { class: "user", text: "(pm " + label + ")" }), el("span", { text: m.message }));
  }
  return el("div", { class: "line" }, time, el("span", { class: "user", text: m.username + ":" }), el("span", { text: m.message }));
}

function scrollChat() {
  const log = $("#chat-log");
  log.scrollTop = log.scrollHeight;
}

$("#chat-form").onsubmit = (e) => {
  e.preventDefault();
  const input = e.target.message;
  const text = input.value.trim();
  if (!text || !state.ws || state.ws.readyState !== WebSocket.OPEN) return;
  const pm = text.match(/^\/pm\s+(\S+)\s+(.+)$/);
  state.ws.send(JSON.stringify(pm ? { type: "pm", to: pm[1], message: pm[2] } : { type: "message", message: text }));
  input.value = "";
};

$("#chat-general").onclick = () => switchRoom("general");

render();
