// Original 20 px tiles. All coordinates in this module are integer pixels.
export const T = 20,
  scale = T / 16;
const ink = "#392533",
  shadow = "#9c493752";
type C = CanvasRenderingContext2D;
function box(c: C, x: number, y: number, w: number, h: number, color: string) {
  c.fillStyle = color;
  c.fillRect(x, y, w, h);
}
function ellipse(
  c: C,
  x: number,
  y: number,
  w: number,
  h: number,
  col: string,
) {
  for (let j = -h; j <= h; j++) {
    const dx = Math.round(w * Math.sqrt(1 - (j / (h + 0.35)) ** 2));
    box(c, x - dx, y + j, 2 * dx + 1, 1, col);
  }
}
function noise(x: number, y: number) {
  let h = Math.imul(x, 374761393) + Math.imul(y, 668265263);
  h = Math.imul(h ^ (h >>> 13), 1274126177);
  return (h ^ (h >>> 16)) >>> 0;
}
function plant(c: C, x: number, y: number, n: number) {
  ellipse(c, x + 2, y, 6, 1, shadow);
  for (let i = 0; i < 7; i++) {
    const h = 2 + ((n >> i) & 3),
      a = x + i - 3;
    box(c, a, y - h, 1, h, "#b1693f");
    box(
      c,
      a + Math.sign(i - 3),
      y - h - 1,
      1,
      h - 1,
      i % 2 ? "#e59243" : "#ffe393",
    );
  }
}
function cactus(c: C, x: number, y: number, n: number) {
  const height = 21 + (n % 9);
  ellipse(c, x + 3, y + 1, 10, 3, shadow);
  const limb = (x: number, y: number, h: number, w: number) => {
    box(c, x - w, y - h, 2 * w + 1, h, "#334331");
    box(c, x - w + 1, y - h - 1, 2 * w - 1, h + 1, "#334331");
    box(c, x - w + 1, y - h, 2 * w - 1, h - 1, "#278164");
    box(c, x - w + 1, y - h + 1, 1, h - 2, "#b5cc64");
    box(c, x, y - h + 1, 1, h - 3, "#60aa5d");
    for (let j = 4; j < h; j += 5) box(c, x + 1, y - j, 1, 2, "#1b6354");
  };
  box(c, x - 8, y - 11, 17, 5, "#334331");
  box(c, x - 8, y - 10, 16, 3, "#599959");
  limb(x - 7, y - 8, 6 + (n % 5), 2);
  limb(x + 7, y - 8, 9 + (n % 7), 2);
  limb(x, y, height, 3);
  if (n % 3) {
    box(c, x - 1, y - height - 3, 4, 3, "#a93e37");
    box(c, x, y - height - 4, 2, 3, "#ff8154");
  }
  box(c, x - 2, y - 2, 3, 1, "#d59b50");
}
function barrel(c: C, x: number, y: number) {
  ellipse(c, x + 2, y, 7, 2, shadow);
  box(c, x - 6, y - 12, 12, 12, ink);
  box(c, x - 5, y - 14, 10, 15, ink);
  box(c, x - 5, y - 11, 10, 10, "#985039");
  box(c, x - 4, y - 11, 4, 10, "#c77840");
  for (const v of [-10, -4]) {
    box(c, x - 6, y + v, 12, 2, "#433343");
    box(c, x - 4, y + v, 5, 1, "#8e8990");
  }
  ellipse(c, x, y - 13, 5, 1, "#e6a759");
  box(c, x - 2, y - 13, 5, 1, "#935138");
}
function building(c: C, x: number, y: number, k: number) {
  const [sign, trim, board, lit] = [
    ["POST OFFICE", "#9f4133", "#ba623e", "#f39a59"],
    ["SALOON", "#22616b", "#af5637", "#ef9050"],
    ["SHERIFF", "#346875", "#98704d", "#d5a666"],
    ["HOTEL", "#913548", "#a9593c", "#e49a58"],
  ][k - 8];
  const r = (a: number, b: number, w: number, h: number, col: string) =>
    box(c, x + a, y + b, w, h, col);
  // Shadow, plank cladding, raised false front and parapet
  r(-46, -44, 101, 49, shadow);
  r(-44, 5, 95, 3, shadow);
  r(-48, -65, 96, 66, ink);
  r(-46, -63, 92, 62, board);
  for (let j = -62; j < 0; j += 5) {
    r(-46, j, 92, 1, "#682f30");
    r(-46, j + 1, 92, 1, lit);
    for (let i = 0; i < 3; i++)
      r(-45 + (noise(j, i) % 83), j + 3, 5, 1, "#773d326b");
  }
  r(-50, -69, 100, 6, ink);
  r(-49, -68, 98, 2, lit);
  const w = k === 8 ? 39 : k === 9 ? 32 : 34;
  r(-w, -75, 2 * w, 27, ink);
  r(-w + 2, -74, 2 * w - 4, 25, board);
  r(-w - 2, -77, 2 * w + 4, 5, ink);
  r(-w - 1, -76, 2 * w + 2, 2, lit);
  r(-w + 4, -71, 2 * w - 8, 19, "#ffda91");
  r(-w + 5, -70, 2 * w - 10, 17, trim);
  c.textAlign = "center";
  c.font = "bold 11px Georgia, serif";
  c.fillStyle = ink;
  c.fillText(sign, x + 1, y - 57, 2 * w - 14);
  c.fillStyle = "#ffedb0";
  c.fillText(sign, x, y - 58, 2 * w - 14);
  for (const i of [-44, -w + 2, w - 5, 41]) {
    r(i, -63, 3, 60, "#633032");
    r(i, -63, 1, 59, lit);
  }
  r(-11, -33, 22, 32, ink);
  r(-9, -32, 18, 30, "#58313a");
  for (const i of [-8, 1]) {
    r(i, -30, 7, 28, board);
    r(i, -30, 7, 1, lit);
    r(i, -28, 6, 12, "#42303a");
    r(i, -27, 5, 10, "#25404a");
    r(i + 1, -27, 1, 6, "#65adb1");
    r(i, -14, 6, 10, "#733731");
  }
  r(2, -14, 2, 2, "#ffda77");
  for (const i of [-30, 30]) {
    r(i - 10, -30, 20, 19, ink);
    r(i - 9, -29, 18, 17, "#ffce83");
    r(i - 8, -28, 16, 15, "#223345");
    r(i - 7, -27, 14, 12, "#34616b");
    for (let j = 0; j < 3; j++) r(i - 7 + j * 3, -23 - j * 2, 3, 3, "#68a3a2");
    r(i - 1, -28, 2, 15, ink);
    r(i - 8, -22, 16, 1, ink);
    r(i - 11, -12, 22, 3, ink);
    r(i - 11, -12, 21, 1, lit);
    if (k === 10) for (let j = -6; j <= 6; j += 3) r(i + j, -28, 1, 15, ink);
  }
  r(-50, -7, 100, 9, ink);
  for (let i = -49; i <= 48; i += 4) {
    r(i, -6, 3, 5, lit);
    r(i, -4, 3, 3, board);
  }
  r(-13, 0, 26, 5, ink);
  r(-12, 0, 24, 2, lit);
  r(-12, 3, 24, 1, board);
  r(-47, -38, 94, 15, "#431f365f");
  for (const i of [-46, -15, 15, 46]) {
    r(i - 2, -38, 5, 37, ink);
    r(i - 1, -36, 3, 33, board);
    r(i - 1, -34, 1, 30, lit);
    r(i - 2, -7, 5, 3, "#663039");
  }
  // Striped porch roof with scalloped edge
  r(-49, -49, 98, 13, ink);
  for (let i = -48; i < 48; i += 6) {
    const color = (i / 6) % 2 && k !== 10 ? "#fbd08b" : trim;
    r(i, -48, 6, 11, color);
    r(i, -47, 6, 2, "#ffffff2b");
    r(i, -40, 6, 3, "#46233348");
    r(i + 1, -37, 4, 2, ink);
    r(i + 1, -38, 4, 2, color);
  }
  barrel(c, x - 39, y);
  if (k !== 8) barrel(c, x + 40, y + 1);
  else {
    r(23, -17, 13, 12, "#f3d09a");
    r(25, -15, 9, 1, board);
    r(25, -12, 6, 1, board);
  }
}

function terrain(c: C, map: Uint8Array, ox: number, oy: number) {
  const at = (x: number, y: number) =>
    x < 0 || y < 0 || x >= 1024 || y >= 1024 ? 4 : map[y * 1024 + x];
  const tile = (x: number, y: number) => [(x - ox) * T, (y - oy) * T];
  for (let j = -1; j < 17; j++)
    for (let i = -1; i < 17; i++) {
      const x = ox + i,
        y = oy + j,
        t = at(x, y),
        u = i * T,
        v = j * T,
        n = noise(x, y);
      const road = t === 1 || t === 2;
      const land = road
        ? "#d78d50"
        : ["#f4bd6d", "#f4bd6d", "#f5bf70", "#f2ba6b"][n % 4];
      box(c, u, v, T, T, land);
      if (t === 3 || t === 2) {
        box(c, u, v, T, T, "#2d949c");
        for (const z of [-1, 1])
          if (at(x + z, y) !== 3 && at(x + z, y) !== 2) {
            const l = z < 0 ? u : u + 13;
            box(c, l, v, 7, 20, "#55bcaa");
            box(c, z < 0 ? u : u + 16, v, 4, 20, "#a8e1bb");
            box(c, z < 0 ? u : u + 18, v, 2, 20, "#ac5936");
          }
        for (let a = 0; a < 8; a++)
          box(
            c,
            u + (noise(x + a, y) % 16),
            v + (noise(x, y + a) % 19),
            2 + (a % 3),
            1,
            a % 3 ? "#49acaa" : "#80dbc1",
          );
        continue;
      }
      for (let a = 0; a < 10; a++) {
        const h = noise(x * 11 + a, y * 9 - a),
          q = u + (h % 17),
          b = v + ((h >>> 10) % 19);
        box(c, q, b, 1 + ((h >>> 6) % 4), 1, a % 2 ? "#fff09c51" : "#af562e2e");
      }
      if (road) {
        if (at(x, y - 1) !== 1 && at(x, y - 1) !== 2) {
          box(c, u, v, 20, 3, "#e4a259");
          box(c, u, v, 20, 1, "#f6ba65");
          box(c, u, v, 8 + (n % 12), 2, "#f4bd6d");
        }
        if (at(x, y + 1) !== 1 && at(x, y + 1) !== 2) {
          box(c, u, v + 16, 20, 4, "#e5a159");
          box(c, u, v + 18, n % 19, 2, "#f4bd6d");
        }
        if (
          at(x - 1, y) === 1 &&
          at(x + 1, y) === 1 &&
          at(x, y + 1) === 1 &&
          at(x, y - 1) === 1
        ) {
          for (const k of [1, 17]) {
            box(c, u, v + k, 20, 1, "#bb653941");
            box(c, u + 3, v + k + 1, 12, 1, "#ffcf7251");
          }
        }
      } else if (t === 0) {
        for (let q = 0; q < 4; q++) {
          const inset = (noise(x * 4 + q, y) % 5) + 1;
          if (at(x, y - 1) === 1) box(c, u + q * 5, v, 5, inset, "#eaab61");
          if (at(x, y + 1) === 1)
            box(c, u + q * 5, v + 20 - inset, 5, inset, "#ecad61");
          if (at(x - 1, y) === 1) box(c, u, v + q * 5, inset, 5, "#eeb05f");
          if (at(x + 1, y) === 1)
            box(c, u + 20 - inset, v + q * 5, inset, 5, "#ecad61");
        }
        if (n % 11 === 1) plant(c, u + 10, v + 15, n);
        if (n % 6 === 0) {
          ellipse(c, u + 6, v + 11, 4, 1, shadow);
          box(c, u + 4, v + 8, 5, 3, "#b8683a");
          box(c, u + 5, v + 8, 3, 1, "#ffdd8e");
          box(c, u + 11, v + 12, 3, 2, "#c37a40");
        }
      }
    }
  for (let j = -4; j < 21; j++)
    for (let i = -4; i < 20; i++) {
      const x = ox + i,
        y = oy + j,
        n = noise(x, y),
        t = at(x, y);
      const [u, v] = tile(x, y);
      if (t === 2) {
        box(c, u, v, 20, 20, ink);
        for (let k = 0; k < 20; k += 5) {
          box(c, u + k, v, 4, 20, "#b66c43");
          box(c, u + k, v, 1, 20, "#e79c53");
          box(c, u + k + 1, v + 2 + (n % 6), 1, 6, "#8e4a35");
        }
        for (const a of [0, 16])
          if (at(x, y + (a === 0 ? -1 : 1)) !== 2) {
            box(c, u, v + a, 20, 4, ink);
            box(c, u, v + a, 20, 1, "#e79c53");
            box(c, u + 7, v + a - 4, 6, 8, ink);
            box(c, u + 8, v + a - 4, 4, 3, "#ffd57c");
          }
      }
      if (t === 4) {
        const north = at(x, y - 1) !== 4,
          south = at(x, y + 1) !== 4;
        const left = at(x - 1, y) !== 4,
          right = at(x + 1, y) !== 4;
        const a = u + (left ? 1 : 0),
          w = 20 - (left ? 1 : 0) - (right ? 1 : 0);
        const top = v - 5 + (north ? n % 4 : 0);
        if (south) {
          ellipse(c, u + 13, v + 19, 12, 4, shadow);
          box(c, a, v, w, 19, "#84312c");
          for (let k = 0; k < 4; k++) {
            const h = noise(x + k, y) % 5;
            box(c, a + k * 5, v, 4, 13 + h, "#af4230");
            box(c, a + k * 5, v + 2, 2, 9 + h, "#d66133");
          }
          box(c, a, v + 8, w, 2, "#9b3b2b");
          box(c, a, v + 7, w, 1, "#fc9144");
        }
        const b = south ? v + 5 : v + 21;
        box(c, a, top + 2, w, b - top, "#be4a2d");
        box(c, a, top + 1, w, b - 1 - top, "#e37339");
        box(
          c,
          a + (left ? 2 : 0),
          top,
          w - (left ? 2 : 0) - (right ? 2 : 0),
          b - 3 - top,
          "#ef8b41",
        );
        if (north) box(c, a + 2, top, w - 4, 2, "#ffc163");
        if (left) box(c, a, top + 3, 2, b - top - 4, "#ffa850");
        if (right) box(c, u - 3 + 20, top + 2, 2, b - top - 2, "#bc4e2d");
        if (n % 3) {
          box(c, u + 3, top + 6, 6, 2, "#db6936");
          box(c, u + 9, top + 5, 4, 1, "#db6936");
          box(c, u + 4, top + 5, 5, 1, "#ffb456");
        }
        if (south) {
          box(c, a + 3, v + 1, 8, 2, "#ffac51");
          box(c, a + 5 + (n % 6), v + 3, 2, 4, "#95382b");
        }
      }
      if (t === 5) cactus(c, u + 10, v + 16, n);
      if (t === 7) {
        box(c, u, v + 15, 20, 3, shadow);
        for (const a of [6, 12]) {
          box(c, u, v + a, 20, 4, "#733a31");
          box(c, u, v + a, 20, 1, "#efa65d");
        }
        box(c, u + 6, v + 2, 5, 16, ink);
        box(c, u + 7, v + 2, 3, 14, "#a35b36");
        box(c, u + 7, v + 2, 3, 2, "#ffcd79");
      }
      if (t >= 8 && t <= 11) building(c, u + 10, v + 40, t);
      if (t === 12) {
        box(c, u + 1, v + 2, 18, 16, ink);
        box(c, u + 2, v + 3, 16, 14, "#ffb52e");
        box(c, u + 2, v + 5, 16, 1, "#ffef9a");
        box(c, u + 2, v + 7, 16, 2, "#ae512e");
        c.textAlign = "center";
        c.fillStyle = ink;
        c.font = "bold 7px monospace";
        c.fillText("D-07", u + 10, v + 15);
      }
    }
}
export function chunks(scene: Phaser.Scene, map: Uint8Array) {
  const active = new Map<string, Phaser.GameObjects.Image>();
  // Keep nearest-neighbor samples off exact texel boundaries at half and
  // quarter zoom steps. Otherwise Canvas can pick alternating rows as it pans.
  const inset = 1 / 64;
  return (cam: Phaser.Cameras.Scene2D.Camera) => {
    // worldView is from the previous frame until Phaser's preRender.
    const x = cam.scrollX + cam.width / 2,
      y = cam.scrollY + cam.height / 2;
    const halfWidth = cam.displayWidth / 2 + 10,
      halfHeight = cam.displayHeight / 2 + 10;
    const keep = new Set<string>();
    for (
      let j = Math.max(0, Math.floor((y - halfHeight) / 320));
      j <= Math.min(63, Math.floor((y + halfHeight) / 320));
      j++
    )
      for (
        let i = Math.max(0, Math.floor((x - halfWidth) / 320));
        i <= Math.min(63, Math.floor((x + halfWidth) / 320));
        i++
      ) {
        const key = "land-" + i + "-" + j;
        keep.add(key);
        if (active.has(key)) continue;
        const tex = scene.textures.createCanvas(key, 320, 320)!;
        terrain(tex.context, map, i * 16, j * 16);
        tex.refresh();
        active.set(
          key,
          scene.add
            .image(i * 320 + inset, j * 320 + inset, key)
            .setDepth(-10)
            .setOrigin(0),
        );
      }
    for (const [key, obj] of active)
      if (!keep.has(key)) {
        obj.destroy();
        scene.textures.remove(key);
        active.delete(key);
      }
  };
}
