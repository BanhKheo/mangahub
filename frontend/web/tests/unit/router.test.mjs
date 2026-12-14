import { test } from "node:test";
import assert from "node:assert/strict";
import { match, paths, route } from "../../static/routing/router.js";

const home = () => "home";
const manga = () => "manga";
const read = () => "read";
const chat = () => "chat";
route("/", home);
route("/manga/:id", manga);
route("/read/:id/:chapter", read);
route("/chat/:room?", chat);

test("matches fixed and parameter routes", () => {
  assert.equal(match("/").handler, home);
  assert.deepEqual(match("/manga/one-piece").params, { id: "one-piece" });
  assert.deepEqual(match("/read/berserk/abc-123").params, { id: "berserk", chapter: "abc-123" });
});

test("an optional parameter may be left out", () => {
  assert.deepEqual(match("/chat").params, {});
  assert.deepEqual(match("/chat/general").params, { room: "general" });
});

test("a trailing slash still matches, extra parts do not", () => {
  assert.equal(match("/manga/x/").handler, manga);
  assert.equal(match("/manga/x/y"), null);
  assert.equal(match("/nowhere"), null);
});

test("parameters are decoded, a bad escape is no match", () => {
  assert.deepEqual(match("/manga/a%20b").params, { id: "a b" });
  assert.equal(match("/manga/%E0%A4%A"), null);
});

test("paths build URLs that match their routes", () => {
  assert.equal(paths.manga("a b"), "/manga/a%20b");
  assert.equal(paths.manga("x", { start: true }), "/manga/x?start=1");
  assert.equal(paths.read("m", "c"), "/read/m/c");
  assert.equal(paths.chat(), "/chat");
  assert.equal(paths.chat("general"), "/chat/general");
});

test("paths.browse drops empty filters and page 1 only", () => {
  assert.equal(paths.browse({ q: "", genre: "Action", page: 1 }), "/browse?genre=Action");
  assert.equal(paths.browse({ status: "ongoing", page: 2 }), "/browse?status=ongoing&page=2");
  assert.equal(paths.browse({ page: 10 }), "/browse?page=10");
  assert.equal(paths.browse(), "/browse");
});

test("paths.library leaves out the defaults", () => {
  assert.equal(paths.library({ tab: "reading", sort: "updated", view: "grid" }), "/library?tab=reading");
  assert.equal(paths.library({ sort: "title", view: "list" }), "/library?sort=title&view=list");
  assert.equal(paths.library(), "/library");
});
