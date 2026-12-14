import assert from "node:assert/strict";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { realpathSync } from "node:fs";
import test from "node:test";
import { runFiles } from "./run-files.mjs";

test("benchmark output defaults to runs and accepts a local override", () => {
  const file = runFiles("full", "");
  assert.equal(file(".jsonl"), resolve("runs/full.jsonl"));
  assert.equal(file("-summary.json"), resolve("runs/full-summary.json"));
  const local = runFiles("full", ".");
  assert.equal(local("-browser.jsonl"), resolve("full-browser.jsonl"));
});

test("run names cannot redirect files out of the selected directory", () => {
  const dir = realpathSync(tmpdir());
  for (const name of ["../docs/run", "..\\docs\\run", "/full"]) {
    assert.throws(() => runFiles(name, dir), /Invalid run name/);
  }
  const file = runFiles("full-1", dir);
  assert.equal(file("-summary.json"), join(dir, "full-1-summary.json"));
  assert.equal(file("-bots.jsonl"), join(dir, "full-1-bots.jsonl"));
});
