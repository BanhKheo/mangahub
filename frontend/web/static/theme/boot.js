// S-4: set data-theme on <html> before the first paint, so a light-theme
// reader never sees a dark flash. index.html loads this as a blocking
// classic script in <head>; theme/theme.js owns the setting after that.
try {
  let theme = localStorage.getItem("mh_theme");
  if (theme !== "light" && theme !== "dark") {
    theme = matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark";
  }
  document.documentElement.dataset.theme = theme;
} catch {
  // Storage blocked: the CSS default (dark) applies.
}
