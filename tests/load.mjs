// Run on the bot machine after starting the instrumented server.
import { chromium } from "playwright";
import { spawn } from "node:child_process";
import { createWriteStream, readFileSync, writeFileSync } from "node:fs";
import { createHash } from "node:crypto";
import { once } from "node:events";
import { runFiles } from "./run-files.mjs";
const origin = process.env.GOLEM_BENCH_SERVER;
if (!origin || !URL.canParse(origin))
  throw Error("Set GOLEM_BENCH_SERVER to the game server's HTTP(S) origin");
const url = new URL(origin);
if (
  !["http:", "https:"].includes(url.protocol) ||
  url.href !== url.origin + "/"
)
  throw Error("GOLEM_BENCH_SERVER must be an HTTP(S) origin without a path");
const server = url.origin;
const file = runFiles(process.argv[2] || "full");
const transport = process.argv[3] ?? "websocket";
if (!["websocket", "webtransport", "auto"].includes(transport))
  throw Error("Expected websocket, webtransport or auto");
const bots = process.platform === "win32" ? "bin/bots.exe" : "bin/bots";
writeFileSync(
  file("-bots.sha256"),
  createHash("sha256").update(readFileSync(bots)).digest("hex") + "\n",
);
const browser = await chromium.launch();
try {
  const page = await browser.newPage();
  await page.goto(server + "/?probe&transport=" + transport);
  await page.waitForFunction(() => window.probe?.local());
  const browserLog = createWriteStream(file("-browser.jsonl"));
  const poll = async () =>
    browserLog.write(
      JSON.stringify(
        await page.evaluate(() => ({
          time: Date.now(),
          id: window.probe.local()?.entityId,
          transport: window.probe.client.connectedTransport,
          n: window.probe.client.entities.getAll().size,
        })),
      ) + "\n",
    );
  await poll();
  const interval = setInterval(poll, 1000);
  const proc = spawn(
    bots,
    [
      "-server",
      server,
      "-count",
      "500",
      "-ramp",
      "30s",
      "-warmup",
      "30s",
      "-duration",
      "3m3s",
      "-seed",
      "42",
      "-transport",
      transport,
    ],
    { windowsHide: true },
  );
  console.log("bots PID", proc.pid);
  proc.stdout.pipe(createWriteStream(file("-bots.jsonl")));
  proc.stderr.pipe(createWriteStream(file("-bots.log")));
  const [code] = await once(proc, "exit");
  clearInterval(interval);
  browserLog.end();
  await page.evaluate(() => window.probe.scene.golem.disconnect());
  process.exitCode = code;
} finally {
  await browser.close();
}
