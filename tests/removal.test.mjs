import test from "node:test";
import assert from "node:assert/strict";
import { EntityManager } from "../web/src/protocol/EntityManager.js";

test("a late delta cannot recreate an outlaw that left interest", () => {
  const manager = new EntityManager();
  const visible = new Set();
  manager.onSpawn((e) => visible.add(e.entityId));
  manager.onRemove((id) => visible.delete(id));
  const outlaw = {
    entityId: 18,
    hp: 100,
    life: 1,
    posX: 11,
    posY: 100,
    revision: 1,
  };
  const remove = { entityRemoved: { entityId: 18, revision: 3 } };
  manager.applyUpdate({ outlawState: outlaw });
  manager.applyUpdate(remove);
  manager.applyUpdate({
    outlawDelta: { entityId: 18, posX: 12, revision: 2 },
  });
  assert.equal(manager.getOutlaw(18), undefined);
  assert.equal(visible.size, 0);
  manager.applyUpdate({ outlawState: { ...outlaw, posX: 23, revision: 4 } });
  assert.equal(manager.getOutlaw(18).posX, 23);
  manager.applyUpdate(remove);
  assert.ok(visible.has(18));
  manager.clear();
  assert.equal(visible.size, 0);
});

test("a late update for an unseen deputy leaves no entity behind", () => {
  const manager = new EntityManager();
  manager.applyUpdate({ entityRemoved: { entityId: 12, revision: 2 } });
  manager.applyUpdate({
    deputyDelta: { entityId: 12, posY: 14, revision: 1 },
  });
  assert.equal(manager.getAll().size, 0);
});
