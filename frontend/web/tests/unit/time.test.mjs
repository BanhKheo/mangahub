import { test } from "node:test";
import assert from "node:assert/strict";
import { ago } from "../../static/ui/time.js";

test("ago reads a past time in words", () => {
  const now = Date.now();
  assert.equal(ago(now), "just now");
  assert.equal(ago(now - 2 * 3600 * 1000), "2 hours ago");
  assert.equal(ago(now - 26 * 3600 * 1000), "yesterday");
  assert.equal(ago(now - 3 * 86400 * 1000), "3 days ago");
});
