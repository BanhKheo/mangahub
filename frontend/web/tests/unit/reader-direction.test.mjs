import { test } from "node:test";
import assert from "node:assert/strict";
import { fakeStorage } from "./storage.mjs";

fakeStorage();
const { loadSettings, readingDirection } = await import("../../static/reader/settings.js");

test("auto reads Japanese right to left and the rest left to right", () => {
  assert.equal(readingDirection("auto", "ja"), "rtl");
  assert.equal(readingDirection("auto", "ko"), "ltr");
  assert.equal(readingDirection("auto", ""), "ltr");
});

test("a chosen direction wins over the title's language", () => {
  assert.equal(readingDirection("ltr", "ja"), "ltr");
  assert.equal(readingDirection("rtl", "en"), "rtl");
});

test("the direction setting defaults to auto", () => {
  assert.equal(loadSettings().direction, "auto");
});
