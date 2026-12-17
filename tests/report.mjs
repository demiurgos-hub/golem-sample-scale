// Aggregate only complete server intervals wholly inside the bot clock
// window. Synchronize both machines' clocks before the run.
import { readFileSync, writeFileSync, existsSync, readdirSync } from "node:fs";
import { createHash } from "node:crypto";
import os from "node:os";
import { execFileSync } from "node:child_process";
import { runFiles } from "./run-files.mjs";
const name =
  process.argv.slice(2).find((arg) => !arg.startsWith("--")) || "full";
const runFile = runFiles(name);
const read = (suffix) => {
  const file = runFile(suffix + ".jsonl");
  if (!existsSync(file)) return [];
  return readFileSync(file, "utf8")
    .trim()
    .split(/\r?\n/)
    .filter(Boolean)
    .map((s) => JSON.parse(s));
};
const bots = read("-bots").filter(
  (r) => r.Phase === "measure" || r.Phase === "end",
);
const first = bots[0],
  last = bots.at(-1);
if (last?.Phase !== "end" || !first)
  throw Error("Missing completed bot interval");
const start = first.Time,
  end = last.Time,
  secs = (end - start) / 1000;
const server = read("").filter((r) => r.Start >= start && r.End <= end);
if (!server.length || server.some((s, i) => i && s.Start !== server[i - 1].End))
  throw Error("missing or non-contiguous server observations");
if ("QueuedPlayers" in server[0]) {
  for (const s of server) {
    if (
      s.Outlaws + s.QueuedOutlaws !== 3000 ||
      s.Deputies + s.QueuedDeputies !== 200
    )
      throw Error("population mismatch in interval ending " + s.End);
  }
}
const browser = read("-browser").filter(
  (r) => r.time >= start && r.time <= end,
);
const costs = [
  ...read("-server-cost"),
  ...read("-bots-cost"),
  ...read("-cost"),
].filter((r) => r.Time >= start && r.Time <= end);
const elapsed = (server.at(-1).End - server[0].Start) / 1000;
const ns = server.flatMap((s) => s.TickNS);
const round = (x) => Math.round(x * 1000) / 1000;
function distribution(list) {
  if (!list.length) return null;
  const a = list.sort((x, y) => x - y),
    p = (q) => round(a[Math.ceil(q * a.length) - 1]);
  return {
    n: a.length,
    min: round(a[0]),
    mean: round(a.reduce((a, b) => a + b) / a.length),
    p50: p(0.5),
    p95: p(0.95),
    p99: p(0.99),
    max: round(a.at(-1)),
  };
}
const sum = (k) => server.reduce((s, r) => s + r[k], 0);
const summaries = (rows, keys) =>
  Object.fromEntries(
    keys.split(" ").map((k) => [k, distribution(rows.map((r) => r[k]))]),
  );
function resource(process) {
  const rows = costs.filter((r) => r.Process === process);
  if (rows.length < 2) return null;
  const seconds = (rows.at(-1).Time - rows[0].Time) / 1000;
  return {
    samples: rows.length,
    seconds,
    averageCores: round((rows.at(-1).CPU - rows[0].CPU) / seconds),
    workingSetMiB: distribution(rows.map((r) => r.RSS / 1048576)),
  };
}
const digest = (path) =>
  existsSync(path)
    ? createHash("sha256").update(readFileSync(path)).digest("hex")
    : null;
const totals = Object.fromEntries(
  "Melee Fired Hits Heals NPCStrikes Deaths Requests Searches Deferred Failed Fallback Retries Stuck Deltas StreamFrames StreamMessages DatagramFrames DatagramPayloads"
    .split(" ")
    .map((k) => [k, { total: sum(k), perSecond: round(sum(k) / elapsed) }]),
);
const report = {
  run: name,
  seed: 42,
  requested: first.Requested,
  interval: {
    startUTC: new Date(start),
    endUTC: new Date(end),
    seconds: secs,
    coveredSeconds: elapsed,
    startGapMS: server[0].Start - start,
    endGapMS: end - server.at(-1).End,
    serverIntervals: server.length,
    botSamples: bots.length,
  },
  clients: {
    ...summaries(
      bots,
      "Attempted Connected Assigned Active Failed Reconnecting WebTransport WebSocket",
    ),
    disconnects: last.Disconnects - first.Disconnects,
    disconnectsIncludingRamp: last.Disconnects,
    foiIncludingSelf: distribution(bots.flatMap((b) => b.FOI ?? [])),
    commandGaps: bots.filter((b, i) => i && b.Commands === bots[i - 1].Commands)
      .length,
    ...Object.fromEntries(
      ["Events", "Removals", "Commands", "CommandBytes", "Tiles"].map((k) => [
        k,
        round(last[k] - first[k]),
      ]),
    ),
  },
  browser: {
    samples: browser.length,
    avatars: [...new Set(browser.map((r) => r.id))],
    transport: [...new Set(browser.map((r) => r.transport))],
    localCounts: distribution(browser.map((r) => r.n)),
  },
  cadence: {
    ticks: ns.length,
    intervalHz: distribution(server.map((s) => s.Hz)),
    ticksOver100ms: ns.filter((x) => x > 1e8).length,
    hz: round(ns.length / elapsed),
    overruns: sum("Overruns"),
    ms: distribution(ns.map((x) => x / 1e6)),
  },
  server: {
    ...summaries(
      server,
      "Sessions MinSessions Players Outlaws Deputies Queued Moving MovingPlayers Shots MaxShots Pending MaxPending MaxWaitTicks",
    ),
    shotsPerTick: round(sum("ShotTicks") / ns.length),
    meanWaitTicks: round(sum("WaitTicks") / sum("Searches")),
    totals,
  },
  costs: { server: resource("server"), bots: resource("bots") },
  wireBytes: null,
};
if ("QueuedPlayers" in server[0])
  Object.assign(
    report.server,
    summaries(
      server,
      "QueuedPlayers QueuedOutlaws QueuedDeputies WebTransport WebSocket",
    ),
    {
      // Session counters reset on reconnect. A subtraction would undercount.
      inboundPackets: report.clients.disconnects
        ? null
        : server.at(-1).InboundPackets - server[0].InboundPackets,
      ackOnly: report.clients.disconnects
        ? null
        : server.at(-1).AckOnly - server[0].AckOnly,
    },
  );
if (process.argv.includes("--identify")) {
  const pkg = JSON.parse(readFileSync("package.json", "utf8"));
  const cpu = os.cpus();
  const go = execFileSync("go", ["version"], { encoding: "utf8" }).trim();
  const modules = readFileSync("go.mod", "utf8")
    .split("\n")
    .filter((l) => l.trim().startsWith("github.com/demiurgos-hub"))
    .map((l) => l.trim());
  // Reproducible source identity without a Git commit. Normalize line ends
  // for Windows and exclude generated build products and measurement logs.
  const source = createHash("sha256");
  const sources = ["cmd", "internal", "schemas", "web/src"].flatMap((dir) =>
    readdirSync(dir, { recursive: true, withFileTypes: true })
      .filter((f) => f.isFile() && !f.name.endsWith("_test.go"))
      .map((f) => (f.parentPath + "/" + f.name).replaceAll("\\", "/")),
  );
  sources.push(
    "go.mod",
    "go.sum",
    "golem.yaml",
    "package.json",
    "package-lock.json",
    "web/index.html",
    "tsconfig.json",
  );
  for (const path of sources.sort())
    source.update(
      path + "\0" + readFileSync(path, "utf8").replaceAll("\r\n", "\n") + "\0",
    );
  const extension = process.platform === "win32" ? ".exe" : "";
  report.host = {
    os: os.type() + " " + os.release(),
    cpu: cpu[0].model,
    logical: cpu.length,
    ramMiB: Math.round(os.totalmem() / 1048576),
    go,
    node: process.version,
    modules,
    web: pkg.dependencies,
    tools: pkg.devDependencies,
  };
  if (existsSync(runFile(".log"))) {
    const log = readFileSync(runFile(".log"), "utf8");
    report.server.mapSHA256 = log.match(/map ([a-f0-9]{64})/)?.[1];
    report.server.msgQueueWarningsWholeLog = (
      log.match(/msgQueue full/g) || []
    ).length;
  }
  report.clients.commandRatePerSecond = round(report.clients.Commands / secs);
  report.clients.inputPayloadBytesPerSecond = round(
    report.clients.CommandBytes / secs,
  );
  report.sha256 = {
    source: source.digest("hex"),
    server: digest("bin/server" + extension),
    bots: existsSync(runFile("-bots.sha256"))
      ? readFileSync(runFile("-bots.sha256"), "utf8").trim()
      : null,
    lock: digest("package-lock.json"),
    go: digest("go.sum"),
  };
}

console.log(JSON.stringify(report, null, 2));
if (process.argv.includes("--save"))
  writeFileSync(
    runFile("-summary.json"),
    JSON.stringify(report, null, 2) + "\n",
  );
