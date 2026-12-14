import test from "node:test";
import assert from "node:assert/strict";
import { EntityManager } from "../web/src/protocol/EntityManager.js";
import { EventManager } from "../web/src/protocol/EventManager.js";
import {
  ShotLaunchedEvent,
  ShotStoppedEvent,
} from "../web/src/protocol/events_pb.js";
import { buildInputCommand } from "../web/src/protocol/client.js";

test("intent carries no position, damage or target result", () => {
  const cmd = buildInputCommand(42, 2, 1, -1, 3, 6);
  assert.equal(JSON.stringify(cmd).includes("damage"), false);
  assert.equal(JSON.stringify(cmd).includes("posX"), false);
  assert.match(JSON.stringify(cmd), /42/);
});
test("launch and stop events carry the same shot ID without creating entities", () => {
  const manager = new EntityManager();
  const events = new EventManager(manager);
  const received = [];
  events.onShotLaunched((e) => received.push({ ...e }));
  events.onShotStopped((e) => received.push({ ...e }));
  const launch = {
    shotId: 11,
    x: 10,
    y: 40,
    vx: 192,
    vy: 0,
    maxDuration: 0.75,
  };
  const stop = { shotId: 11, x: 58, y: 40 };
  events.applyUpdate({
    shotLaunched: ShotLaunchedEvent.decode(ShotLaunchedEvent.encode(launch)),
  });
  assert.equal(manager.getAll().size, 0);
  events.applyUpdate({
    shotStopped: ShotStoppedEvent.decode(ShotStoppedEvent.encode(stop)),
  });
  assert.deepEqual(received, [launch, stop]);
  assert.equal(manager.getAll().size, 0);
});
test("roles have distinct types and only players have ownership state", () => {
  const manager = new EntityManager();
  const state = { hp: 100, life: 1, revision: 1, posX: 0, posY: 0 };
  manager.applyUpdate({ playerState: { ...state, entityId: 12, self: false } });
  manager.applyUpdate({ outlawState: { ...state, entityId: 13 } });
  manager.applyUpdate({ deputyState: { ...state, entityId: 14 } });
  assert.equal(manager.getPlayer(12).self, false);
  assert.equal("self" in manager.getOutlaw(13), false);
  assert.equal("self" in manager.getDeputy(14), false);
  assert.equal(manager.getPlayer(13), undefined);
  assert.equal(manager.getOutlaw(14), undefined);
  assert.equal(manager.getDeputy(12), undefined);
});
