import Phaser from "phaser";
import {
  GolemPlugin,
  GOLEM_PLUGIN_KEY,
  GOLEM_PLUGIN_MAPPING,
  type GolemConnectionStatus,
} from "golem-phaser";
import {
  connectPlanFromRealtimeConfig,
  fetchRealtimeConfig,
} from "golem-engine";
import { createClient, sendInputOrdered, type Client } from "./protocol/client";
import { SyncedPlayer } from "./protocol/PlayerSynced";
import { SyncedOutlaw } from "./protocol/OutlawSynced";
import { SyncedDeputy } from "./protocol/DeputySynced";
import { views, animate, facing, sprites, impact, mountTrails } from "./views";
import { chunks, T } from "./art";
import "./style.css";

const el = (id: string) => document.getElementById(id)!;
const viewWidth = 640,
  viewHeight = 360;

// Keep the selected world view, but draw directly into the display's pixel grid.
// Stretching a small canvas makes thin details shimmer at fractional scales.
function fitCamera(scene: Phaser.Scene) {
  const cam = scene.cameras.main;
  let zoom = 1;
  function applyZoom() {
    cam.setZoom(
      (cam.width / viewWidth) * zoom,
      (cam.height / viewHeight) * zoom,
    );
    el("zoom").textContent = zoom * 100 + "%";
  }
  function step(direction: number) {
    zoom = Phaser.Math.Clamp(zoom + direction * 0.25, 0.5, 1);
    applyZoom();
  }
  function key(e: KeyboardEvent) {
    if (e.metaKey || e.ctrlKey || e.altKey || e.repeat) return;
    if (e.key === "-") step(-1);
    if (e.key === "+" || e.key === "=") step(1);
    if (e.key === "0") {
      zoom = 1;
      applyZoom();
    }
  }
  // Accumulate small trackpad deltas so they don't skip through every level.
  let delta = 0,
    lastWheel = 0;
  function wheel(e: WheelEvent) {
    if (e.metaKey || e.ctrlKey || e.altKey || !e.deltaY) return;
    e.preventDefault();
    if (e.timeStamp - lastWheel > 200 || delta * e.deltaY < 0) delta = 0;
    lastWheel = e.timeStamp;
    delta += e.deltaY;
    if (e.deltaMode !== WheelEvent.DOM_DELTA_PIXEL || Math.abs(delta) >= 60) {
      step(-Math.sign(delta));
      delta = 0;
    }
  }
  const resize = () => {
    const rect = el("game").getBoundingClientRect();
    // The browser snaps both edges independently when the stage is centered.
    const pixel = (v: number) => Math.round(v * devicePixelRatio);
    const w = pixel(rect.right) - pixel(rect.left),
      h = pixel(rect.bottom) - pixel(rect.top);
    if (!w || !h) return;
    // Bound Canvas fill cost on large displays using whole-number upscaling
    // (e.g. 1920 × 1080 at 2x on a 4K screen).
    const factor = Math.ceil(w / 2880);
    const width = Math.round(w / factor),
      height = Math.round(h / factor);
    if (width !== cam.width || height !== cam.height)
      scene.scale.resize(width, height);
    applyZoom();
  };
  resize();
  addEventListener("resize", resize);
  addEventListener("keydown", key);
  el("stage").addEventListener("wheel", wheel, { passive: false });
  scene.events.once("shutdown", () => {
    removeEventListener("resize", resize);
    removeEventListener("keydown", key);
    el("stage").removeEventListener("wheel", wheel);
  });
  // Phaser's pixelArt default rounds in world units and pads each image.
  cam.roundPixels = false;
  return cam.setBounds(0, 0, 1024 * T, 1024 * T);
}

function snapCenter(value: number, size: number, zoom: number) {
  return Math.round((value - size / 2) * zoom) / zoom + size / 2;
}

function local(c: Client) {
  for (const e of c.entities.getAll().values())
    if (e instanceof SyncedPlayer && e.self) return e;
}
function controls(c: Client) {
  const held = new Set<string>();
  const input = { reset, face: 0 };
  let seq = 0,
    selected = "",
    timer = 0;
  const actions: Record<string, number> = { Space: 1, KeyF: 2, KeyE: 3 };
  function send(action = 0) {
    const me = local(c);
    if (!c.connected || !me || !me.hp) return;
    const down = (key: string, arrow: string) =>
      Number(held.has(key) || held.has(arrow));
    const dx = down("KeyD", "ArrowRight") - down("KeyA", "ArrowLeft");
    const dy = down("KeyS", "ArrowDown") - down("KeyW", "ArrowUp");
    if (dx || dy) input.face = facing(dx, dy);
    sendInputOrdered(c, me.entityId, action, dx, dy, me.life, ++seq);
  }
  function reset() {
    held.clear();
    selected = "";
    clearInterval(timer);
    send();
  }
  function key(e: KeyboardEvent) {
    const k = e.code,
      press = e.type === "keydown";
    if (press && (e.metaKey || e.ctrlKey || e.altKey || e.repeat)) return;
    if (press && k === "KeyI") {
      el("inside").hidden = !el("inside").hidden;
      return;
    }
    if (press && k === "KeyH") {
      el("stage").classList.toggle("off");
      return;
    }
    if (
      !actions[k] &&
      ![
        "KeyA",
        "KeyW",
        "KeyS",
        "KeyD",
        "ArrowLeft",
        "ArrowUp",
        "ArrowDown",
        "ArrowRight",
      ].includes(k)
    )
      return;
    e.preventDefault();
    if (actions[k]) {
      if (press || selected === k) {
        clearInterval(timer);
        selected = "";
      }
      if (press && c.connected) {
        selected = k;
        send(actions[k]);
        if (k !== "KeyE")
          timer = window.setInterval(
            () => send(actions[k]),
            k === "Space" ? 750 : 1000,
          );
      }
    } else {
      if (press && c.connected) held.add(k);
      else held.delete(k);
      send();
    }
  }
  addEventListener("keydown", key);
  addEventListener("keyup", key);
  addEventListener("blur", reset);
  setInterval(() => {
    if (held.size) send();
  }, 100);
  return input;
}

function status(s: GolemConnectionStatus) {
  const online = s.type === "connected";
  el("status").classList.toggle("online", online);
  el("link").textContent = online
    ? "Connected"
    : s.type === "connecting"
      ? "Connecting"
      : s.type === "reconnecting"
        ? "Reconnecting"
        : "Disconnected · reload to retry";
  el("transport").textContent = online
    ? s.transport === "websocket"
      ? "WebSocket"
      : "WebTransport"
    : "";
}
function diagnostics(c: Client, trailCount: () => number) {
  let pulse: { Hz: number; P50: number; P99: number } | null = null;
  async function sample() {
    if (!el("inside").hidden)
      try {
        pulse = await (await fetch("/api/pulse")).json();
      } catch {
        pulse = null;
      }
  }
  const sampler = setInterval(sample, 1000);
  const display = setInterval(() => {
    if (el("inside").hidden) return;
    const counts = { Players: 0, Outlaws: 0, Deputies: 0 };
    for (const e of c.entities.getAll().values()) {
      if (e instanceof SyncedPlayer) counts.Players++;
      else if (e instanceof SyncedOutlaw) counts.Outlaws++;
      else if (e instanceof SyncedDeputy) counts.Deputies++;
    }
    const rows = {
      Avatar: "#" + (local(c)?.entityId ?? "—"),
      Transport: el("transport").textContent,
      ...counts,
      "Active trails": trailCount(),
      "Tick rate": pulse ? pulse.Hz.toFixed(1) + " Hz" : "—",
      "Tick p50": pulse ? pulse.P50.toFixed(2) + " ms" : "—",
      "Tick p99": pulse ? pulse.P99.toFixed(2) + " ms" : "—",
    };
    el("data").innerHTML = Object.entries(rows)
      .map(([k, v]) => "<div>" + k + "<b>" + v + "</b></div>")
      .join("");
  }, 180);
  return () => {
    clearInterval(sampler);
    clearInterval(display);
  };
}
class Frontier extends Phaser.Scene {
  draw?: (t: number, d: number) => void;
  create() {
    const plugin = this.golem,
      c = plugin.client,
      input = controls(c),
      trails = mountTrails(this);
    const offStatus = plugin.onStatus((s) => {
      status(s);
      if (s.type !== "connected") {
        input.reset();
        trails.clear();
      }
    });
    this.events.once("shutdown", offStatus);
    if (c.connectedTransport)
      status({ type: "connected", transport: c.connectedTransport });
    addEventListener("pagehide", () => plugin.disconnect());
    addEventListener("pageshow", (e) => {
      if (e.persisted) void plugin.connect();
    });
    sprites(this);
    const mount = plugin.mount(this, views());
    if (location.search.includes("probe"))
      Object.assign(window, {
        probe: { client: c, scene: this, mount, local: () => local(c) },
      });
    let fade = 0;
    c.events.onNotice((e) => {
      el("notice").hidden = false;
      el("notice").textContent = e.message;
      clearTimeout(fade);
      fade = window.setTimeout(() => (el("notice").hidden = true), 750);
    });
    c.events.onImpact((e) => impact(this, e.victim, e.amount));
    this.events.once("shutdown", diagnostics(c, trails.count));
    const cam = fitCamera(this);
    const render = chunks(this, map);
    this.draw = (time, dt) => {
      trails.update(time);
      const me = animate(this, time, dt, input.face);
      if (!me) return;
      cam.centerOn(
        snapCenter(me.x, cam.displayWidth, cam.zoomX),
        snapCenter(me.y, cam.displayHeight, cam.zoomY),
      );
      render(cam);
      if (!me.visible) {
        el("notice").hidden = false;
        el("notice").textContent = "Returning to town…";
        clearTimeout(fade);
        fade = window.setTimeout(() => (el("notice").hidden = true), 300);
      }
    };
  }
  update(t: number, d: number) {
    this.draw?.(t, d);
  }
}
let map: Uint8Array;
async function start() {
  map = new Uint8Array(await (await fetch("/api/map")).arrayBuffer());
  if (map.length !== 1024 ** 2) throw Error("Map unavailable");
  new Phaser.Game({
    parent: "game",
    type: Phaser.CANVAS,
    width: viewWidth,
    height: viewHeight,
    scene: [Frontier],
    pixelArt: true,
    audio: { noAudio: true },
    banner: false,
    backgroundColor: "#102832",
    plugins: {
      global: [
        {
          key: GOLEM_PLUGIN_KEY,
          plugin: GolemPlugin,
          mapping: GOLEM_PLUGIN_MAPPING,
          start: true,
          data: {
            createClient,
            connectionOptions: async () => {
              const plan = connectPlanFromRealtimeConfig(
                await fetchRealtimeConfig("/api/realtime-config"),
              );
              const transport =
                new URLSearchParams(location.search).get("transport") ??
                "websocket";
              if (transport === "auto") return plan;
              const endpoint = plan.candidates.find(
                (candidate) => candidate.transport === transport,
              );
              if (!endpoint) throw Error("Transport unavailable: " + transport);
              return { candidates: [endpoint] };
            },
            maxReconnectAttempts: 5,
            reconnectBaseDelay: 500,
          },
        },
      ],
    },
  });
}
start().catch((e) => {
  el("link").textContent = "Load failed · " + e;
});
