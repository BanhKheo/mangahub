import { test } from "node:test";
import assert from "node:assert/strict";
import { fakeStorage } from "./storage.mjs";

fakeStorage();
const { addNotice, readNotices, unreadCount, writeNotices } = await import("../../static/notify/store.js");
const { tokenExpiry } = await import("../../static/auth/expiry.js");

const release = (chapter) => ({ type: "release", manga_id: "op", manga_title: "One Piece", chapter, timestamp: 100 });

test("a release becomes an unread notice on top; the same chapter is kept once", () => {
  let items = addNotice([], release(1));
  items = addNotice(items, release(2));
  items = addNotice(items, release(1));
  assert.deepEqual(items.map((n) => n.chapter), [1, 2]);
  assert.equal(unreadCount(items), 2);
  assert.equal(items[0].at, 100000);
});

test("notices belong to one user", () => {
  writeNotices("alice", addNotice([], release(5)));
  assert.equal(readNotices("alice").length, 1);
  assert.equal(readNotices("bob").length, 0);
});

test("tokenExpiry reads exp from a JWT and gives 0 for anything else", () => {
  const payload = Buffer.from(JSON.stringify({ exp: 1700000000 })).toString("base64url");
  assert.equal(tokenExpiry("h." + payload + ".s"), 1700000000000);
  assert.equal(tokenExpiry("not a token"), 0);
});
