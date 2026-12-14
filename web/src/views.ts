import Phaser from "phaser";
import { defineEntityViews } from "./phaser/GolemPhaser";
import { SyncedCharacter } from "./protocol/CharacterSynced";
import { SyncedProjectile } from "./protocol/ProjectileSynced";
import { scale, T } from "./art";

const walkSpeed = 5 * T; // pixels per second, matching game.Speed

// Small directional paper dolls, drawn once per frame into a shared atlas.
export function sprites(s: Phaser.Scene) {
  const tex = s.textures.createCanvas("riders", 24 * 12, 32 * 4)!;
  const c = tex.context,
    ink = "#2e202e";
  for (let k = 0; k < 4; k++)
    for (let d = 0; d < 4; d++)
      for (let step = 0; step < 3; step++) {
        const x = (d * 3 + step) * 24,
          y = k * 32;
        const [hat, rim, coat, scarf] = [
          ["#ed9738", "#ffdb77", "#147f86", "#40fbd3"],
          ["#ae572f", "#fbb456", "#296281", "#fe7554"],
          ["#45313a", "#825045", "#743343", "#291f32"],
          ["#bf7440", "#ffd681", "#284269", "#58ace3"],
        ][k];
        const back = d === 2,
          face = d === 1 ? 2 : d === 3 ? -2 : 0;
        const r = (i: number, j: number, w: number, h: number, col: string) => {
          c.fillStyle = col;
          c.fillRect(x + 12 + i, y + j + (step && j < 23 ? 1 : 0), w, h);
        };
        for (const a of [-1, 1]) {
          const foot = step === 1 ? a : step === 2 ? -a : 0;
          r(a === 1 ? 0 : -5, 22 + foot, 5, 6, ink);
          r(a === 1 ? 1 : -4, 23 + foot, 3, 2, "#674038");
          r(a === 1 ? 2 : -5, 26 + foot, 3, 1, "#be6c3e");
          r(a === 1 ? 4 : -7, 15 - foot, 4, 7, ink);
          r(a === 1 ? 5 : -6, 16 - foot, 2, 4, coat);
          r(a === 1 ? 5 : -6, 20 - foot, 2, 2, "#f39957");
        }
        r(-5, 12, 10, 12, ink);
        r(-4, 15, 8, 7, coat);
        r(-4, 21, 8, 2, "#593039");
        r(-1, 21, 2, 1, "#ffc347");
        r(-3, 17, 1, 3, "#ffffff50");
        r(-6, 8, 12, 8, ink);
        if (!back) {
          r(-4 + face, 9, 8, 6, "#e48a4a");
          r(-3 + face, 11, 6, 3, "#ffc075");
          for (const a of [-2, 2]) r(a + face, 11, 1, 2, ink);
        }
        r(-5, 14, 10, 3, scarf);
        r(-2, 17, 4, 1, scarf);
        r(-1, 18, 2, 1, scarf);
        if (k === 2 && !back) {
          r(-5 + face, 13, 10, 3, ink);
          r(-2 + face, 14, 5, 1, "#543447");
        }
        if (k === 0 || k === 1) {
          r(-9, 15, 5, 2, ink);
          r(-10, 14, 6, 2, scarf);
          r(-11, 13, 3, 2, scarf);
        }
        r(-6, 3, 12, 6, ink);
        r(-5, 2, 10, 6, ink);
        r(-5, 4, 10, 3, hat);
        r(-4, 3, 8, 2, rim);
        r(-2, 4, 5, 1, hat);
        r(-5, 6, 10, 2, k === 0 ? "#00676c" : ink);
        r(-10, 7, 20, 3, ink);
        r(-8, 9, 16, 2, ink);
        r(-9, 7, 18, 2, rim);
        r(-7, 8, 14, 2, hat);
        r(-10, 6, 2, 2, ink);
        r(8, 6, 2, 2, ink);
        if (k === 3) {
          for (const [j, row] of ["..#..", "#####", ".###.", ".#.#."].entries())
            for (let i = 0; i < 5; i++)
              if (row[i] === "#") r(i, 16 + j, 1, 1, "#ffec50");
        }
        tex.add(k * 12 + d * 3 + step, 0, x, y, 24, 32);
      }
  tex.refresh();
}

class Rider extends Phaser.GameObjects.Container {
  sprite = new Phaser.GameObjects.Sprite(this.scene, 0, -12, "riders", 0);
  base = new Phaser.GameObjects.Rectangle(this.scene, 0, -30, 20, 4, 0x342634);
  hp = new Phaser.GameObjects.Rectangle(
    this.scene,
    -9,
    -30,
    18,
    2,
    0xf57558,
  ).setOrigin(0, 0.5);
  walkingUntil = 0;
  face = 0;
  life = 0;
  targetX = 0;
  targetY = 0;
  constructor(
    scene: Phaser.Scene,
    public entity: SyncedCharacter,
  ) {
    super(scene);
    this.name = "actor-" + entity.entityId;
    this.add(
      new Phaser.GameObjects.Ellipse(scene, 1, 0, 18, 6, 0x652732, 0.43),
    );
    if (entity.self) {
      this.add(
        new Phaser.GameObjects.Ellipse(scene, 0, 0, 22, 8).setStrokeStyle(
          1.5,
          0xfff6bf,
        ),
      );
      this.add(
        new Phaser.GameObjects.Triangle(
          scene,
          0,
          -37,
          0,
          0,
          8,
          0,
          4,
          5,
          0xfff1d0,
        ),
      );
    }
    this.add([this.sprite, this.base, this.hp]);
    this.pose();
  }
  pose() {
    const e = this.entity,
      x = e.posX * scale,
      y = e.posY * scale;
    if (this.life !== e.life || Math.hypot(x - this.x, y - this.y) > 60) {
      this.x = this.targetX = x;
      this.y = this.targetY = y;
      this.life = e.life;
    }
    const dx = x - this.targetX,
      dy = y - this.targetY;
    if (dx || dy) {
      this.face =
        Math.abs(dx) > Math.abs(dy) ? (dx > 0 ? 1 : 3) : dy > 0 ? 0 : 2;
      this.walkingUntil = this.scene.time.now + 135;
    }
    this.targetX = x;
    this.targetY = y;
    this.hp
      .setFillStyle(
        e.self
          ? 0x39ffaa
          : e.kind === 2
            ? 0xf57558
            : e.kind === 3
              ? 0xffce41
              : 0x39ccaa,
      )
      .setScale(e.hp / 100, 1);
    this.base.visible = this.hp.visible = e.self || e.hp < 100;
    this.visible = e.hp > 0;
  }
  animate(time: number, dt: number) {
    const dx = this.targetX - this.x,
      dy = this.targetY - this.y;
    let a = 1 - Math.exp(-dt / 48);
    if (this.entity.self && (dx || dy)) {
      // Play out batched positions at walking speed. Keep exponential catch-up
      // for larger gaps and never advance beyond the last server position.
      const step = (walkSpeed * dt) / 1000;
      a = Math.min(1, Math.max(a, step / Math.hypot(dx, dy)));
    }
    this.x += dx * a;
    this.y += dy * a;
    this.setDepth(this.y + (this.entity.self ? 3 : 0));
    this.sprite.setFrame(
      (this.entity.self ? 0 : this.entity.kind) * 12 +
        this.face * 3 +
        (time < this.walkingUntil ? 1 + (Math.floor(time / 115) % 2) : 0),
    );
  }
}
class Trail extends Phaser.GameObjects.Container {
  constructor(
    scene: Phaser.Scene,
    public entity: SyncedProjectile,
  ) {
    super(scene, entity.posX * scale, entity.posY * scale);
    this.setDepth(30000).setRotation(Math.atan2(entity.vy, entity.vx));
    this.name = "shot-" + entity.entityId;
    for (let i = 1; i <= 3; i++)
      this.add(
        new Phaser.GameObjects.Rectangle(
          scene,
          -i * 3,
          0,
          4,
          2,
          0xffdd66,
          1 - i * 0.25,
        ),
      );
    this.add(new Phaser.GameObjects.Rectangle(scene, 0, 0, 6, 4, 0x913431));
    this.add(new Phaser.GameObjects.Rectangle(scene, 0, 0, 5, 2, 0xfff6b2));
  }
  pose() {
    this.setPosition(this.entity.posX * scale, this.entity.posY * scale);
  }
}
export const views = () =>
  defineEntityViews((v) => ({
    Character: v.Character.prefab({
      create: (scene, e) => new Rider(scene, e),
      sync: (r) => r.pose(),
    }),
    Projectile: v.Projectile.prefab({
      create: (scene, e) => new Trail(scene, e),
      sync: (r) => r.pose(),
    }),
  }));
export function animate(scene: Phaser.Scene, time: number, dt: number) {
  let me: Rider | undefined;
  for (const obj of scene.children.list)
    if (obj instanceof Rider) {
      obj.animate(time, dt);
      if (obj.entity.self) me = obj;
    }
  return me;
}
export function impact(scene: Phaser.Scene, id: number, amount: number) {
  const view = scene.children.getByName("actor-" + id);
  if (!(view instanceof Rider)) return;
  if (amount < 0) {
    const mark = scene.add
      .rectangle(view.x, view.y - 11, 13, 2, 0xffefb5)
      .setRotation(-0.7)
      .setDepth(34000);
    scene.tweens.add({
      targets: mark,
      alpha: 0,
      scaleX: 1.55,
      duration: 135,
      onComplete: () => mark.destroy(),
    });
  }
  view.sprite.setAlpha(0.45);
  scene.tweens.add({ targets: view.sprite, alpha: 1, duration: 160 });
  const label = scene.add
    .text(view.x, view.y - 27, (amount > 0 ? "+" : "") + amount, {
      font: "bold 10px monospace",
      color: amount > 0 ? "#56ffb7" : "#fff1d0",
      stroke: "#461e31",
      strokeThickness: 3,
    })
    .setOrigin(0.5)
    .setDepth(35000);
  scene.tweens.add({
    targets: label,
    y: label.y - 13,
    alpha: 0,
    duration: 630,
    onComplete: () => label.destroy(),
  });
}
