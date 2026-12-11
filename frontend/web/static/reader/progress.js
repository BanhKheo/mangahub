import { toast } from "../ui/toast.js";
import { progressTarget } from "./progress-rule.js";

const POS_KEY = "mh_reader_pos";
const MAX_POSITIONS = 200;  // chapters remembered
const SAVE_DELAY = 800;     // ms: progress is saved once the reader settles

// Reading progress (R-4).
//
// Finishing a chapter saves it as read (PUT /users/progress with the whole
// chapter number), but never moves progress backwards. A title that is not
// in the library yet is added with status "reading", with Undo. The page
// reached is kept per chapter in localStorage, so reopening a chapter goes
// back to it.
export function createProgress({ library }) {
  let timer = 0;

  // finished saves chapter ch of manga m as read. entry is the library
  // entry (or null); it returns the entry as it is after the save.
  function finished(m, entry, ch) {
    // The server refuses a chapter past the catalogue's count, which can lag
    // behind MangaDex: progressTarget saves the count then.
    const num = progressTarget(entry, ch, m.total_chapters);
    if (!num) return Promise.resolve(entry);
    clearTimeout(timer);
    return new Promise((resolve) => {
      timer = setTimeout(async () => {
        let added = false;
        try {
          if (!entry) {
            await library.add(m.id, "reading");
            entry = { status: "reading", current_chapter: 0 };
            added = true;
          }
          await library.update(m.id, { current_chapter: num });
          entry = { ...entry, current_chapter: num };
          if (added) {
            toast("Added to your library, read up to ch. " + num, "", {
              action: { label: "Undo", run: () => library.remove(m.id).then(() => toast("Removed from your library"), (err) => toast(err.message, "error")) },
            });
          } else {
            toast("Chapter " + num + " saved as read");
          }
        } catch (err) {
          toast((added ? "Added to your library, but could not save your progress: " : "Could not save your progress: ") + err.message, "error");
        }
        resolve(entry);
      }, SAVE_DELAY);
    });
  }

  return { finished };
}

function positions() {
  try { return JSON.parse(localStorage.getItem(POS_KEY) || "{}") || {}; } catch { return {}; }
}

export function savedPage(chapterId) {
  return positions()[chapterId] || 0;
}

// savePage remembers page n of a chapter (0 forgets it); the oldest entries
// are dropped.
export function savePage(chapterId, n) {
  const all = positions();
  if (all[chapterId] === n) return;
  delete all[chapterId];
  if (n > 0) all[chapterId] = n;
  const keys = Object.keys(all);
  for (const k of keys.slice(0, Math.max(0, keys.length - MAX_POSITIONS))) delete all[k];
  try { localStorage.setItem(POS_KEY, JSON.stringify(all)); } catch { /* storage blocked */ }
}
