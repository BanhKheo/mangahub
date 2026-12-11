// Browse filters (P-2b to P-2d), kept apart from the page so they can be
// tested without a browser.

export const MAX_GENRES = 5;

// P-2b: the catalogue orders the API offers. Title is the default, so it
// stays out of the URL.
export const SORTS = [["", "Title A–Z"], ["chapters", "Most chapters"], ["updated", "Recently updated"], ["added", "Newest added"]];
// P-2d: the letter strip; "#" is every title that does not start with a letter.
export const LETTERS = ["#", ..."ABCDEFGHIJKLMNOPQRSTUVWXYZ"];

// parseBrowse turns a /browse query into filters, dropping unknown values.
// genre holds one genre or a comma list (P-2c).
export function parseBrowse(query) {
  const genres = [...new Set(String(query.genre || "").split(",").map((g) => g.trim()).filter(Boolean))].slice(0, MAX_GENRES);
  const letter = String(query.letter || "").toUpperCase();
  return {
    q: String(query.q || "").trim(),
    genres,
    status: query.status || "",
    sort: SORTS.some(([v]) => v && v === query.sort) ? query.sort : "",
    letter: LETTERS.includes(letter) ? letter : "",
    page: Math.max(1, Math.floor(Number(query.page)) || 1),
  };
}

export function heading({ q, genres = [], status, letter }) {
  if (q) return "Results for “" + q + "”";
  const st = status ? status.charAt(0).toUpperCase() + status.slice(1) + " " : "";
  const by = letter ? (letter === "#" ? " (0–9 and symbols)" : " starting with " + letter) : "";
  if (genres.length) return st + genres.join(" + ") + " manga" + by;
  return (status ? st + "manga" : "All manga") + by;
}
