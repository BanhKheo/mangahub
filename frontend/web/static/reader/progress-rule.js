// The progress rule (R-4), kept pure for unit tests (A-16).
//
// progressTarget gives the chapter number to save when chapter ch of a
// manga with totalChapters is finished, or 0 when nothing should be saved:
//   - only whole chapter numbers count (chapter "12.5" saves 12);
//   - the catalogue's count caps it, because the server refuses more;
//   - progress never moves backwards (entry.current_chapter).
export function progressTarget(entry, ch, totalChapters = 0) {
  let num = Math.floor(Number(ch.chapter));
  if (totalChapters > 0) num = Math.min(num, totalChapters);
  if (!(num > 0)) return 0;
  if (entry && num <= entry.current_chapter) return 0;
  return num;
}
