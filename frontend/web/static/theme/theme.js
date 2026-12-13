const KEY = "mh_theme";
const CHOICES = ["system", "dark", "light"];
const systemLight = matchMedia("(prefers-color-scheme: light)");

// The colour theme (S-4): "system" (the default) follows the operating
// system, "dark" and "light" stay as chosen. The choice is saved in
// localStorage; theme/boot.js, a blocking script in index.html, applies it
// before the CSS paints, so the page never flashes the other theme.
export function themeChoice() {
  let saved = null;
  try { saved = localStorage.getItem(KEY); } catch { /* storage blocked */ }
  return CHOICES.includes(saved) ? saved : "system";
}

export function applyTheme(choice = themeChoice()) {
  const theme = choice === "system" ? (systemLight.matches ? "light" : "dark") : choice;
  document.documentElement.dataset.theme = theme;
}

export function setTheme(choice) {
  try {
    if (choice === "system") localStorage.removeItem(KEY);
    else localStorage.setItem(KEY, choice);
  } catch { /* storage blocked */ }
  applyTheme(choice);
}

// A system change applies at once while the choice is "system".
systemLight.addEventListener("change", () => { if (themeChoice() === "system") applyTheme(); });
