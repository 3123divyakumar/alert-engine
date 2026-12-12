import test from "node:test";
import assert from "node:assert/strict";
import { condition, describe, errorTarget, example, sentence, starters, timing } from "./rules.js";
import { mergeAlerts } from "./alerts.js";

test("editable sentences round-trip nested conditions and all starting points", () => {
  for (const key of Object.keys(starters)) {
    const rule = example(key, 100);
    assert.deepEqual(condition(sentence(rule)), rule);
  }
  const tree = { all: [example("level", 100), { any: [example("pe"), example("news")] }] };
  const draft = sentence(tree);
  assert.equal(describe(draft), "price crosses above 101 and (P/E below 20 or news arrives)");
  assert.deepEqual(condition(draft), tree);
  draft.parts[1].parts[1] = example("rsi");
  assert.equal(timing(draft), "mixed");
  assert.deepEqual(tree.all[1].any[1], example("news"));
});

test("server errors select exact fields or the nearest available parent", () => {
  const path = "condition.all[1].left.indicator";
  const paths = new Set([path, path + ".time_period", "symbols"]);
  assert.equal(errorTarget(path + ".time_period: too small", paths).path, path + ".time_period");
  assert.equal(errorTarget(path + ": time_period must be positive", paths).path, path + ".time_period");
  assert.equal(errorTarget(path + ".other: unknown", paths).path, path);
  assert.equal(errorTarget("symbols[2]: required", paths).path, "symbols");
});

test("inclusive cursor preserves distinct alerts with the same timestamp, newest first", () => {
  const known = new Map();
  const [a,b,c] = ["a","b","c"].map(alert_id => ({ alert_id, detected_at: "2026-12-12T00:00:00Z" }));
  assert.deepEqual(mergeAlerts(known, [a]), [a]);
  assert.deepEqual(mergeAlerts(known, [a,b,b,c]), [c,b]);
  assert.deepEqual(mergeAlerts(known, [b,c]), []);
});
