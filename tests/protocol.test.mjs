import test from "node:test";
import assert from "node:assert/strict";
import { EntityManager } from "../web/src/protocol/EntityManager.js";
import { SyncedCharacter } from "../web/src/protocol/CharacterSynced.js";
import { SyncedProjectile } from "../web/src/protocol/ProjectileSynced.js";
import { buildInputCommand } from "../web/src/protocol/client.js";

test("intent carries no position, damage or target result", () => {
  const cmd = buildInputCommand(42, 2, 1, -1, 3, 6);
  assert.equal(JSON.stringify(cmd).includes("damage"), false);
  assert.equal(JSON.stringify(cmd).includes("posX"), false);
  assert.match(JSON.stringify(cmd), /42/);
});
test("late projectile state includes pose, direction and owner", () => {
  const e = new SyncedProjectile(11);
  e.applyState({
    entityId: 11,
    posX: 10,
    posY: 40,
    revision: 1,
    source: 8,
    vx: 1,
    vy: 0,
  });
  assert.deepEqual([e.posX, e.posY, e.source, e.vx, e.vy], [10, 40, 8, 1, 0]);
});
test("public player state does not imply ownership", () => {
  const e = new SyncedCharacter(12);
  e.applyState({
    entityId: 12,
    kind: 1,
    hp: 100,
    life: 1,
    revision: 1,
    posX: 0,
    posY: 0,
    self: false,
  });
  assert.equal(e.self, false);
  assert.equal(new EntityManager().getAll().size, 0);
});
