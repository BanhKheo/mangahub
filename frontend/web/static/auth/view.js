import { coverURL } from "../reader/api.js";
import { busy } from "../ui/busy.js";
import { $, el, formData } from "../ui/dom.js";
import { clearFieldErrors, passwordField, setFieldError } from "../ui/field.js";
import { toast } from "../ui/toast.js";

const DEFAULT_REASON = "Sign in to keep your library, reading progress and chat across devices.";
const LAST_USER = "mh_last_user"; // the last username that signed in (C-30)

// The password rules the server checks (pkg/utils.ValidatePassword).
const PASSWORD_RULES = [
  ["At least 8 characters", (v) => v.length >= 8],
  ["A letter", (v) => /\p{L}/u.test(v)],
  ["A digit", (v) => /\p{Nd}/u.test(v)],
];

// The sign-in / register dialog: a wall of covers on the left, the form on
// the right. Guests can browse freely; anything else opens this dialog, and
// the action they tried runs once they are logged in.
export function bindAuth({ auth, onLogin, covers }) {
  const dialog = $("#auth");
  const loginForm = $("#login-form");
  const registerForm = $("#register-form");
  let pending = null; // what to do after a successful login
  let cancel = null;  // what to do if the dialog closes without a login
  let collage = false;

  passwordField($("#login-password"));
  passwordField($("#reg-password"), { rules: PASSWORD_RULES });

  function toggle(login) {
    loginForm.hidden = !login;
    registerForm.hidden = login;
    $("#auth-title").textContent = login ? "Sign in" : "Create your account";
    $("#auth-hello").textContent = login ? "Welcome back" : "Join MangaHub";
  }
  $("#show-login").onclick = () => { toggle(true); focusLogin(); };
  $("#show-register").onclick = () => { toggle(false); $("#reg-username").focus(); };

  // A returning reader finds their username filled in and starts on the password.
  function focusLogin() {
    const name = $("#login-username");
    if (!name.value) name.value = readLastUser();
    (name.value ? $("#login-password") : name).focus();
  }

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
    clearFieldErrors(loginForm);
    clearFieldErrors(registerForm);
    toggle(!register);
    fillCollage();
    if (!dialog.open) dialog.showModal();
    if (register) $("#reg-username").focus();
    else focusLogin();
  }
  dialog.addEventListener("close", () => {
    const undo = cancel;
    pending = cancel = null;
    if (undo) undo();
  });
  // A click on the backdrop (outside the dialog box) closes it.
  dialog.addEventListener("click", (e) => { if (e.target === dialog) dialog.close(); });

  function finish(result, message) {
    const next = pending;
    pending = cancel = null;
    try { localStorage.setItem(LAST_USER, result.user.username); } catch { /* storage blocked */ }
    dialog.close();
    onLogin(result);
    toast(message);
    if (next) next();
  }

  // submit checks the form here first, so errors show under their fields
  // (C-28) the same way whether the browser or the server found them.
  function submit(form, check, send, welcome) {
    form.onsubmit = (e) => {
      e.preventDefault();
      clearFieldErrors(form);
      const errors = check();
      if (showErrors(errors)) return;
      busy(form.querySelector("[type=submit]"), async () => {
        try {
          const result = await send(formData(form));
          form.reset();
          finish(result, welcome(result));
        } catch (err) {
          if (!showErrors([serverError(form, err)])) toast(err.message, "error");
        }
      });
    };
  }

  submit(loginForm, () => [
    required($("#login-username"), "Enter your email or username."),
    required($("#login-password"), "Enter your password."),
  ], auth.login, (r) => "Welcome back, " + r.user.username);

  submit(registerForm, () => {
    const name = $("#reg-username"), email = $("#reg-email"), pw = $("#reg-password");
    return [
      !/^[A-Za-z0-9_]{3,30}$/.test(name.value.trim()) && [name, "Use 3 to 30 letters, digits or _."],
      email.value && !email.validity.valid && [email, "Enter an email such as you@example.com, or leave it empty."],
      !PASSWORD_RULES.every(([, test]) => test(pw.value)) && [pw, "Meet all three password rules first."],
    ];
  }, auth.register, (r) => "Account created. Welcome, " + r.user.username);

  return { open };
}

function required(input, message) {
  return !input.value.trim() && [input, message];
}

// showErrors puts each [input, message] under its field and focuses the
// first one. It reports whether there was any.
function showErrors(errors) {
  const list = errors.filter(Boolean);
  for (const [input, message] of list) setFieldError(input, message);
  if (list.length) list[0][0].focus();
  return list.length > 0;
}

// serverError matches an API error to the field it is about, or returns
// null for errors that belong in a toast.
function serverError(form, err) {
  const msg = err.message.toLowerCase();
  const login = form.id === "login-form";
  const pick = (name) => form.querySelector(`[name=${name}]`);
  if (login && err.status === 404) return [pick("username"), "No account with that name. Check it, or create an account."];
  if (login && err.status === 401) return [pick("password"), "Wrong password."];
  if (login) return null;
  if (/^(email|invalid email)/.test(msg)) return [pick("email"), err.status === 409 ? "This email is already registered." : capitalise(err.message) + "."];
  if (msg.startsWith("username")) return [pick("username"), err.status === 409 ? "This username is taken. Pick another one." : capitalise(err.message) + "."];
  if (msg.startsWith("password")) return [pick("password"), capitalise(err.message) + "."];
  return null;
}

function capitalise(s) {
  return s.charAt(0).toUpperCase() + s.slice(1);
}

function readLastUser() {
  try { return localStorage.getItem(LAST_USER) || ""; } catch { return ""; }
}
