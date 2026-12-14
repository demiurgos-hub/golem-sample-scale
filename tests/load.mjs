// Run after starting the instrumented full server. Keep one ordinary tab open.
import { chromium } from "playwright";
import { spawn } from "node:child_process";
import { createWriteStream } from "node:fs";
import { once } from "node:events";
import { runFiles } from "./run-files.mjs";
const file = runFiles(process.argv[2] || "full");
const browser = await chromium.launch();
try {
  const page = await browser.newPage();
  const server = "http://127.0.0.1:8115";
  await page.goto(server + "/?probe");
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
    process.platform === "win32" ? "bin/bots.exe" : "bin/bots",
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
      "auto",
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
