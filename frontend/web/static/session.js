export const session = {
  token: load("mh_token"),
  user: JSON.parse(load("mh_user") || "null"),
};

export function saveSession(auth) {
  session.token = auth?.token ?? null;
  session.user = auth?.user ?? null;
  store("mh_token", session.token);
  store("mh_user", session.user ? JSON.stringify(session.user) : null);
}

function load(key) {
  try { return localStorage.getItem(key); } catch { return null; }
}
function store(key, value) {
  try { value == null ? localStorage.removeItem(key) : localStorage.setItem(key, value); } catch { /* private mode */ }
}
