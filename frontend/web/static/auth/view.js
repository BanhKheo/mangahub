import { $, el, formData, toast } from "../ui.js";
import { coverURL } from "../reader/api.js";

const DEFAULT_REASON = "Sign in to keep your library, reading progress and chat across devices.";

// The sign-in / register dialog: a wall of covers on the left, the form on
// the right. Guests can browse freely; anything else opens this dialog, and
// the action they tried runs once they are logged in.
export function bindAuth({ auth, onLogin, covers }) {
  const dialog = $("#auth");
  let pending = null; // what to do after a successful login
  let cancel = null;  // what to do if the dialog closes without a login
  let collage = false;

  function toggle(login) {
    $("#login-form").hidden = !login;
    $("#register-form").hidden = login;
    $("#auth-title").textContent = login ? "Sign in" : "Create your account";
    $("#auth-hello").textContent = login ? "Welcome back" : "Join MangaHub";
  }
  $("#show-login").onclick = () => { toggle(true); $("#login-username").focus(); };
  $("#show-register").onclick = () => { toggle(false); $("#reg-username").focus(); };

  // The cover wall is filled once, from the catalogue; covers MangaDex does
  // not have are dropped rather than shown as placeholders.
  async function fillCollage() {
    if (collage || !covers) return;
    collage = true;
    try {
      const list = await covers();
      $("#auth-collage").replaceChildren(...list.map((m) => {
        const img = el("img", { src: coverURL(m.id), alt: "", decoding: "async" });
        img.addEventListener("error", () => img.remove(), { once: true });
        return img;
      }));
    } catch { collage = false; }
  }

  function open({ reason = "", register = false, then = null, cancel: onCancel = null } = {}) {
    pending = then;
    cancel = onCancel;
    $("#auth-reason").textContent = reason || DEFAULT_REASON;
    toggle(!register);
    fillCollage();
    if (!dialog.open) dialog.showModal();
    (register ? $("#reg-username") : $("#login-username")).focus();
  }
  dialog.addEventListener("close", () => {
    const undo = cancel;
    pending = cancel = null;
    if (undo) undo();
  });
  // A click on the backdrop (outside the dialog box) closes it.
  dialog.addEventListener("click", (e) => { if (e.target === dialog) dialog.close(); });

  async function finish(result, message) {
    const next = pending;
    pending = cancel = null;
    dialog.close();
    onLogin(result);
    toast(message);
    if (next) next();
  }

  $("#login-form").onsubmit = async (e) => {
    e.preventDefault();
    try {
      const result = await auth.login(formData(e.target));
      e.target.reset();
      finish(result, "Welcome back, " + result.user.username);
    } catch (err) { toast(err.message, "error"); }
  };

  $("#register-form").onsubmit = async (e) => {
    e.preventDefault();
    try {
      const result = await auth.register(formData(e.target));
      e.target.reset();
      finish(result, "Account created. Welcome, " + result.user.username);
    } catch (err) { toast(err.message, "error"); }
  };

  return { open };
}
