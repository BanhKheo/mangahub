import { test } from "node:test";
import assert from "node:assert/strict";
import { progressTarget } from "../../static/reader/progress-rule.js";

test("a finished chapter saves its whole number", () => {
  assert.equal(progressTarget(null, { chapter: "12" }), 12);
  assert.equal(progressTarget(null, { chapter: "12.5" }), 12);
});

test("progress never moves backwards", () => {
  assert.equal(progressTarget({ current_chapter: 12 }, { chapter: "12" }), 0);
  assert.equal(progressTarget({ current_chapter: 12 }, { chapter: "7" }), 0);
  assert.equal(progressTarget({ current_chapter: 12 }, { chapter: "13" }), 13);
});

test("the catalogue's chapter count caps the number", () => {
  assert.equal(progressTarget(null, { chapter: "85" }, 84), 84);
  assert.equal(progressTarget({ current_chapter: 84 }, { chapter: "86" }, 84), 0);
  assert.equal(progressTarget(null, { chapter: "85" }, 0), 85, "an unknown count does not cap");
});

test("oneshots and chapter 0 save nothing", () => {
  assert.equal(progressTarget(null, { chapter: "" }), 0);
  assert.equal(progressTarget(null, { chapter: null }), 0);
  assert.equal(progressTarget(null, { chapter: "0" }), 0);
});
