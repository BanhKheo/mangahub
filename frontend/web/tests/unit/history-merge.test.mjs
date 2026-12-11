import { test } from "node:test";
import assert from "node:assert/strict";
import { fakeStorage } from "./storage.mjs";

fakeStorage();
const { bindHistory, fromServer, mergeHistory, readHistory, clearHistory } = await import("../../static/history/history.js");

test("fromServer turns an API item into a local entry", () => {
  assert.deepEqual(fromServer({ manga_id: "m", manga_title: "M", chapter_id: "c", chapter: "Ch. 1", read_at: 10 }),
    { mangaId: "m", title: "M", chapterId: "c", chapter: "Ch. 1", at: 10000 });
});

test("mergeHistory keeps one entry per chapter, the newer visit, newest first", () => {
  const server = [{ chapterId: "a", at: 300 }, { chapterId: "b", at: 100 }];
  const local = [{ chapterId: "b", at: 400 }, { chapterId: "c", at: 200 }];
  assert.deepEqual(mergeHistory(server, local).map((h) => h.chapterId + h.at), ["b400", "a300", "c200"]);
});

test("a member's visit goes to the server too; a failed call keeps it locally", async () => {
  clearHistory();
  const sent = [];
  const h = bindHistory({ api: { record: async (e) => { sent.push(e.chapterId); throw new Error("offline"); } }, session: { token: "t" } });
  h.record({ mangaId: "m", title: "M", chapterId: "c1", chapter: "Ch. 1" });
  await new Promise((r) => setTimeout(r));
  assert.deepEqual(sent, ["c1"]);
  assert.equal(readHistory()[0].chapterId, "c1");
});

test("a guest's list is this device's, and an unreachable server falls back to it", async () => {
  clearHistory();
  const api = { list: async () => { throw new Error("down"); } };
  bindHistory({ api, session: { token: null } }).record({ mangaId: "m", title: "M", chapterId: "g", chapter: "Ch. 1" });
  assert.deepEqual(await bindHistory({ api, session: { token: null } }).list().then((r) => [r.synced, r.items.length]), [false, 1]);
  assert.deepEqual(await bindHistory({ api, session: { token: "t" } }).list().then((r) => [r.synced, r.items.length]), [false, 1]);
});
