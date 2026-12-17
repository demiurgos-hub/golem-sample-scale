import { expect, test, type Page } from "@playwright/test";
import type { Client } from "../web/src/protocol/client";
import type { SyncedPlayer } from "../web/src/protocol/PlayerSynced";
declare global {
  interface Window {
    probe: {
      client: Client;
      local: () => SyncedPlayer;
      scene: Phaser.Scene;
    };
    shotLog: {
      launches: number[];
      stops: number[];
      hp: number[];
      damage: number[];
    };
  }
}
const url = (port: number) => "http://127.0.0.1:" + port + "/?probe";
async function join(page: Page, port: number) {
  await page.goto(url(port));
  await page.waitForFunction(() => window.probe?.local());
  expect(await page.evaluate(() => window.probe.client.connectedTransport)).toBe(
    "websocket",
  );
  return page.evaluate(() => window.probe.local().entityId);
}
function x(page: Page) {
  return page.evaluate(() => window.probe.local().posX / 16);
}
function members(page: Page) {
  return page.evaluate(() =>
    Array.from(window.probe.client.entities.getAll().keys()).sort(),
  );
}
test("camera pans in display pixels between batched position updates", async ({
  browser,
}) => {
  const page = await browser.newPage({
    viewport: { width: 1280, height: 720 },
    deviceScaleFactor: 1.5,
  });
  const id = await join(page, 8126);
  const canvas = page.locator("canvas");
  await expect(canvas).toHaveAttribute("width", "1920");
  const steps = await page.evaluate((id) => {
    const { scene } = window.probe;
    const cam = scene.cameras.main;
    const rider = scene.children.getByName(
      "actor-" + id,
    ) as Phaser.GameObjects.Container & { targetX: number };
    const dt = 1000 / 60;
    const start = rider.x;
    const offsets = [];
    // Two ticks arrive together every other frame, followed by a stop.
    for (let frame = 0; frame < 7; frame++) {
      if (frame < 6 && frame % 2 === 0) rider.targetX += (2 * 100) / 60;
      scene.update(scene.time.now + frame * dt, dt);
      offsets.push(Math.round((cam.midPoint.x - start) * cam.zoomX));
    }
    return offsets;
  }, id);
  expect(steps).toEqual([5, 10, 15, 20, 25, 30, 30]);

  await page.setViewportSize({ width: 960, height: 540 });
  await expect(canvas).toHaveAttribute("width", "1440");
  await expect(canvas).toHaveAttribute("height", "810");
  await expect
    .poll(() =>
      page.evaluate(() => {
        const { worldView } = window.probe.scene.cameras.main;
        return [worldView.width, worldView.height];
      }),
    )
    .toEqual([640, 360]);
  await page.evaluate(() => window.probe.scene.golem.disconnect());
  await page.close();
});

test("zoom steps keep the terrain in view across resizes", async ({ page }) => {
  await join(page, 8126);
  const checkView = async (percent: number) => {
    await expect(page.locator("#zoom")).toHaveText(percent + "%");
    await expect
      .poll(() =>
        page.evaluate(() => {
          const { scene } = window.probe;
          const view = scene.cameras.main.worldView;
          for (const x of [view.left, view.right - 1])
            for (const y of [view.top, view.bottom - 1])
              if (
                !scene.textures.exists(
                  `land-${Math.floor(x / 320)}-${Math.floor(y / 320)}`,
                )
              )
                return null;
          return [Math.round(view.width), Math.round(view.height)];
        }),
      )
      .toEqual([Math.round(64000 / percent), Math.round(36000 / percent)]);
  };
  await checkView(100);
  await page.keyboard.press("-");
  await checkView(75);
  await page.mouse.move(640, 360);
  await page.mouse.wheel(0, 100);
  await checkView(50);
  await page.keyboard.press("-");
  await checkView(50);
  await page.setViewportSize({ width: 960, height: 540 });
  await expect(page.locator("canvas")).toHaveAttribute("width", "960");
  await checkView(50);
  await page.keyboard.press("Shift+Equal");
  await checkView(75);
  await page.keyboard.press("0");
  await checkView(100);
  await page.evaluate(() => window.probe.scene.golem.disconnect());
});

test("real manager hysteresis, current re-entry state and disconnect", async ({
  browser,
}) => {
  const a = await browser.newPage(),
    b = await browser.newPage();
  const id = await join(a, 8126),
    other = await join(b, 8126);
  expect(id).not.toBe(other);
  await expect.poll(() => members(a)).toContain(other);
  const ids = await members(a);
  for (let i = 0; i < 2; i++) await a.keyboard.press("-");
  await expect(a.locator("#zoom")).toHaveText("50%");
  await a.keyboard.press("i");
  await expect(a.locator("#data")).toContainText("#" + id);
  await expect(a.locator("#data div")).toContainText([
    /Players\s*2/,
    /Outlaws\s*0/,
    /Deputies\s*0/,
    /Active trails\s*0/,
    /Tick rate\s*\d+\.\d Hz/,
    /Tick p50\s*\d+\.\d{2} ms/,
    /Tick p99\s*\d+\.\d{2} ms/,
  ]);
  expect(await members(a)).toEqual(ids);
  await a.keyboard.press("h");
  await expect(a.locator("header")).toBeHidden();
  expect(await members(a)).toEqual(ids);
  await a.keyboard.press("h");
  const origin = await x(a);
  const travel = async (key: string, bound: number) => {
    await b.keyboard.down(key);
    await b.waitForFunction(
      ([origin, bound, direction]) =>
        (window.probe.local().posX / 16 - origin - bound) * direction >= 0,
      [origin, bound, key === "d" ? 1 : -1],
    );
    await b.keyboard.up(key);
    await b.waitForTimeout(200);
  };
  await travel("d", 25);
  expect(await members(a)).toContain(other);
  await travel("d", 29);
  await expect.poll(() => members(a)).not.toContain(other);
  await travel("a", 26);
  expect(await members(a)).not.toContain(other);
  await travel("a", 23);
  await expect.poll(() => members(a)).toContain(other);
  const position = await x(b);
  await expect
    .poll(() =>
      a.evaluate((n) => window.probe.client.entities.getPlayer(n)?.posX, other),
    )
    .toBeCloseTo(position * 16, 1);
  await b.evaluate(() => window.probe.scene.golem.disconnect());
  await expect.poll(() => members(a)).toEqual([id]);
  await expect
    .poll(() =>
      a.evaluate(
        (n) => !!window.probe.scene.children.getByName("actor-" + n),
        other,
      ),
    )
    .toBe(false);
  await a.close();
  await b.close();
});

test("local trails move, stop independently, expire and clear on disconnect", async ({
  page,
}) => {
  await join(page, 8126);
  const before = await members(page);
  const positions = await page.evaluate(() => {
    const { client, scene } = window.probe;
    const launch = { x: 16, y: 32, vx: 192, vy: 0, maxDuration: 0.8 };
    const trail = (id: number) =>
      scene.children.getByName(
        "shot-" + id,
      ) as Phaser.GameObjects.Container | null;
    const stop = (shotId: number) =>
      client.events.applyUpdate({ shotStopped: { shotId, x: 80, y: 32 } });
    stop(40);
    for (const shotId of [41, 42]) {
      client.events.applyUpdate({ shotLaunched: { shotId, ...launch } });
    }
    scene.update(scene.time.now + 250, 250);
    const moved = trail(41)?.x;
    stop(42);
    return [!!trail(40), moved, trail(42)?.x, trail(41)?.x];
  });
  // The client renders 20 pixels per 16 world units.
  expect(positions).toEqual([
    false,
    expect.closeTo(80),
    100,
    expect.closeTo(80),
  ]);
  const visible = (id: number) =>
    page.evaluate(
      (n) => !!window.probe.scene.children.getByName("shot-" + n),
      id,
    );
  await expect.poll(() => visible(42)).toBe(false);
  await expect.poll(() => visible(41)).toBe(false);
  expect(await members(page)).toEqual(before);
  await page.evaluate(() => {
    const { client, scene } = window.probe;
    client.events.applyUpdate({
      shotLaunched: {
        shotId: 43,
        x: 16,
        y: 32,
        vx: 192,
        vy: 0,
        maxDuration: 30,
      },
    });
    scene.golem.disconnect();
  });
  await expect.poll(() => visible(43)).toBe(false);
});

test("late join skips an active shot and both clients see the next launch", async ({
  browser,
}) => {
  const a = await browser.newPage(),
    b = await browser.newPage({ viewport: { width: 1920, height: 1080 } });
  const errors: string[] = [];
  for (const page of [a, b])
    page.on("pageerror", (err) => errors.push(err.message));
  // Hold only the second tab's HTTP bootstrap until a shot exists.
  let resume!: () => void;
  const gate = new Promise<void>((resolve) => (resume = resolve));
  await b.route("**/api/realtime-config", async (route) => {
    await gate;
    await route.continue();
  });
  await b.goto(url(8125));
  await b.waitForFunction(() => window.probe);
  const watch = async (page: Page) =>
    page.evaluate(() => {
      const log: Window["shotLog"] = {
        launches: [],
        stops: [],
        hp: [],
        damage: [],
      };
      window.shotLog = log;
      const { entities, events } = window.probe.client;
      events.onShotLaunched((e) => log.launches.push(e.shotId));
      events.onShotStopped((e) => log.stops.push(e.shotId));
      events.onImpact((e) => {
        if (e.amount === -25) log.damage.push(e.victim);
      });
      entities.onUpdate((e) => {
        if (e.hp < 100 && entities.getOutlaw(e.entityId))
          log.hp.push(e.entityId);
      });
    });
  await watch(b);
  const me = await join(a, 8125);
  await watch(a);
  await a.keyboard.down("f");
  await a.waitForFunction(() => window.shotLog.launches.length > 0);
  resume();
  await b.waitForFunction(() => window.probe.local());
  const first = await a.evaluate(() => window.shotLog.launches[0]);
  await expect.poll(() => members(b)).toContain(me);
  await b.waitForFunction(() => window.shotLog.launches.length > 0);
  const shared = await b.evaluate(() => window.shotLog.launches[0]);
  expect(shared).not.toBe(first);
  await b.waitForFunction(() => window.shotLog.stops.length > 0);
  const stopped = await b.evaluate(() => window.shotLog.stops[0]);
  for (const page of [a, b]) {
    await page.waitForFunction((shotId) => {
      const { damage, hp, stops } = window.shotLog;
      return stops.includes(shotId) && damage.some((id) => hp.includes(id));
    }, stopped);
    const log = await page.evaluate(() => window.shotLog);
    expect(log.launches).toContain(shared);
    expect(log.launches.filter((id) => id === stopped)).toHaveLength(1);
    expect(log.stops.filter((id) => id === stopped)).toHaveLength(1);
    await expect
      .poll(() =>
        page.evaluate(
          (id) => !!window.probe.scene.children.getByName("shot-" + id),
          stopped,
        ),
      )
      .toBe(false);
  }
  const late = await b.evaluate(() => window.shotLog);
  expect(late.launches).not.toContain(first);
  expect(late.stops).not.toContain(first);
  await a.keyboard.up("f");
  const start = await x(a);
  await a.keyboard.down("d");
  await expect
    .poll(() =>
      b.evaluate((n) => window.probe.client.entities.getPlayer(n)?.posX, me),
    )
    .toBeGreaterThan((start + 1) * 16);
  await a.keyboard.up("d");
  expect(errors).toEqual([]);
  await a.close();
  await b.close();
});
