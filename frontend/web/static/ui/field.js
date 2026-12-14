import { icon } from "../icons/icons.js";
import { el } from "./dom.js";

// Form fields (C-17): a label, the control, an optional hint and an error
// line. The control points at the hint and the error with aria-describedby
// and is marked aria-invalid while it has an error.
//
// field() builds one for forms made in JS. Forms written in index.html use
// the same markup: <div class="field"> label, control, p.hint, p.field-error.
export function field({ label, input, hint = "", error = "" }) {
  const box = el("div", { class: "field" }, el("label", { for: input.id, text: label }), input);
  if (hint) {
    box.append(el("p", { class: "hint", id: input.id + "-hint", text: hint }));
    describe(input, input.id + "-hint");
  }
  if (error) setFieldError(input, error);
  return box;
}

function describe(input, id) {
  const ids = new Set((input.getAttribute("aria-describedby") || "").split(" ").filter(Boolean));
  ids.add(id);
  input.setAttribute("aria-describedby", [...ids].join(" "));
}

// setFieldError shows message under input; it clears itself when the value
// changes.
export function setFieldError(input, message) {
  const id = input.id + "-error";
  let line = document.getElementById(id);
  if (!line) {
    line = el("p", { class: "field-error", id });
    (input.closest(".field") || input.parentElement).append(line);
  }
  line.textContent = message;
  line.hidden = false;
  input.setAttribute("aria-invalid", "true");
  describe(input, id);
  input.addEventListener("input", () => clearFieldError(input), { once: true });
}

export function clearFieldError(input) {
  const line = document.getElementById(input.id + "-error");
  if (line) line.hidden = true;
  input.removeAttribute("aria-invalid");
}

export function clearFieldErrors(form) {
  for (const input of form.querySelectorAll("[aria-invalid]")) clearFieldError(input);
}

// passwordField adds a show/hide button and a Caps Lock warning to a
// password input (C-18). With rules it also lists them and ticks each one
// as it is met (C-29); rules is a list of [text, test(value)].
export function passwordField(input, { rules = null } = {}) {
  const toggle = el("button", { class: "pw-toggle", type: "button", "aria-label": "Show password", "aria-pressed": "false" }, icon("eye"));
  toggle.onclick = () => {
    const show = input.type === "password";
    input.type = show ? "text" : "password";
    toggle.setAttribute("aria-pressed", String(show));
    toggle.setAttribute("aria-label", show ? "Hide password" : "Show password");
    toggle.replaceChildren(icon(show ? "eye-off" : "eye"));
    input.focus();
  };
  const wrap = el("div", { class: "pw" });
  input.replaceWith(wrap);
  wrap.append(input, toggle);

  const caps = el("p", { class: "hint caps", id: input.id + "-caps", "aria-live": "polite", hidden: "" },
    el("span", { text: "Caps Lock is on" }));
  wrap.after(caps);
  describe(input, caps.id);
  const checkCaps = (e) => { caps.hidden = !e.getModifierState?.("CapsLock"); };
  input.addEventListener("keydown", checkCaps);
  input.addEventListener("keyup", checkCaps);
  input.addEventListener("blur", () => { caps.hidden = true; });

  if (rules) {
    const items = rules.map(([text]) => el("li", {}, icon("check"), el("span", { text }), el("span", { class: "sr-only", text: ", not met yet" })));
    const list = el("ul", { class: "pw-rules", id: input.id + "-rules" }, ...items);
    caps.after(list);
    describe(input, list.id);
    const update = () => rules.forEach(([, test], i) => {
      const met = test(input.value);
      items[i].classList.toggle("met", met);
      items[i].lastChild.textContent = met ? ", met" : ", not met yet";
    });
    input.addEventListener("input", update);
    input.form?.addEventListener("reset", () => setTimeout(update));
    update();
  }
}
