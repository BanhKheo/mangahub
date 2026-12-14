import { test } from "node:test";
import assert from "node:assert/strict";
import { filterChapters, publisher, readable, startIndex, stepChapter } from "../../static/manga/chapters.js";

const list = [
  { id: "a", chapter: "0" },
  { id: "b", chapter: "1" },
  { id: "c", chapter: "2", external_url: "https://publisher.example" },
  { id: "d", chapter: "3" },
  { id: "e", chapter: "10" },
  { id: "f", chapter: "11" },
];

test("filterChapters keeps numbers that start with the search", () => {
  assert.deepEqual(filterChapters(list, { find: "1" }).map(([ch]) => ch.id), ["b", "e", "f"]);
  assert.deepEqual(filterChapters(list, { find: "9" }), []);
});

test("filterChapters keeps each chapter's index and reverses for newest first", () => {
  const rows = filterChapters(list, { newestFirst: true });
  assert.deepEqual(rows[0], [list[5], 5]);
  assert.deepEqual(rows.at(-1), [list[0], 0]);
  assert.equal(list[0].id, "a", "the input list is not changed");
});

test("readable skips off-site chapters and bad indexes", () => {
  assert.equal(readable(list, 1), true);
  assert.equal(readable(list, 2), false);
  assert.equal(readable(list, -1), false);
  assert.equal(readable(list, 6), false);
});

test("stepChapter skips licensed chapters both ways", () => {
  assert.equal(stepChapter(list, 1, 1), 3);
  assert.equal(stepChapter(list, 3, -1), 1);
  assert.equal(stepChapter(list, 5, 1), -1);
  assert.equal(stepChapter(list, 0, -1), -1);
});

test("startIndex opens the chapter after the progress", () => {
  assert.equal(startIndex(list, 0), 0, "no progress starts at the first chapter");
  assert.equal(startIndex(list, 1), 3, "chapter 2 is off-site, so 3 is next");
  assert.equal(startIndex(list, 3), 4);
  assert.equal(startIndex(list, 99), 0, "past the end goes back to the first readable one");
  assert.equal(startIndex([{ chapter: "1", external_url: "x" }], 0), -1);
});

// Several uploads of one chapter, as MangaDex lists them: an upload with no
// volume comes after every other one.
const dupes = [
  { id: "1a", chapter: "1", group: "A" },
  { id: "1o", chapter: "1", external_url: "https://mangaplus.shueisha.co.jp/viewer/1" },
  { id: "2b", chapter: "2", group: "B" },
  { id: "2a", chapter: "2", group: "A" },
  { id: "3o", chapter: "3", external_url: "https://mangaplus.shueisha.co.jp/viewer/3" },
  { id: "4b", chapter: "4", group: "B" },
  { id: "1b", chapter: "1", group: "B" },
  { id: "x", chapter: "" },
];

test("stepChapter moves by number past other uploads of the same chapter", () => {
  assert.equal(stepChapter(dupes, 0, 1), 3, "from 1 by A to 2 by A");
  assert.equal(stepChapter(dupes, 2, 1), 5, "from 2 by B past the official 3 to 4");
  assert.equal(stepChapter(dupes, 5, -1), 2, "back from 4 by B to 2 by B");
  assert.equal(stepChapter(dupes, 6, 1), 2, "the late upload of 1 by B goes to 2 by B, not to the oneshot");
  assert.equal(stepChapter(dupes, 0, -1), -1);
});

test("publisher names known sites and falls back to the host", () => {
  assert.equal(publisher("https://mangaplus.shueisha.co.jp/viewer/1"), "MANGA Plus");
  assert.equal(publisher("https://www.viz.com/shonenjump/x"), "VIZ");
  assert.equal(publisher("https://www.example.org/c/1"), "example.org");
  assert.equal(publisher("not a url"), "the publisher's site");
});
