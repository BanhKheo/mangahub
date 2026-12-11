// busy runs task while button shows a spinner (C-15). While it runs, more
// clicks are ignored, so a double click sends one request. The button keeps
// focus (it is not disabled); aria-busy tells screen readers it is working.
export async function busy(button, task) {
  if (!button || button.classList.contains("busy")) return;
  button.classList.add("busy");
  button.setAttribute("aria-busy", "true");
  try {
    return await task();
  } finally {
    button.classList.remove("busy");
    button.removeAttribute("aria-busy");
  }
}
