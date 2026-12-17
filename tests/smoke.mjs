import { spawn, spawnSync } from "node:child_process";
import { once } from "node:events";
import { setTimeout as wait } from "node:timers/promises";
import assert from "node:assert/strict";
const addr = "127.0.0.1:8127";
const url = "http://" + addr;
const exe = (n) => "bin/" + n + (process.platform === "win32" ? ".exe" : "");
const noTarget = spawnSync(exe("bots"), ["-count", "1"], {
  encoding: "utf8",
  timeout: 5000,
  windowsHide: true,
});
assert.equal(noTarget.status, 1);
assert.match(noTarget.stderr, /-server/);
const server = spawn(exe("server"), ["-profile", "smoke"], {
  stdio: "inherit",
  windowsHide: true,
  env: { ...process.env, GOLEM_HTTP_ADDR: addr },
});
try {
  for (let i = 0; i < 80; i++) {
    if (server.exitCode !== null) throw Error("server stopped");
    if (
      await fetch(url + "/api/realtime-config").then(
        (r) => r.ok,
        () => false,
      )
    )
      break;
    await wait(100);
  }
  const config = await (await fetch(url + "/api/realtime-config")).json();
  assert.equal(config.transport, "websocket");
  assert.equal(config.url, "ws://" + addr + "/api/ws");
  assert.ok(!config.fallback);
  for (const transport of [null, "websocket", "auto"]) {
    const proc = spawn(
      exe("bots"),
      [
        "-server",
        url,
        "-count",
        "4",
        "-ramp",
        "1s",
        "-warmup",
        "1s",
        "-duration",
        "3s",
        ...(transport ? ["-transport", transport] : []),
      ],
      { windowsHide: true, stdio: ["ignore", "pipe", "inherit"] },
    );
    let out = "";
    proc.stdout.on("data", (d) => (out += d));
    const [exit] = await once(proc, "close");
    assert.equal(exit, 0);
    const stats = JSON.parse(out.trim().split("\n").at(-1));
    assert.equal(stats.Active, 4);
    assert.equal(stats.Disconnects, 0);
    assert.equal(stats.WebSocket, 4);
    assert.equal(stats.WebTransport, 0);
    assert.ok(stats.Tiles > 1);
    console.log(stats);
  }
  // A non-bootstrap URL fails before opening a channel. Even with retries
  // a failed attempt must never appear as an assigned or active connection.
  const failed = spawn(
    exe("bots"),
    [
      "-server",
      url + "/api/missing",
      "-count",
      "1",
      "-ramp",
      "0s",
      "-warmup",
      "0s",
      "-duration",
      "2s",
      "-retries",
      "1",
      "-timeout",
      "400ms",
    ],
    { windowsHide: true, stdio: ["ignore", "pipe", "inherit"] },
  );
  let log = "";
  failed.stdout.on("data", (d) => (log += d));
  const [code] = await once(failed, "close");
  assert.equal(code, 1);
  const samples = log
    .trim()
    .split("\n")
    .map((line) => JSON.parse(line));
  assert.ok(
    samples.every(
      (s) => s.Active === 0 && s.Assigned === 0 && s.Connected === 0,
    ),
  );
  assert.equal(samples.at(-1).Attempted, 2);
  assert.equal(samples.at(-1).Failed, 1);
} finally {
  server.kill();
}
