import { test } from "node:test";
import assert from "node:assert/strict";
import { heading, parseBrowse } from "../../static/manga/filters.js";

test("parseBrowse reads several genres, a sort and a letter", () => {
  const f = parseBrowse({ genre: "Action, Romance,Action", sort: "updated", letter: "b", page: "2" });
  assert.deepEqual(f.genres, ["Action", "Romance"]);
  assert.equal(f.sort, "updated");
  assert.equal(f.letter, "B");
  assert.equal(f.page, 2);
});

test("parseBrowse drops unknown values and keeps at most five genres", () => {
  const f = parseBrowse({ genre: "a,b,c,d,e,f", sort: "rating", letter: "ab", page: "-3" });
  assert.equal(f.genres.length, 5);
  assert.equal(f.sort, "");
  assert.equal(f.letter, "");
  assert.equal(f.page, 1);
  assert.equal(parseBrowse({ letter: "#" }).letter, "#");
});

test("heading names the genres and the letter", () => {
  assert.equal(heading({ genres: ["Action", "Fantasy"], letter: "B" }), "Action + Fantasy manga starting with B");
  assert.equal(heading({ status: "ongoing", letter: "#" }), "Ongoing manga (0–9 and symbols)");
  assert.equal(heading({ q: "one", genres: ["Action"] }), "Results for “one”");
});
