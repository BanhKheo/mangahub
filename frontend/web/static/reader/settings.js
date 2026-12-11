import { $, el } from "../ui/dom.js";

const KEY = "mh_reader";

// The reader settings (R-1). Each choice is saved in localStorage as one
// JSON object and is the default the next time.
//
// Direction defaults to "auto": right to left for Japanese titles (manga),
// left to right for the rest, from the original language the chapter API
// reports. Choosing a direction fixes it for every title.
export const OPTIONS = {
  mode: { label: "Reading mode", choices: [["strip", "Long strip"], ["single", "Single page"], ["double", "Double page"]] },
  direction: { label: "Direction (page modes)", choices: [["auto", "Auto"], ["ltr", "Left to right"], ["rtl", "Right to left"]] },
  fit: { label: "Fit", choices: [["width", "Fit width"], ["height", "Fit height"], ["original", "Original"]] },
  width: { label: "Max width (long strip)", choices: [["600", "600"], ["820", "820"], ["1000", "1000"], ["full", "Full"]] },
  gap: { label: "Page gap (long strip)", choices: [["0", "None"], ["8", "8px"]] },
  background: { label: "Background", choices: [["dark", "Dark"], ["black", "Black"], ["light", "Light"]] },
  header: { label: "Header", choices: [["auto", "Auto-hide"], ["always", "Always shown"]] },
};

const DEFAULTS = { mode: "strip", direction: "auto", fit: "width", width: "820", gap: "0", background: "dark", header: "auto" };

export function loadSettings() {
  let saved = {};
  try { saved = JSON.parse(localStorage.getItem(KEY) || "{}") || {}; } catch { saved = {}; }
  const s = { ...DEFAULTS };
  // Keep only known values, so an old or edited entry cannot break the reader.
  for (const [k, { choices }] of Object.entries(OPTIONS)) {
    if (choices.some(([v]) => v === saved[k])) s[k] = saved[k];
  }
  return s;
}

// readingDirection turns the setting into "ltr" or "rtl" for one title:
// "auto" reads Japanese right to left and anything else (Korean, Chinese,
// unknown) left to right.
export function readingDirection(setting, originalLanguage) {
  if (setting === "ltr" || setting === "rtl") return setting;
  return originalLanguage === "ja" ? "rtl" : "ltr";
}

export function saveSettings(s) {
  try { localStorage.setItem(KEY, JSON.stringify(s)); } catch { /* storage blocked */ }
}

// bindSettings fills the settings panel: one group of radio buttons per
// setting. onChange(settings) runs after every change.
export function bindSettings({ onChange }) {
  const dialog = $("#reader-settings");
  let settings = loadSettings();

  const groups = Object.entries(OPTIONS).map(([key, { label, choices }]) =>
    el("fieldset", { class: "seg-field" },
      el("legend", { text: label }),
      el("div", { class: "seg" }, ...choices.map(([value, text]) => el("label", {},
        el("input", { type: "radio", name: "rs-" + key, value, ...(settings[key] === value ? { checked: "" } : {}) }),
        el("span", { text }))))));
  $("#reader-settings-body").replaceChildren(...groups);

  $("#reader-settings-body").addEventListener("change", (e) => {
    const key = e.target.name.slice(3);
    settings = { ...settings, [key]: e.target.value };
    saveSettings(settings);
    onChange(settings);
  });
  dialog.addEventListener("click", (e) => { if (e.target === dialog) dialog.close(); });

  // The Settings page (P-8b) writes the same storage, so read it again.
  function refresh() {
    settings = loadSettings();
    for (const input of dialog.querySelectorAll("input[type=radio]")) input.checked = settings[input.name.slice(3)] === input.value;
  }

  return {
    get: () => { refresh(); return settings; },
    open() {
      if (dialog.open) return dialog.close();
      refresh();
      dialog.showModal();
      dialog.querySelector("input:checked")?.focus();
    },
  };
}
