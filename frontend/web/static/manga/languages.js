// Language names for the chapter list (MangaDex codes such as "en", "vi",
// "pt-br", "es-la"). Pure, so the unit tests can cover them.

// MangaDex codes that are not BCP 47 tags.
const TAGS = { "es-la": "es-419", "zh-ro": "zh-Latn", "ja-ro": "ja-Latn", "ko-ro": "ko-Latn" };

let names = null;

// languageName gives an English name for a MangaDex language code, or the
// code itself when the browser cannot name it.
export function languageName(code) {
  try {
    names ||= new Intl.DisplayNames(["en"], { type: "language" });
    return names.of(TAGS[code] || code) || code;
  } catch {
    return code;
  }
}

// otherLanguages splits the languages MangaDex has (null when unknown) into
// those this site offers (offered: codes in menu order), other than the one
// on screen, and the rest.
export function otherLanguages(available, offered, current) {
  if (!available) return { offered: [], elsewhere: [] };
  return {
    offered: offered.filter((code) => code !== current && available.includes(code)),
    elsewhere: available.filter((code) => !offered.includes(code)),
  };
}
