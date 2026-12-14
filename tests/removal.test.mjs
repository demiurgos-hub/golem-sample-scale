import test from "node:test";
import assert from "node:assert/strict";
import { EntityManager } from "../web/src/protocol/EntityManager.js";

test("a late delta cannot recreate a shot that left interest", () => {
  const manager = new EntityManager();
  const visible = new Set();
  manager.onSpawn((e) => visible.add(e.entityId));
  manager.onRemove((id) => visible.delete(id));
  const shot = {
    entityId: 18,
    source: 4,
    posX: 11,
    posY: 100,
    vx: 1,
    vy: 0,
    revision: 1,
  };
  const remove = { entityRemoved: { entityId: 18, revision: 3 } };
  manager.applyUpdate({ projectileState: shot });
  manager.applyUpdate(remove);
  manager.applyUpdate({
    projectileDelta: { entityId: 18, posX: 12, revision: 2 },
  });
  assert.equal(manager.getProjectile(18), undefined);
  assert.equal(visible.size, 0);
  manager.applyUpdate({ projectileState: { ...shot, posX: 23, revision: 4 } });
  assert.equal(manager.getProjectile(18).posX, 23);
  manager.applyUpdate(remove);
  assert.ok(visible.has(18));
  manager.clear();
  assert.equal(visible.size, 0);
});

test("an impact before a view exists leaves no entity behind", () => {
  const manager = new EntityManager();
  manager.applyUpdate({ entityRemoved: { entityId: 12, revision: 2 } });
  manager.applyUpdate({
    projectileDelta: { entityId: 12, posY: 14, revision: 1 },
  });
  assert.equal(manager.getAll().size, 0);
});
