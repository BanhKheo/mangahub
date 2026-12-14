import { test } from "node:test";
import assert from "node:assert/strict";
import { fakeStorage } from "./storage.mjs";

const store = fakeStorage();
const { clearHistory, readHistory, recordHistory } = await import("../../static/history/history.js");
const { loadSettings, saveSettings } = await import("../../static/reader/settings.js");
const { savedPage, savePage } = await import("../../static/reader/progress.js");

test("history puts the newest chapter first and moves a reopened one up", () => {
  clearHistory();
  recordHistory({ mangaId: "m", title: "M", chapterId: "c1", chapter: "Ch. 1" });
  recordHistory({ mangaId: "m", title: "M", chapterId: "c2", chapter: "Ch. 2" });
  recordHistory({ mangaId: "m", title: "M", chapterId: "c1", chapter: "Ch. 1" });
  assert.deepEqual(readHistory().map((h) => h.chapterId), ["c1", "c2"]);
});

test("history keeps the last 50 chapters", () => {
  clearHistory();
  for (let i = 0; i < 60; i++) recordHistory({ mangaId: "m", title: "M", chapterId: "c" + i, chapter: "Ch. " + i });
  const list = readHistory();
  assert.equal(list.length, 50);
  assert.equal(list[0].chapterId, "c59");
  assert.equal(list.at(-1).chapterId, "c10");
});

test("broken history storage reads as empty", () => {
  store.set("mh_history", "{not json");
  assert.deepEqual(readHistory(), []);
});

test("reader settings fall back to defaults for unknown values", () => {
  store.set("mh_reader", JSON.stringify({ mode: "double", fit: "sideways", direction: "rtl" }));
  const s = loadSettings();
  assert.equal(s.mode, "double");
  assert.equal(s.fit, "width", "an unknown fit is dropped");
  assert.equal(s.direction, "rtl");
  saveSettings({ ...s, mode: "strip" });
  assert.equal(loadSettings().mode, "strip");
});

test("the resume page is kept per chapter, and page 0 forgets it", () => {
  savePage("ch-a", 7);
  assert.equal(savedPage("ch-a"), 7);
  savePage("ch-a", 0);
  assert.equal(savedPage("ch-a"), 0);
  assert.equal(JSON.parse(store.get("mh_reader_pos"))["ch-a"], undefined);
});
