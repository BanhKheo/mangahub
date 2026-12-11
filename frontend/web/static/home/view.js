import { POPULAR_GENRES } from "../manga/genres.js";
import { card, chapterText, cover } from "../manga/ui.js";
import { paths } from "../routing/router.js";
import { $, el } from "../ui/dom.js";
import { errorState } from "../ui/empty.js";
import { scroller } from "../ui/scroller.js";
import { done, loading } from "../ui/skeleton.js";
import { ago } from "../ui/time.js";
import { createSpotlight } from "./spotlight.js";

const SPOTLIGHT = 5;   // titles in the spotlight
const RELEASED = 9;    // rows in Recently released (3 columns of 3)

// Home (P-1) answers "what should I read?": a spotlight of big ongoing
// series that moves on by itself, the member's Continue reading row, every
// ongoing series in a row that scrolls, the latest chapter releases, and
// genre chips into Browse.
export function bindHome({ manga, library, session, requireLogin }) {
  let ongoing = null;    // ongoing titles, loaded once per visit to the site
  let loadingOngoing = false;

  $("#home-genres").replaceChildren(...POPULAR_GENRES.map((g) =>
    el("a", { class: "chip genre-chip", href: "#" + paths.browse({ genre: g }), text: g })));
  const spotlight = createSpotlight($("#spotlight"), { library, requireLogin });
  const ongoingRow = scroller($("#ongoing-row"), { prev: $("#ongoing-prev"), next: $("#ongoing-next"), label: "Ongoing series" });
  const continueRow = scroller($("#continue-row"), { label: "Continue reading" });

  // ---------- spotlight and ongoing ----------
  // The spotlight shows the ongoing titles with the most chapters, until the
  // API can rank titles itself. The row below holds every ongoing title.
  async function loadOngoing() {
    if (loadingOngoing) return;
    loadingOngoing = true;
    const spot = $("#spotlight"), row = $("#ongoing-row");
    loading(spot, "head", 1);
    loading(row, "card", 6);
    try {
      ongoing = (await manga.search({ status: "ongoing", sort: "chapters", limit: 100, offset: 0 })).items;
    } catch (err) {
      ongoing = null;
      done(spot); done(row);
      spot.replaceChildren(errorState("Could not load the spotlight", err, loadOngoing));
      row.replaceChildren(errorState("Could not load ongoing series", err, loadOngoing));
      return;
    } finally { loadingOngoing = false; }
    done(spot); done(row);
    spotlight.set(ongoing.slice(0, SPOTLIGHT));
    $("#ongoing-shelf").hidden = !ongoing.length;
    row.replaceChildren(...ongoing.map((m) => card(m)));
    row.scrollLeft = 0;
    ongoingRow.refresh();
  }

  // ---------- recently released ----------
  // Titles by their last chapter release. Seeded titles have never had one
  // (updated_at is when they were added), so only real releases are listed
  // and the section stays hidden until the first one.
  async function loadReleased() {
    let data;
    try { data = await manga.search({ sort: "updated", limit: RELEASED, offset: 0 }); } catch { return; }
    const released = data.items.filter((m) => m.updated_at > m.added_at);
    $("#released-shelf").hidden = !released.length;
    $("#released-list").replaceChildren(...released.map((m) => el("li", {},
      el("a", { class: "released", href: "#" + paths.manga(m.id) },
        el("span", { class: "rec-cover" }, cover(m)),
        el("span", { class: "rec-text" },
          el("span", { class: "rec-title", text: m.title }),
          el("span", { class: "rec-sub mono", text: "Ch. " + m.total_chapters + " · " + ago(m.updated_at * 1000) }))))));
  }

  // ---------- continue reading (members) ----------
  // Library entries being read, most recently updated first. Each card
  // opens the reader at the next chapter.
  async function loadContinue() {
    const shelf = $("#continue-shelf"), row = $("#continue-row");
    if (!session.token) { shelf.hidden = true; return; }
    shelf.hidden = false;
    if (!row.childElementCount) loading(row, "card", 6);
    let data;
    try { data = await library.list("reading"); } catch (err) {
      done(row);
      row.replaceChildren(errorState("Could not load what you are reading", err, loadContinue));
      return;
    }
    done(row);
    shelf.hidden = !data.items.length;
    row.replaceChildren(...data.items.map((e) => card(
      { id: e.manga_id, title: e.manga_title },
      { href: "#" + paths.manga(e.manga_id, { start: true }), chapter: "Next: ch. " + (e.current_chapter + 1), sub: "Read " + chapterText(e.current_chapter, e.total_chapters) })));
    continueRow.refresh();
  }

  return {
    load() {
      if (!ongoing) loadOngoing();
      loadContinue();
      loadReleased();
    },
  };
}
