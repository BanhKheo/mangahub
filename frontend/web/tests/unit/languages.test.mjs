import { test } from "node:test";
import assert from "node:assert/strict";
import { languageName, otherLanguages } from "../../static/manga/languages.js";

test("languageName names MangaDex codes, including its own ones", () => {
  assert.equal(languageName("vi"), "Vietnamese");
  assert.equal(languageName("pt-br"), "Brazilian Portuguese");
  assert.equal(languageName("es-la"), "Latin American Spanish");
  assert.equal(languageName("??"), "??");
});

test("otherLanguages splits what MangaDex has into offered and elsewhere", () => {
  assert.deepEqual(otherLanguages(["vi", "es", "fr"], ["en", "vi"], "en"), { offered: ["vi"], elsewhere: ["es", "fr"] });
  assert.deepEqual(otherLanguages(["en"], ["en", "vi"], "en"), { offered: [], elsewhere: [] });
  assert.deepEqual(otherLanguages(null, ["en", "vi"], "en"), { offered: [], elsewhere: [] });
});
