// DOM helpers shared by every view.
export const $ = (sel) => document.querySelector(sel);

// el builds an element; text is always set with textContent so user data never becomes HTML.
export function el(tag, props = {}, ...children) {
  const node = document.createElement(tag);
  for (const [k, v] of Object.entries(props)) {
    if (k === "class") node.className = v;
    else if (k === "text") node.textContent = v;
    else if (k === "style") node.style.cssText = v; // CSSOM, which the CSP allows (an attribute is not)
    else if (k.startsWith("on")) node.addEventListener(k.slice(2), v);
    else node.setAttribute(k, v);
  }
  for (const c of children) if (c != null) node.append(c);
  return node;
}

export function formData(form) {
  return Object.fromEntries(new FormData(form).entries());
}
