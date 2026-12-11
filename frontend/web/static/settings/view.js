import { loadSettings, OPTIONS, saveSettings } from "../reader/settings.js";
import { setTheme, themeChoice } from "../theme/theme.js";
import { $, el } from "../ui/dom.js";
import { toast } from "../ui/toast.js";

const THEMES = [["system", "System"], ["dark", "Dark"], ["light", "Light"]];
const READER_DEFAULTS = ["mode", "fit", "direction"]; // P-8b; the reader panel has the rest
const LANG_KEY = "mh_reader_lang";

// The Settings page (P-8) at #/settings: theme, reader defaults and the
// account. Every change saves at once; there is no Save button.
export function bindSettingsPage({ session, logout }) {
  const body = $("#settings-body");

  // seg builds one group of radio buttons, as in the reader panel.
  function seg(name, label, choices, value, onChange) {
    return el("fieldset", { class: "seg-field" },
      el("legend", { text: label }),
      el("div", { class: "seg" }, ...choices.map(([v, text]) => el("label", {},
        el("input", { type: "radio", name, value: v, ...(v === value ? { checked: "" } : {}), onchange: () => onChange(v) }),
        el("span", { text })))));
  }

  function show() {
    const reader = loadSettings();
    const langSelect = $("#reader-lang"); // the manga page's language list
    const lang = el("select", { id: "settings-lang" },
      ...[...langSelect.options].map((o) => el("option", { value: o.value, text: o.text })));
    lang.value = langSelect.value;
    lang.onchange = () => {
      langSelect.value = lang.value;
      try { localStorage.setItem(LANG_KEY, lang.value); } catch { /* storage blocked */ }
      saved();
    };

    const sections = [
      section("Appearance", "The theme follows your system until you pick one.",
        seg("st-theme", "Theme", THEMES, themeChoice(), (v) => { setTheme(v); saved(); })),
      section("Reader", "Defaults for every chapter. The reader's settings panel (S) changes them too.",
        ...READER_DEFAULTS.map((key) => seg("st-" + key, OPTIONS[key].label, OPTIONS[key].choices, reader[key], (v) => {
          saveSettings({ ...loadSettings(), [key]: v });
          saved();
        })),
        el("div", { class: "field settings-lang" }, el("label", { for: "settings-lang", text: "Default chapter language" }), lang)),
    ];
    if (session.user) {
      const { username, email } = session.user;
      sections.push(section("Account", "",
        el("dl", { class: "account" },
          el("dt", { text: "Username" }), el("dd", { text: username }),
          el("dt", { text: "Email" }), el("dd", { text: email || "Not set" })),
        el("button", { class: "pill-btn danger", type: "button", text: "Log out from this device", onclick: logout })));
    }
    body.replaceChildren(...sections);
  }

  function section(title, note, ...children) {
    return el("section", { class: "settings-card" },
      el("h3", { text: title }),
      note ? el("p", { class: "muted settings-note", text: note }) : null,
      ...children);
  }

  // One quiet toast for a burst of changes.
  let timer = 0;
  function saved() {
    clearTimeout(timer);
    timer = setTimeout(() => toast("Settings saved on this device"), 400);
  }

  return { show };
}
